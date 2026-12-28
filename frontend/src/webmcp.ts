import { useEffect } from 'react'

type ModelContext = {
  registerTool: (tool: {
    name: string
    description: string
    inputSchema: object
    annotations: { readOnlyHint: boolean }
    execute: (input: unknown) => Promise<{ tool: string; status: string }> | { tool: string; status: string }
  }, options: { signal: AbortSignal }) => Promise<void> | void
}

type Tool = { id?: string; schema: object; input?: string }
const SHORT_ID_PATTERN = '^[2-9a-hjkmnp-z]{4,}$'
const SESSION_ID_PATTERN = '^[0-9a-f]{32}$'
const shortID = { type: 'string', pattern: SHORT_ID_PATTERN }
const sessionID = { type: 'string', pattern: SESSION_ID_PATTERN }
const SHORT_ID_RE = new RegExp(SHORT_ID_PATTERN)
const SESSION_ID_RE = new RegExp(SESSION_ID_PATTERN)
const schema = (properties: object, required: string[]) => ({ type: 'object', properties, required, additionalProperties: false })
const tools: Record<string, Tool> = {
  'workspace-create-v1': { input: 'name', schema: schema({ name: { type: 'string', minLength: 1, maxLength: 120 } }, ['name']) },
  'member-role-update-v1': { id: 'memberId', input: 'role', schema: schema({ memberId: shortID, role: { type: 'string', enum: ['admin', 'member'] } }, ['memberId', 'role']) },
  'member-remove-v1': { id: 'memberId', schema: schema({ memberId: shortID }, ['memberId']) },
  'ownership-transfer-v1': { id: 'memberId', schema: schema({ memberId: shortID }, ['memberId']) },
  'invitation-revoke-v1': { id: 'invitationId', schema: schema({ invitationId: shortID }, ['invitationId']) },
  'token-revoke-v1': { id: 'tokenId', schema: schema({ tokenId: shortID }, ['tokenId']) },
  'session-revoke-v1': { id: 'sessionId', schema: schema({ sessionId: sessionID }, ['sessionId']) },
  'workspace-export-v1': { schema: { type: 'object', properties: {}, additionalProperties: false } },
}

function visible(element: HTMLElement): boolean {
  if (element.closest('[hidden], [inert], [aria-hidden="true"], details:not([open]) > :not(summary)') || element.getClientRects().length === 0) return false
  for (let current: HTMLElement | null = element; current; current = current.parentElement) {
    const style = getComputedStyle(current)
    if (style.visibility !== 'visible' || style.opacity === '0') return false
  }
  return true
}

function targets(name: string): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[data-webmcp-tool]')].filter((element) => element.dataset.webmcpTool === name && visible(element))
}

export async function prepareWebMCP(name: string, tool: Tool, input: unknown): Promise<{ tool: string; status: string }> {
  const result = (status: string) => ({ tool: name, status })
  if (!input || typeof input !== 'object' || Array.isArray(input)) return result('invalid-input')
  const values = Object.entries(input)
  const allowed = [tool.id, tool.input].filter((value): value is string => value !== undefined)
  if (values.length !== allowed.length || values.some(([key]) => !allowed.includes(key))) return result('invalid-input')
  const args = Object.fromEntries(values)
  if (tool.id) {
    const id = args[tool.id]
    const pattern = tool.id === 'sessionId' ? SESSION_ID_RE : SHORT_ID_RE
    if (typeof id !== 'string' || !pattern.test(id)) return result('invalid-input')
  }
  if (tool.input === 'name' && (typeof args.name !== 'string' || args.name.length < 1 || args.name.length > 120)) return result('invalid-input')
  if (tool.input === 'role' && args.role !== 'admin' && args.role !== 'member') return result('invalid-input')
  const target = targets(name).find((element) => !tool.id || element.dataset.webmcpId === args[tool.id])
  if (!target) return result('resource-not-found')
  const inputName = tool.input
  let prepared: HTMLInputElement | HTMLSelectElement | undefined
  const applyValue = (): HTMLInputElement | HTMLSelectElement | undefined => {
    if (!inputName) return undefined
    const fresh = targets(name).find((element) => !tool.id || element.dataset.webmcpId === args[tool.id]) ?? target
    const el = fresh.querySelector<HTMLInputElement | HTMLSelectElement>(`[name="${inputName}"]`)
    if (!el || el.disabled || !visible(el)) return undefined
    const prototype = el instanceof HTMLSelectElement ? HTMLSelectElement.prototype : HTMLInputElement.prototype
    Object.getOwnPropertyDescriptor(prototype, 'value')?.set?.call(el, args[inputName])
    el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
    return el
  }
  if (inputName) {
    prepared = applyValue()
    if (!prepared) return result('visible-control-not-found')
    if (name === 'workspace-create-v1') {
      prepared.focus()
      return result('ready-for-user-submission')
    }
  }
  const pick = (): HTMLElement | null => {
    const fresh = targets(name).find((element) => !tool.id || element.dataset.webmcpId === args[tool.id])
    if (!fresh) return null
    const controls = fresh.matches('button, a, input') ? [fresh] : [...fresh.querySelectorAll<HTMLElement>('[data-webmcp-control]')]
    const available = controls.filter((item) => visible(item) && !item.matches(':disabled') && (item.getAttribute('aria-disabled') !== 'true' || item.hasAttribute('data-webmcp-focus-disabled')))
    return available.find((item) => item.matches('button, a')) ?? available[0] ?? null
  }
  let control = pick()
  if (!control) return result('visible-control-not-found')
  control.focus()
  // A pending refetch (staleTime: 0) can replace the focused node moments
  // after focus() on slow CI: refocus the live control until it sticks.
  const deadline = Date.now() + 2000
  for (;;) {
    await new Promise((resolve) => setTimeout(resolve, 100))
    // A refetch can remount the row, resetting the prepared value with the node.
    if (prepared && inputName && (!document.contains(prepared) || prepared.value !== args[inputName])) prepared = applyValue() ?? prepared
    if (document.activeElement === control) return result(name === 'workspace-export-v1' ? 'ready-for-user-activation' : 'ready-for-user-submission')
    if (Date.now() >= deadline) return result('focus-not-ready')
    control = pick() ?? control
    control.focus()
  }
}

export function useWebMCP(): void {
  useEffect(() => {
    const context = (document as Document & { modelContext?: ModelContext }).modelContext
    if (!context || typeof context.registerTool !== 'function') return
    const registered = new Map<string, AbortController>()
    const update = () => {
      for (const [name, tool] of Object.entries(tools)) {
        if (targets(name).length === 0) {
          registered.get(name)?.abort()
          registered.delete(name)
        } else if (!registered.has(name)) {
          const controller = new AbortController()
          registered.set(name, controller)
          try {
            Promise.resolve(context.registerTool({
              name,
              description: 'Prepare a visible browser control; the user completes the existing flow.',
              inputSchema: tool.schema,
              annotations: { readOnlyHint: name === 'workspace-export-v1' },
              execute: (input) => prepareWebMCP(name, tool, input),
            }, { signal: controller.signal })).catch(() => { if (registered.get(name) === controller) registered.delete(name) })
          } catch {
            registered.delete(name)
          }
        }
      }
    }
    update()
    const observer = new MutationObserver(update)
    observer.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-webmcp-tool', 'data-webmcp-id', 'hidden', 'open', 'inert', 'disabled', 'class', 'style'] })
    return () => { observer.disconnect(); for (const controller of registered.values()) controller.abort() }
  }, [])
}

import { useEffect, useRef, useState } from 'react'
import { goToLogin } from '../../../../lib/auth-redirects'
import { loadNewEngagement } from '../../../../server/engagement-new'
import type { NewEngagementClientOption } from '../../../../server/private-ui-types'

export type Entry = { client?: string; q?: string; page?: number }

export function engagementEntry(workspaceId: number, search: Entry) {
  const query = new URLSearchParams()
  if (search.client) query.set('client', search.client)
  if (search.q) query.set('q', search.q)
  if (search.page) query.set('page', String(search.page))
  const path = `/workspaces/${workspaceId}/engagements/new`
  const target = query.size ? `${path}?${query}` : path
  return target.length <= 2048 ? target : '/'
}

type Draft = { name: string; notes: string; stageId: string; clientId: string; quickName?: string; nested?: boolean }

const panelMarker = 'engagement-panel-return'

function panelKey(actor: number | undefined, workspaceId: number, target: string) {
  const path = `/workspaces/${workspaceId}/engagements`
  if (!actor || target.length > 2048 || (target !== path && !target.startsWith(path + '?'))) return null
  return `engagement-draft:${actor}:${target}`
}

export function usePanelReturn(actor: number | undefined, workspaceId: number, target: string, allowed: boolean) {
  const [open, setOpen] = useState(false)
  const key = panelKey(actor, workspaceId, target)
  useEffect(() => {
    try {
      const pending = sessionStorage.getItem(panelMarker)
      if (!pending) return
      sessionStorage.removeItem(panelMarker)
      if (allowed && pending === key) setOpen(true)
    } catch { /* Manual opening remains available. */ }
  }, [key, allowed])
  return { open, setOpen, key }
}

export function loginForPanel(key: string | null, target: string) {
  if (!key) return false
  try { sessionStorage.setItem(panelMarker, key) } catch { return false }
  goToLogin(target)
  return true
}

export function useEngagementDraft(
  actor: number | undefined, workspaceId: number, entry: Entry | string,
  context: { clients: NewEngagementClientOption[]; selectedClient?: NewEngagementClientOption | null; stages: { id: string }[] } | null,
  apply: (draft: Draft, client: NewEngagementClientOption | undefined, stageId: string) => void,
) {
  const target = typeof entry === 'string' ? entry : engagementEntry(workspaceId, entry)
  const key = actor && context && target !== '/'
    ? typeof entry === 'string' ? panelKey(actor, workspaceId, target) : `engagement-draft:${actor}:${target}`
    : null
  const [restored, setRestored] = useState(false)
  const [redirecting, setRedirecting] = useState(false)
  const [checking, setChecking] = useState(false)
  const active = useRef(false)
  useEffect(() => {
    active.current = true
    return () => { active.current = false }
  }, [key])

  function clear() {
    if (key) {
      try {
        sessionStorage.removeItem(key)
        sessionStorage.removeItem(key + ':client')
      } catch { /* Storage unavailable. */ }
    }
  }

  function finishClient(clientId: string) {
    if (!key || !restored) return
    try {
      const saved = sessionStorage.getItem(key)
      if (!saved) return
      const { name, notes, stageId } = JSON.parse(saved)
      sessionStorage.setItem(key, JSON.stringify({ name, notes, stageId, clientId }))
    } catch { clear() }
  }

  function resume(draft: Draft) {
    if (!active.current || !key) return false
    try {
      sessionStorage.setItem(key, JSON.stringify(draft))
      if (typeof entry === 'string') sessionStorage.setItem(panelMarker, key)
    } catch { return false }
    setRedirecting(true)
    return true
  }

  useEffect(() => {
    if (redirecting) goToLogin(target)
  }, [redirecting, target])

  useEffect(() => {
    if (!key || !context) return
    let draft: Draft
    try {
      draft = JSON.parse(sessionStorage.getItem(key) ?? 'null')
      if (!draft || typeof draft.name !== 'string' || draft.name.length > 200 ||
        typeof draft.notes !== 'string' || draft.notes.length > 5000 ||
        typeof draft.clientId !== 'string' || draft.clientId.length > 200 ||
        typeof draft.stageId !== 'string' || draft.stageId.length > 200 ||
        (draft.quickName !== undefined && (typeof draft.quickName !== 'string' || draft.quickName.length > 200)) ||
        (draft.nested !== undefined && typeof draft.nested !== 'boolean')) return
    } catch { return }
    let cancelled = false
    const restore = (client?: NewEngagementClientOption) => {
      if (cancelled) return
      apply(draft, client, context.stages.some(stage => stage.id === draft.stageId) ? draft.stageId : '')
      setChecking(false)
      setRestored(true)
    }
    const client = [context.selectedClient, ...context.clients].find(item => item?.id === draft.clientId)
    if (client || !draft.clientId) return restore(client ?? undefined)
    // A previously searched client may be outside the first page.
    setChecking(true)
    void loadNewEngagement({ data: { workspaceId, client: draft.clientId } }).then(result => {
      const selected = result.status === 'ok' ? result.context.selectedClient : null
      restore(selected?.id === draft.clientId ? selected : undefined)
    }, () => restore())
    return () => { cancelled = true }
  }, [key])

  return { key, clear, finishClient, resume, restored, redirecting, checking }
}

import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  EngagementStageLabelResult,
  EngagementStageResult,
  EngagementStageValidationProblem,
  EngagementStagesContext,
  ReorderEngagementStagesResult,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem } from './private-ui'
import { clearSessionCookies } from './session'

export type EngagementStagesLoadResult =
  | { status: 'ok'; context: EngagementStagesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const stagesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/engagement-stages`

export const loadEngagementStages = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<EngagementStagesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: stagesPath(data.workspaceId),
      method: 'GET',
      session: cookies['__Host-session'],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load engagement stages')
    }
    return {
      status: 'ok',
      context: (await response.json()) as EngagementStagesContext,
      csrf: cookies['__Host-csrf'] ?? null,
    }
  })

export type EngagementStageProblem = EngagementStageValidationProblem

export type EngagementStageOutcome<T> =
  | { status: number; result: T | null; problem: EngagementStageProblem | null }

async function stagePost<T>(
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<EngagementStageOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()['__Host-session'],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return {
      status: response.status,
      result: null,
      problem: ((await readProblem(response)) ?? null) as EngagementStageProblem | null,
    }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; name: string; kind: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(stagesPath(data.workspaceId), data.csrf, { name: data.name, kind: data.kind }),
  )

export const setEngagementStageLabel = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; label: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageLabelResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/label`, data.csrf, { label: data.label }),
  )

export const reorderEngagementStages = createServerFn({ method: 'POST' })
  .validator(
    (input: {
      workspaceId: number
      stageId: string
      kind: string
      beforeId: string
      snapshot: string
      confirmMove: boolean
      count: number
      csrf: string
    }) => input,
  )
  .handler(async ({ data }): Promise<EngagementStageOutcome<ReorderEngagementStagesResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/reorder`, data.csrf, {
      stageId: data.stageId,
      kind: data.kind,
      beforeId: data.beforeId,
      snapshot: data.snapshot,
      confirmMove: data.confirmMove,
      count: data.count,
    }),
  )

export const archiveEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; stageId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/${encodeURIComponent(data.stageId)}/archive`, data.csrf, {
      confirm: data.confirm,
    }),
  )

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

// Ordinary POST (not a serverFn) so the label and create-stage forms work
// with JavaScript disabled. Failures re-render the same form with the draft
// preserved; permission comes from a fresh context read, and Go rechecks
// canManageLabel/canCreate on the mutation itself.
export const handleEngagementStagesNative = createServerOnlyFn(async (request: Request, rawWorkspaceId: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const workspaceId = Number(rawWorkspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/settings/engagement-stages`
  const cookies = getCookies()
  const login = () => new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!cookies['__Host-session']) return login()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies['__Host-csrf']) return new Response('Invalid CSRF token', { status: 403, headers })
  const spanish = text('locale') === 'es'
  const labels = spanish
    ? { title: 'Etapas de gestión', label: 'Nombre del trabajo (dejar vacío para restablecer)', saveLabel: 'Guardar nombre', name: 'Nombre', kind: 'Tipo', add: 'Añadir etapa', invalid: 'Introduce un nombre y tipo válidos.', invalidLabel: 'Introduce un nombre de hasta 100 caracteres.', failure: 'Las etapas de gestión no se pudieron guardar. Revisa las etapas actuales e inténtalo de nuevo.', forbidden: 'Este espacio de trabajo no está disponible con tus permisos actuales.', back: 'Volver a las etapas' }
    : { title: 'Engagement stages', label: 'Work item label (leave empty to reset)', saveLabel: 'Save label', name: 'Name', kind: 'Kind', add: 'Add stage', invalid: 'Enter a valid name and kind.', invalidLabel: 'Enter a label of at most 100 characters.', failure: 'The engagement stages could not be saved. Review the current stages and try again.', forbidden: 'This workspace is not available with your current permissions.', back: 'Back to engagement stages' }
  const operation = text('operation')
  if (operation !== 'label' && operation !== 'create') return new Response('Invalid form', { status: 400, headers })
  const session = cookies['__Host-session']
  const origin = request.headers.get('origin') ?? undefined
  const requestId = request.headers.get('x-request-id') ?? undefined
  const label = text('label')
  const name = text('name')
  const kind = text('kind')
  const valid = operation === 'label' ? label.length <= 100 : name.trim() !== '' && name.length <= 200 && ['open', 'won', 'lost'].includes(kind)
  let response: Response | undefined
  if (valid) {
    response = await privateUIFetch({
      path: operation === 'label' ? `${stagesPath(workspaceId)}/label` : stagesPath(workspaceId),
      method: 'POST', session, csrf, origin, requestId,
      body: JSON.stringify(operation === 'label' ? { label } : { name, kind }),
    }).catch(() => undefined)
    if (response?.status === 401) { clearSessionCookies(); return login() }
    if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const shell = (body: string, status: number) => new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1>${body}<p><a href="${escapeHTML(page)}">${labels.back}</a></p></main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  if (response?.status === 403 || response?.status === 404) return shell(`<p role="alert">${labels.forbidden}</p>`, response.status)
  const message = !valid || problem?.code === 'stage-invalid' ? labels.invalid : problem?.code === 'stage-label-invalid' ? labels.invalidLabel : labels.failure
  const status = response?.status ?? (valid ? 503 : 422)
  if (operation === 'label') {
    const contextResponse = await privateUIFetch({ path: stagesPath(workspaceId), method: 'GET', session, requestId }).catch(() => undefined)
    const context = contextResponse?.ok ? (await contextResponse.json().catch(() => null)) as EngagementStagesContext | null : null
    if (!context?.canManageLabel) return shell(`<p role="alert">${labels.forbidden}</p>`, 403)
    return shell(`<p role="alert">${message}</p><form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><input type="hidden" name="operation" value="label"><p><label>${labels.label} <input name="label" maxlength="100" value="${escapeHTML(label)}"></label></p><p><button type="submit">${labels.saveLabel}</button></p></form>`, status)
  }
  const options = ['open', 'won', 'lost'].map((item) => `<option value="${item}"${item === kind ? ' selected' : ''}>${item}</option>`).join('')
  return shell(`<p role="alert">${message}</p><form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><input type="hidden" name="operation" value="create"><p><label>${labels.name} <input name="name" maxlength="200" required value="${escapeHTML(name)}"></label></p><p><label>${labels.kind} <select name="kind" required>${options}</select></label></p><p><button type="submit">${labels.add}</button></p></form>`, status)
})

import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { queryOptions } from '@tanstack/react-query'
import type {
  CancelWorkspaceDeletionResult,
  DeleteWorkspaceResult,
  Problem,
  ScheduleWorkspaceDeletionResult,
  WorkspaceDeletionPreview,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceDeletionLoadResult =
  | { status: 'ok'; preview: WorkspaceDeletionPreview; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'blocked' }

export const loadWorkspaceDeletion = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceDeletionLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 409) {
      const problem = await readProblem(response)
      if (problem?.code === 'workspace-deletion-root') return { status: 'blocked' }
      throw new Error(problem?.detail ?? 'Unable to load workspace deletion')
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load workspace deletion')
    }
    return {
      status: 'ok',
      preview: (await response.json()) as WorkspaceDeletionPreview,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceDeletionView =
  | { status: 'ok'; preview: WorkspaceDeletionPreview; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'blocked' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspaceDeletionOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-deletion', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceDeletion({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceDeletionView =>
      result.status === 'ok'
        ? { status: 'ok', preview: result.preview, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceDeletionOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

async function deletionPost<T>(
  path: string,
  csrf: string,
  body: string | undefined,
): Promise<WorkspaceDeletionOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body,
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  const result = (await response.json()) as T
  return { status: response.status, result, problem: null }
}

export const deleteWorkspace = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; confirm: boolean; consequenceToken: string; csrf: string }) => input)
  .handler(
    async ({ data }): Promise<WorkspaceDeletionOutcome<DeleteWorkspaceResult>> =>
      deletionPost<DeleteWorkspaceResult>(
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/delete`,
        data.csrf,
        JSON.stringify({ confirm: data.confirm, consequenceToken: data.consequenceToken }),
      ),
  )

export const scheduleWorkspaceDeletion = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; confirm: boolean; consequenceToken: string; at: string; csrf: string }) => input,
  )
  .handler(
    async ({ data }): Promise<WorkspaceDeletionOutcome<ScheduleWorkspaceDeletionResult>> =>
      deletionPost<ScheduleWorkspaceDeletionResult>(
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/schedule`,
        data.csrf,
        JSON.stringify({ confirm: data.confirm, consequenceToken: data.consequenceToken, at: data.at }),
      ),
  )

export const cancelWorkspaceDeletion = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(
    async ({ data }): Promise<WorkspaceDeletionOutcome<CancelWorkspaceDeletionResult>> =>
      deletionPost<CancelWorkspaceDeletionResult>(
        `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/deletion/cancel`,
        data.csrf,
        undefined,
      ),
  )

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

// Ordinary POST (not a serverFn) so delete, schedule, and cancel-scheduled
// work with JavaScript disabled. Failures re-render a recovery form carrying
// a fresh preview/consequence token (conflict recovery), preserving the
// chosen date; Go rechecks owner permission on every call.
export const handleWorkspaceDeletionNative = createServerOnlyFn(async (request: Request, rawWorkspaceId: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const workspaceId = Number(rawWorkspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/settings/deletion`
  const cookies = getCookies()
  const login = () => new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!cookies[sessionCookieName]) return login()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const spanish = text('locale') === 'es'
  const labels = spanish
    ? { title: 'Eliminar espacio de trabajo', confirm: 'Entiendo las consecuencias indicadas arriba.', deleteNow: 'Eliminar ahora', date: 'Fecha y hora de eliminación (UTC)', schedule: 'Programar eliminación', cancelScheduled: 'Cancelar eliminación programada', scheduled: 'Eliminación programada', changed: 'Las consecuencias cambiaron. Revisa la vista actual antes de confirmar de nuevo.', root: 'Los espacios raíz no gestionados no se pueden eliminar. Contacta con un administrador de la instancia para obtener ayuda.', invalid: 'Comprueba la confirmación y la fecha futura de eliminación e inténtalo de nuevo.', failure: 'No se pudo completar la solicitud. Revisa la información actual e inténtalo de nuevo.', denied: 'Este espacio de trabajo no está disponible con tus permisos actuales.', back: 'Volver' }
    : { title: 'Delete workspace', confirm: 'I understand the consequences shown above.', deleteNow: 'Delete now', date: 'Deletion date and time (UTC)', schedule: 'Schedule deletion', cancelScheduled: 'Cancel scheduled deletion', scheduled: 'Scheduled deletion', changed: 'The consequences changed. Review the current preview before confirming again.', root: 'Unmanaged root workspaces cannot be deleted. Contact an instance administrator for help.', invalid: 'Check the confirmation and future deletion date, then try again.', failure: 'The request could not be completed. Review the current information and try again.', denied: 'This workspace is not available with your current permissions.', back: 'Return' }
  const operation = text('operation')
  if (!['delete', 'schedule', 'cancel-scheduled'].includes(operation)) return new Response('Invalid form', { status: 400, headers })
  const session = cookies[sessionCookieName]
  const origin = request.headers.get('origin') ?? undefined
  const requestId = request.headers.get('x-request-id') ?? undefined
  const confirmed = text('confirm') === 'yes'
  const token = text('consequenceToken')
  const date = text('scheduled_at')
  const at = date === '' ? '' : /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(date) ? new Date(`${date}:00Z`).toISOString() : ''
  const valid = operation === 'cancel-scheduled' ? true : confirmed && token !== '' && (operation === 'delete' || at !== '')
  let response: Response | undefined
  if (valid) {
    const path = operation === 'delete' ? 'delete' : operation === 'schedule' ? 'schedule' : 'cancel'
    const body = operation === 'cancel-scheduled' ? undefined : JSON.stringify(operation === 'delete' ? { confirm: true, consequenceToken: token } : { confirm: true, consequenceToken: token, at })
    response = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/deletion/${path}`, method: 'POST', session, csrf, origin, requestId, body }).catch(() => undefined)
    if (response?.status === 401) { clearSessionCookies(); return login() }
    if (response?.ok) {
      if (operation === 'delete') return new Response(null, { status: 303, headers: { ...headers, Location: '/' } })
      return new Response(null, { status: 303, headers: { ...headers, Location: page } })
    }
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const shell = (body: string, status: number) => new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1>${body}<p><a href="${escapeHTML(page)}">${labels.back}</a></p></main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  if (response?.status === 403) return shell(`<p role="alert">${labels.denied}</p>`, 403)
  if (problem?.code === 'workspace-deletion-root') return shell(`<p role="alert">${labels.root}</p>`, response?.status ?? 409)
  const message = !valid || problem?.code === 'invalid-deletion' || problem?.code === 'confirmation-required' ? labels.invalid
    : problem?.code === 'workspace-deletion-changed' ? labels.changed : labels.failure
  const previewResponse = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/deletion`, method: 'GET', session, requestId }).catch(() => undefined)
  if (!previewResponse?.ok) return shell(`<p role="alert">${message}</p>`, response?.status ?? 503)
  const preview = (await previewResponse.json().catch(() => null)) as WorkspaceDeletionPreview | null
  if (!preview) return shell(`<p role="alert">${message}</p>`, response?.status ?? 503)
  const hidden = (name: string, value: string) => `<input type="hidden" name="${name}" value="${escapeHTML(value)}">`
  const base = hidden('csrf', csrf) + hidden('locale', spanish ? 'es' : 'en') + hidden('consequenceToken', preview.consequenceToken)
  const scheduled = preview.scheduledAt ? `<p>${labels.scheduled}: ${escapeHTML(preview.scheduledAt)}</p><form method="post" action="${escapeHTML(page)}">${hidden('csrf', csrf)}${hidden('locale', spanish ? 'es' : 'en')}${hidden('operation', 'cancel-scheduled')}<p><button type="submit">${labels.cancelScheduled}</button></p></form>` : ''
  return shell(`<p role="alert">${message}</p><p>${escapeHTML(preview.workspaceName)}</p>${scheduled}<form method="post" action="${escapeHTML(page)}">${base}<p><label><input type="checkbox" name="confirm" value="yes" required> ${labels.confirm}</label></p><p><button type="submit" name="operation" value="delete">${labels.deleteNow}</button></p><p><label>${labels.date} <input type="datetime-local" name="scheduled_at" value="${escapeHTML(date)}"></label></p><p><button type="submit" name="operation" value="schedule" formnovalidate>${labels.schedule}</button></p></form>`, response?.status ?? (valid ? 503 : 422))
})

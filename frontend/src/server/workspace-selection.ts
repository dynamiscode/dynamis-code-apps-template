import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { CreateWorkspaceRequest, CreateWorkspaceResponse } from './private-ui-types'
import { privateMutation, privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type CreateWorkspaceInput = CreateWorkspaceRequest & { csrf: string }

export type CreateWorkspaceResult =
  | { status: 'ok'; workspaceId: string }
  | { status: 'error'; detail: string }

export const createWorkspace = createServerFn({ method: 'POST' })
  .validator((input: CreateWorkspaceInput) => input)
  .handler(async ({ data }): Promise<CreateWorkspaceResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const outcome = await privateMutation<CreateWorkspaceResponse>(
      () =>
        privateUIFetch({
          path: '/_internal/ui/v1/workspaces',
          method: 'POST',
          session: getCookies()[sessionCookieName],
          csrf,
          origin: getRequestHeader('origin'),
          requestId: getRequestHeader('x-request-id'),
          body: JSON.stringify(body),
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (outcome.status < 200 || outcome.status >= 300)
      return { status: 'error', detail: outcome.problem?.detail ?? 'Unable to create the workspace. Please try again.' }
    return { status: 'ok', workspaceId: String(outcome.result!.workspaceId) }
  })

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

// Ordinary POST (not a serverFn) so workspace creation works with JavaScript
// disabled; failures re-render the form with the draft preserved.
export const handleWorkspaceCreateNative = createServerOnlyFn(async (request: Request): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: '/login?return_to=%2F' } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const spanish = text('locale') === 'es'
  const labels = spanish
    ? { title: 'Crear espacio de trabajo', name: 'Nombre del espacio de trabajo', create: 'Crear espacio de trabajo', invalid: 'Introduce un nombre de hasta 120 caracteres.', forbidden: 'No tienes permiso para crear un espacio de trabajo.', failure: 'No se pudo crear el espacio de trabajo. Inténtalo de nuevo.' }
    : { title: 'Create workspace', name: 'Workspace name', create: 'Create workspace', invalid: 'Enter a name of at most 120 characters.', forbidden: 'You do not have permission to create a workspace.', failure: 'Unable to create the workspace. Please try again.' }
  const name = text('name').trim()
  let response: Response | undefined
  let message = labels.invalid
  let status = 422
  if (name !== '' && name.length <= 120) {
    message = labels.failure
    status = 503
    response = await privateUIFetch({
      path: '/_internal/ui/v1/workspaces', method: 'POST', session: cookies[sessionCookieName], csrf,
      origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined,
      body: JSON.stringify({ name, locale: spanish ? 'es' : 'en' }),
    }).catch(() => undefined)
    if (response?.ok) {
      const created = (await response.json().catch(() => null)) as CreateWorkspaceResponse | null
      if (created) return new Response(null, { status: 303, headers: { ...headers, Location: `/workspaces/${encodeURIComponent(String(created.workspaceId))}` } })
    }
    if (response?.status === 401) {
      clearSessionCookies()
      return new Response(null, { status: 303, headers: { ...headers, Location: '/login?return_to=%2F' } })
    }
    const problem = response ? await readProblem(response).catch(() => undefined) : undefined
    if (response?.status === 403) { message = labels.forbidden; status = 403 }
    else if (problem?.detail) message = problem.detail
    else if (response) status = response.status
  }
  const retry = status === 403 ? '' : `<form method="post" action="/"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><p><label>${labels.name} <input name="name" value="${escapeHTML(text('name'))}" required maxlength="120"></label></p><p><button type="submit">${labels.create}</button></p></form>`
  return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1><p role="alert">${escapeHTML(message)}</p>${retry}</main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
})

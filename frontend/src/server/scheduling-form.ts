import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem } from './private-ui'
import type { WorkspaceSchedulingContext } from './private-ui-types'
import { clearSessionCookies } from './session'

const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')

export const handleSchedulingCreate = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const workspaceId = Number(workspace)
  const base = `/workspaces/${encodeURIComponent(workspace)}/scheduling`
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'Referrer-Policy': 'same-origin' }
  const fail = (status: number, message: string) => new Response(escape(message), { status, headers })
  const redirect = (location: string) => new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
  const cookies = getCookies()
  const session = cookies['__Host-session']
  if (!session) return redirect(`/login?return_to=${encodeURIComponent(base)}`)
  if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !publicOrigin || request.headers.get('origin') !== publicOrigin) return fail(403, 'Request denied.')
  let form: FormData
  try { form = await request.formData() } catch { return fail(400, 'Invalid request.') }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies['__Host-csrf']) return fail(403, 'Request denied.')
  const path = `/_internal/ui/v1/workspaces/${workspaceId}/scheduling`
  const requestId = request.headers.get('x-request-id') ?? undefined
  let context: WorkspaceSchedulingContext
  try {
    const response = await privateUIFetch({ path, method: 'GET', session, requestId })
    if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
    if (!response.ok) return fail(response.status, 'Scheduling is unavailable.')
    context = await response.json() as WorkspaceSchedulingContext
  } catch { return fail(502, 'Scheduling is unavailable. Try again.') }
  if (!context.schedulingEnabled || !context.canCreateResource) return fail(403, 'You do not have permission to create a resource.')
  const name = value('name')
  const userId = value('user_id')
  const spanish = request.headers.get('accept-language')?.toLowerCase().startsWith('es') ?? false
  const t = (en: string, es: string) => spanish ? es : en
  const retry = (status: number, message: string) => {
    const members = context.members ?? []
    const options = `<option value="">${escape(t('No linked member', 'Sin miembro vinculado'))}</option>` +
      (userId && !members.some((member) => member.id === userId) ? `<option value="${escape(userId)}" selected>${escape(userId)}</option>` : '') +
      members.map((member) => `<option value="${escape(member.id)}"${member.id === userId ? ' selected' : ''}>${escape(member.email)}</option>`).join('')
    return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(t('Create resource', 'Crear recurso'))}</title></head><body><main><h1>${escape(t('Create resource', 'Crear recurso'))}</h1><p role="alert">${escape(message)}</p><form method="post" action="${escape(base)}"><input type="hidden" name="csrf" value="${escape(csrf)}"><label>${escape(t('Resource name', 'Nombre del recurso'))} <input name="name" value="${escape(name)}" required></label><br><label>${escape(t('Linked workspace member (optional)', 'Miembro vinculado (opcional)'))} <select name="user_id">${options}</select></label><br><button type="submit">${escape(t('Create', 'Crear'))}</button></form><p><a href="${escape(base)}">${escape(t('Back to scheduling', 'Volver a la agenda'))}</a></p></main></body></html>`, { status, headers })
  }
  try {
    const response = await privateUIFetch({ path, method: 'POST', session, csrf, origin: request.headers.get('origin') ?? undefined, requestId, body: JSON.stringify({ name, userId: userId || null }) })
    if (response.status === 401) { clearSessionCookies(); return redirect(`/login?return_to=${encodeURIComponent(base)}`) }
    if (response.ok) return redirect(`${base}?saved=1`)
    const problem = await readProblem(response)
    const message = problem?.code === 'scheduling-invalid' ? t('Check the resource name and linked member and try again.', 'Comprueba el nombre y el miembro vinculado e inténtalo de nuevo.') : t('The scheduling request could not be completed. Try again.', 'La solicitud de agenda no se pudo completar. Inténtalo de nuevo.')
    return retry(response.status, message)
  } catch { return retry(502, t('The scheduling request could not be completed. Try again.', 'La solicitud de agenda no se pudo completar. Inténtalo de nuevo.')) }
})

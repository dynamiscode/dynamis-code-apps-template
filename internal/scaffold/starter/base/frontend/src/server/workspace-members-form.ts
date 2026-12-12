import { getCookies } from '@tanstack/react-start/server'
import type { ShellContext } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export async function handleWorkspaceMembersForm(request: Request, workspaceId: number): Promise<Response> {
  const headers = { 'Cache-Control': 'private, no-store' }
  const base = `/workspaces/${workspaceId}/settings/members`
  const cookies = getCookies()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin || !Number.isSafeInteger(workspaceId) || workspaceId < 1) {
    return new Response('Forbidden', { status: 403, headers })
  }
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(base)}` } })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  const action = value('action')
  if (action !== 'role' && action !== 'remove') return new Response('Invalid action', { status: 400, headers })
  const memberId = Number(value('member_id'))
  const role = value('role')
  const confirmed = value(action === 'role' ? 'confirm_role' : 'confirm_remove') === 'yes'
  let response: Response | null = null
  try {
    response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/members/${action}`,
      method: 'POST', session: cookies[sessionCookieName], csrf,
      origin: request.headers.get('origin') ?? undefined,
      requestId: request.headers.get('x-request-id') ?? undefined,
      body: JSON.stringify(action === 'role' ? { memberId, role, confirm: confirmed } : { memberId, confirm: confirmed }),
    })
  } catch {
    // Preserve submitted values when the service is unavailable.
  }
  if (response?.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(base)}` } })
  if (response?.ok) {
    const result: { removedSelf?: boolean; notificationWarning?: boolean } = await response.json()
    const location = result.removedSelf && value('blind') !== '1' ? '/?membership=left' : `${base}?native=${result.notificationWarning ? 'warning' : 'processed'}`
    return new Response(null, { status: 303, headers: { ...headers, Location: location } })
  }
  let locale: 'en' | 'es' = 'en'
  try {
    const shellResponse = await privateUIFetch({
      path: `/_internal/ui/v1/shell-context?workspaceId=${workspaceId}`,
      method: 'GET', session: cookies[sessionCookieName],
    })
    if (shellResponse.ok) {
      const shell: ShellContext = await shellResponse.json()
      if (shell.user.locale === 'es') locale = 'es'
    }
  } catch {
    // Keep the recovery form available if the shell service is unavailable.
  }
  const text = locale === 'es'
    ? { title: 'Acción de miembro', failed: 'No se pudo procesar la solicitud. Revisa los valores y vuelve a intentarlo.', lastOwner: 'El propietario final no puede cambiarse.', notFound: 'No se encontró al miembro solicitado.', role: 'Rol', member: 'Miembro', admin: 'Administrador', memberId: 'ID de miembro', confirmRole: 'Confirmar cambio de rol', confirmRemove: 'Confirmar eliminación del miembro', retry: 'Volver a intentar', back: 'Volver a miembros' }
    : { title: 'Member action', failed: 'The request could not be processed. Review the values and try again.', lastOwner: 'The final owner cannot be changed.', notFound: 'The requested member was not found.', role: 'Role', member: 'Member', admin: 'Admin', memberId: 'Member ID', confirmRole: 'Confirm role change', confirmRemove: 'Confirm member removal', retry: 'Try again', back: 'Back to members' }
  const problem = response ? await readProblem(response) : null
  const message = problem?.code === 'last-owner' ? text.lastOwner : problem?.code === 'member-not-found' ? text.notFound : text.failed
  const roleField = action === 'role' ? `<label>${text.role} <select name="role"><option value="member"${role === 'member' ? ' selected' : ''}>${text.member}</option><option value="admin"${role === 'admin' ? ' selected' : ''}>${text.admin}</option></select></label>` : ''
  const confirmName = action === 'role' ? 'confirm_role' : 'confirm_remove'
  const body = `<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${text.title}</title></head><body><main><h1>${text.title}</h1><p role="alert">${message}</p><form method="post" action="${base}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="action" value="${action}"><input type="hidden" name="blind" value="${value('blind') === '1' ? '1' : ''}"><label>${text.memberId} <input name="member_id" type="number" min="1" required value="${escapeHTML(value('member_id'))}"></label>${roleField}<label><input type="checkbox" name="${confirmName}" value="yes" required${confirmed ? ' checked' : ''}> ${action === 'role' ? text.confirmRole : text.confirmRemove}</label><button type="submit">${text.retry}</button></form><p><a href="${base}">${text.back}</a></p></main></body></html>`
  return new Response(body, { status: response?.status ?? 503, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" } })
}

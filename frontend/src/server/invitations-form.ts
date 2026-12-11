import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { clearSessionOn401, fetchAuthed, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { checkOrigin, loginRedirect, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { CreateWorkspaceInvitationRequest, ShellContext, WorkspaceInvitationResult, WorkspaceInvitationValidationProblem, WorkspaceInvitationsContext } from './private-ui-types'
import { clearSessionCookies } from './session'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export const handleInvitationsForm = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const id = parseWorkspaceParam(workspace, { safe: true })
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/invitations`
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
  const redirect = (location: string) => new Response(null, { status: 303, headers: { 'Cache-Control': 'private, no-store', Location: location } })
  const fail = (status: number) => new Response('Request not permitted.', { status, headers })
  if (id === null) return fail(400)
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: page, headers: { 'Cache-Control': 'private, no-store' } })
  if (signedOut) return signedOut
  if (!checkOrigin(request)) return fail(403)
  let form: FormData
  try { form = await request.formData() } catch { return fail(400) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail(403)
  const action = value('action')
  if (action !== 'create' && action !== 'resend' && action !== 'revoke') return fail(400)
  const roleIds = form.getAll('role_ids').filter((entry): entry is string => typeof entry === 'string')
  const email = value('email')
  const role = value('role')
  const lifetime = value('lifetime')
  const replaceId = value('replace_invitation_id')
  const invitationId = value('invitation_id')
  const body: CreateWorkspaceInvitationRequest | { invitationId: string; confirm?: boolean } = action === 'create'
    ? { email: email.trim(), role, roleIds, ...(lifetime.trim() ? { lifetimeMinutes: Number(lifetime) } : {}), ...(replaceId ? { replaceInvitationId: replaceId } : {}) }
    : { invitationId, ...(action === 'revoke' ? { confirm: value('confirm') === 'yes' } : {}) }
  const base = `/_internal/ui/v1/workspaces/${id}/settings/invitations`
  const requestId = request.headers.get('x-request-id') ?? undefined
  let response: Response | undefined
  try {
    response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId }, { path: `${base}/${action}`, method: 'POST', csrf, body: JSON.stringify(body) })
  } catch { /* The mutation outcome is unknown. */ }
  if (clearSessionOn401(response, clearSessionCookies)) return loginRedirect(page, { 'Cache-Control': 'private, no-store' })
  if (response?.ok && action === 'revoke') return redirect(page)
  const result: WorkspaceInvitationResult | null = response?.ok ? await response.json() : null
  const problem = response && !response.ok ? await readProblem(response) as WorkspaceInvitationValidationProblem | undefined : undefined
  const shellResponse = await fetchAuthed({ session, origin: undefined, requestId }, { path: '/_internal/ui/v1/shell-context', method: 'GET' }).catch(() => undefined)
  const shell: ShellContext | null = shellResponse?.ok ? await shellResponse.json() : null
  const es = shell?.user.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const title = t('Invitations', 'Invitaciones')
  const hidden = (name: string, content: string) => `<input type="hidden" name="${name}" value="${escapeHTML(content)}">`
  let content = ''
  if (result) {
    content = `<p role="status">${t('The request was processed. If email delivery is unavailable, an invitation reader can share the link.', 'La solicitud se procesó. Si no se puede enviar el correo, una persona con acceso a las invitaciones puede compartir el enlace.')}</p>${result.deliveryWarning ? `<p role="alert">${escapeHTML(result.deliveryWarning)}</p>` : ''}${result.link ? `<label>${t('Copy this invitation link', 'Copia este enlace de invitación')} <input type="text" readonly value="${escapeHTML(result.link)}"></label>` : ''}`
  } else {
    const message = !response ? t('The outcome is unknown. Check the invitation list before trying again.', 'Se desconoce el resultado. Revisa la lista de invitaciones antes de volver a intentarlo.') : problem?.code === 'invitation-active' ? t('An active invitation already exists for this email. Resend or revoke the pending invitation instead.', 'Ya existe una invitación activa para este correo. Reenvía o revoca la invitación pendiente.') : problem?.code === 'invitation-conflict' || problem?.code === 'invitation-not-found' ? t('This invitation is no longer available for that action. The list has been refreshed.', 'Esta invitación ya no está disponible para esa acción. La lista se actualizó.') : problem?.code === 'confirmation-required' ? t('Confirm invitation revocation to continue.', 'Confirma la revocación de la invitación para continuar.') : t('The invitation could not be processed. Review the current list and try again.', 'No se pudo procesar la invitación. Revisa la lista actual e inténtalo de nuevo.')
    content = `<p role="alert">${escapeHTML(message)}</p>`
    if (action === 'create') {
      const contextResponse = await fetchAuthed({ session, origin: undefined, requestId }, { path: base, method: 'GET' }).catch(() => undefined)
      if (contextResponse?.ok) {
        const context: WorkspaceInvitationsContext = await contextResponse.json()
        if (context.canCreate) {
          const fields = problem?.fields ?? {}
          const fieldError = (name: string) => fields[name] ? `<p role="alert">${escapeHTML(fields[name])}</p>` : ''
          const roles = context.roles.map((entry) => `<label><input type="checkbox" name="role_ids" value="${escapeHTML(entry.id)}"${roleIds.includes(entry.id) ? ' checked' : ''}> ${escapeHTML(entry.name)}</label>`).join(' ')
          const replacements = context.canRead && context.canDelete ? `<label>${t('Replace a pending invitation', 'Reemplazar una invitación pendiente')} <select name="replace_invitation_id"><option value="">${t('Do not replace an invitation', 'No reemplazar una invitación')}</option>${context.invitations.filter((item) => item.status === 'pending').map((item) => `<option value="${escapeHTML(item.id)}"${item.id === replaceId ? ' selected' : ''}>${escapeHTML(item.email)}</option>`).join('')}</select></label><p>${t('Enter the same email. The old link will stop working.', 'Introduce el mismo correo. El enlace anterior dejará de funcionar.')}</p>` : ''
          content += `<form method="post" action="${escapeHTML(page)}">${hidden('csrf', csrf)}${hidden('action', 'create')}<p><label>${t('Email', 'Correo electrónico')} <input name="email" type="email" required maxlength="320" value="${escapeHTML(email)}"></label>${fieldError('email')}</p><p><label>${t('Owner or admin status', 'Condición de propietario o administrador')} <select name="role"><option value="member"${role === 'member' ? ' selected' : ''}>${t('Member', 'Miembro')}</option>${context.canAdmin ? `<option value="admin"${role === 'admin' ? ' selected' : ''}>${t('Admin', 'Administrador')}</option>` : ''}</select></label>${fieldError('role')}</p><fieldset><legend>${t('Workspace roles', 'Roles del espacio de trabajo')}</legend><p>${t('Select at least one role for a non-admin.', 'Selecciona al menos un rol para quien no sea administrador.')}</p>${roles}${fieldError('roleIds')}</fieldset>${replacements}<p><label>${t('Lifetime (minutes)', 'Duración (minutos)')} <input name="lifetime" type="number" min="1" max="43200" value="${escapeHTML(lifetime)}"></label>${fieldError('lifetime')}</p><button type="submit">${t('Create invitation', 'Crear invitación')}</button></form>`
        }
      } else if (!contextResponse || contextResponse.status >= 500) {
        content += `<p>${t('Your draft is shown below. Copy it before returning to the invitation list.', 'Tu borrador se muestra a continuación. Cópialo antes de volver a la lista de invitaciones.')}</p><label>${t('Email', 'Correo electrónico')} <input value="${escapeHTML(email)}"></label><label>${t('Owner or admin status', 'Condición de propietario o administrador')} <input value="${escapeHTML(role)}"></label>${roleIds.map((id) => `<label>${t('Role ID', 'ID del rol')} <input value="${escapeHTML(id)}"></label>`).join('')}<label>${t('Replace invitation ID', 'ID de invitación a reemplazar')} <input value="${escapeHTML(replaceId)}"></label><label>${t('Lifetime (minutes)', 'Duración (minutos)')} <input value="${escapeHTML(lifetime)}"></label>`
      }
    }
  }
  return retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: escapeHTML(page), label: t('Return to invitations', 'Volver a invitaciones') }, viewport: 'width=device-width,initial-scale=1', status: response?.ok ? 200 : response?.status ?? 502, headers })
})

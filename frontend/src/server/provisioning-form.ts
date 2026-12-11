import { getCookies } from '@tanstack/react-start/server'
import { fetchAuthed, publicOrigin, readProblem, sessionCookieName } from './private-ui'
import type { ShellContext, WorkspaceProvisioningContext } from './private-ui-types'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

const labels = {
  en: { title: 'SCIM provisioning', back: 'Back to SCIM provisioning', failed: 'The request could not be processed. Review the current settings and try again.', confirm: 'Confirm credential revocation to continue.', revoke: 'Revoke the provisioning credential? Your identity provider stops syncing.', role: 'Default role for new users', choose: 'Choose a role', retry: 'Try again', warning: 'Copy this credential now. It will not be shown again.', credential: 'SCIM credential', unavailable: 'The available roles could not be loaded. Return to settings and try again.' },
  es: { title: 'Aprovisionamiento SCIM', back: 'Volver al aprovisionamiento SCIM', failed: 'No se pudo procesar la solicitud. Revisa la configuración actual e inténtalo de nuevo.', confirm: 'Confirma la revocación de la credencial para continuar.', revoke: '¿Revocar la credencial de aprovisionamiento? Tu proveedor de identidad dejará de sincronizar.', role: 'Rol predeterminado para nuevos usuarios', choose: 'Elige un rol', retry: 'Intentar de nuevo', warning: 'Copia esta credencial ahora. No se mostrará de nuevo.', credential: 'Credencial SCIM', unavailable: 'No se pudieron cargar los roles disponibles. Vuelve a la configuración e inténtalo de nuevo.' },
}

export async function handleProvisioningForm(request: Request, workspaceId: string): Promise<Response> {
  const id = Number(workspaceId)
  const origin = request.headers.get('origin')
  const cookies = getCookies()
  const headers = { 'Cache-Control': 'private, no-store', 'Referrer-Policy': 'same-origin' }
  if (!Number.isInteger(id) || id < 1 || !cookies[sessionCookieName] || !origin || origin !== publicOrigin) {
    return new Response('Request not permitted.', { status: 403, headers })
  }
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  const operation = field('operation')
  const csrf = field('csrf')
  if (!['create', 'revoke', 'default-role'].includes(operation) || !csrf) {
    return new Response('Invalid request.', { status: 400, headers })
  }
  const path = `/_internal/ui/v1/workspaces/${id}/settings/provisioning`
  const returnTo = `/workspaces/${id}/settings/provisioning`
  const shellResponse = await fetchAuthed({ session: cookies[sessionCookieName], origin: undefined, requestId: undefined }, { path: `/_internal/ui/v1/shell-context?workspaceId=${id}`, method: 'GET' })
  const shell: ShellContext | null = shellResponse.ok ? await shellResponse.json() : null
  const locale = shell?.user.locale === 'es' ? 'es' : 'en'
  const text = labels[locale]
  const body = operation === 'revoke' ? { confirm: field('confirm') === 'on' } : operation === 'default-role' ? { roleId: field('role_id') } : {}
  const response = await fetchAuthed({ session: cookies[sessionCookieName], origin: origin ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path: `${path}/${operation}`, method: 'POST', csrf, body: JSON.stringify(body) })
  if (response.status === 401) {
    return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(returnTo)}` } })
  }
  if (response.ok && operation !== 'create') {
    return new Response(null, { status: 303, headers: { ...headers, Location: returnTo } })
  }
  let content: string
  if (response.ok) {
    const result: { secret: string } = await response.json()
    content = `<div role="status"><p>${text.warning}</p><label for="credential">${text.credential}</label><input id="credential" type="text" readonly value="${escapeHTML(result.secret)}"></div>`
  } else {
    const problem = await readProblem(response)
    content = `<div role="alert">${problem?.code === 'confirmation-required' ? text.confirm : text.failed}</div>`
    if (operation === 'default-role' && response.status !== 403) {
      const currentResponse = await fetchAuthed({ session: cookies[sessionCookieName], origin: undefined, requestId: undefined }, { path, method: 'GET' })
      if (currentResponse.ok) {
        const current: WorkspaceProvisioningContext = await currentResponse.json()
        const selected = field('role_id')
        const options = current.roles.map((role) => `<option value="${escapeHTML(role.id)}"${role.id === selected ? ' selected' : ''}>${escapeHTML(role.name)}</option>`).join('')
        const missing = selected && !current.roles.some((role) => role.id === selected) ? `<option value="${escapeHTML(selected)}" selected>${escapeHTML(selected)}</option>` : ''
        content += `<form method="post" action="${returnTo}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="operation" value="default-role"><label for="role_id">${text.role}</label><select id="role_id" name="role_id" required><option value="">${text.choose}</option>${missing}${options}</select><button type="submit">${text.retry}</button></form>`
      } else {
        content += `<p>${text.unavailable}</p>`
      }
    }
    if (operation === 'revoke' && response.status !== 403) {
      content += `<form method="post" action="${returnTo}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="operation" value="revoke"><label><input type="checkbox" name="confirm" required${field('confirm') === 'on' ? ' checked' : ''}>${text.revoke}</label><button type="submit">${text.retry}</button></form>`
    }
  }
  return new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${text.title}</title></head><body><main><a href="${returnTo}">${text.back}</a><h1>${text.title}</h1>${content}</main></body></html>`, { status: response.ok ? 200 : response.status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'" } })
}

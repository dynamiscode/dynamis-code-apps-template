import { getCookies } from '@tanstack/react-start/server'
import type { ShellContext } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] ?? c)

export async function submitWorkspaceGeneralForm(request: Request, workspaceId: string): Promise<Response> {
  const id = Number(workspaceId)
  const origin = request.headers.get('origin')
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const headers = { 'Cache-Control': 'private, no-store' }
  if (!Number.isInteger(id) || id < 1 || origin !== publicOrigin) return new Response('Request not permitted.', { status: 403, headers })
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  const operation = field('operation')
  if (!field('csrf') || !['locale', 'notification', 'terminology'].includes(operation) || (operation === 'notification' && !['true', 'false'].includes(field('enabled')))) return new Response('Invalid request.', { status: 400, headers })
  const path = `/_internal/ui/v1/workspaces/${id}/settings/general`
  const terminologyReset = operation === 'terminology' && field('action') === 'reset'
  const terminologyBody = { singularLabel: terminologyReset ? '' : field('singular_label'), pluralLabel: terminologyReset ? '' : field('plural_label') }
  const csrfChanged = !!session && !!cookies[csrfCookieName] && cookies[csrfCookieName] !== field('csrf')
  let response: Response
  if (!session) {
    response = new Response(null, { status: 401 })
  } else if (csrfChanged) {
    response = new Response(null, { status: 403 })
  } else {
    try {
      const target = operation === 'locale' ? path : operation === 'terminology' ? `${path}/terminology` : `${path}/notification-preferences`
      const body = operation === 'locale' ? { locale: field('locale') } : operation === 'terminology' ? terminologyBody : { notificationType: field('notification_type'), enabled: field('enabled') === 'true' }
      response = await privateUIFetch({ path: target, method: 'PATCH', session, csrf: field('csrf'), origin, body: JSON.stringify(body) })
    } catch {
      response = new Response(null, { status: 503 })
    }
  }
  const page = `/workspaces/${id}/settings/general`
  if (response.ok) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  const problem = await readProblem(response)
  let locale: 'en' | 'es' = 'en'
  try {
    const shellResponse = await privateUIFetch({ path: `/_internal/ui/v1/shell-context?workspaceId=${id}`, method: 'GET', session })
    if (shellResponse.ok) {
      const shell: ShellContext = await shellResponse.json()
      if (shell.user.locale === 'es') locale = 'es'
    }
  } catch {
    // The form remains usable when the shell is unavailable.
  }
  const text = locale === 'es'
    ? { title: 'Configuración general del espacio de trabajo', language: 'Idioma', choose: 'Elige un idioma', notification: 'Tipo de notificación', delivery: 'Entrega', security: 'Seguridad', workspace: 'Espacio de trabajo', system: 'Sistema', enabled: 'Activadas', disabled: 'Desactivadas', retry: 'Reintentar', back: 'Volver a configuración', failure: 'No se pudo guardar la configuración. Inténtalo de nuevo.', invalidLocale: 'El idioma seleccionado no es válido.', invalidNotification: 'La preferencia de notificación no es válida.', invalidTerminology: 'Introduce las formas singular y plural, o deja ambas vacías para restablecer.', singular: 'Etiqueta singular', plural: 'Etiqueta plural', resetTerminology: 'Restablecer valores predeterminados', denied: 'Esta acción no está disponible con tus permisos actuales.' }
    : { title: 'General workspace settings', language: 'Language', choose: 'Choose a language', notification: 'Notification type', delivery: 'Delivery', security: 'Security', workspace: 'Workspace', system: 'System', enabled: 'Enabled', disabled: 'Disabled', retry: 'Retry', back: 'Back to settings', failure: 'Unable to save settings. Please try again.', invalidLocale: 'The selected language is invalid.', invalidNotification: 'The notification preference is invalid.', invalidTerminology: 'Enter both singular and plural labels, or leave both empty to reset.', singular: 'Singular label', plural: 'Plural label', resetTerminology: 'Reset terminology', denied: 'This action is not available with your current permissions.' }
  const message = response.status === 401
    ? (locale === 'es' ? 'Inicia sesión en otra pestaña y vuelve aquí para reintentar.' : 'Sign in in another tab, then return here to retry.')
    : csrfChanged
      ? (locale === 'es' ? 'La sesión cambió. Revisa los datos y vuelve a intentarlo.' : 'Your session changed. Review the details and retry.')
      : problem?.code === 'invalid-locale' ? text.invalidLocale : problem?.code === 'notification-preference-invalid' ? text.invalidNotification : problem?.code === 'work-item-label-invalid' ? text.invalidTerminology : response.status === 403 ? text.denied : text.failure
  const hidden = (name: string) => `<input type="hidden" name="${name}" value="${escapeHTML(name === 'csrf' && session && cookies[csrfCookieName] ? cookies[csrfCookieName] : field(name))}">`
  const login = response.status === 401 ? `<p><a href="/login?return_to=${encodeURIComponent(page)}" target="_blank" rel="noopener noreferrer">${locale === 'es' ? 'Iniciar sesión' : 'Sign in'}</a></p>` : ''
  const input = operation === 'locale'
    ? `<label>${text.language} <select name="locale"><option value="">${text.choose}</option>${['en', 'es'].map((v) => `<option value="${v}"${field('locale') === v ? ' selected' : ''}>${v === 'en' ? 'English' : 'Español'}</option>`).join('')}</select></label>`
    : operation === 'terminology'
      ? `<label>${text.singular} <input name="singular_label" maxlength="100" value="${escapeHTML(field('singular_label'))}"></label><label>${text.plural} <input name="plural_label" maxlength="100" value="${escapeHTML(field('plural_label'))}"></label><button type="submit">${text.retry}</button><button type="submit" name="action" value="reset">${text.resetTerminology}</button>`
      : `<label>${text.notification} <select name="notification_type">${(['security', 'workspace', 'system'] as const).map((v) => `<option value="${v}"${field('notification_type') === v ? ' selected' : ''}>${text[v]}</option>`).join('')}</select></label><label>${text.delivery} <select name="enabled">${['true', 'false'].map((v) => `<option value="${v}"${field('enabled') === v ? ' selected' : ''}>${v === 'true' ? text.enabled : text.disabled}</option>`).join('')}</select></label>`
  const html = `<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${text.title}</title></head><body><main><h1>${text.title}</h1><p role="alert">${message}</p>${login}<form method="post" action="${page}">${hidden('csrf')}${hidden('operation')}${input}${operation === 'terminology' ? '' : `<button type="submit">${text.retry}</button>`}</form><p><a href="${page}">${text.back}</a></p></main></body></html>`
  return new Response(html, { status: response.status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
}

import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, localeFromForm, parseWorkspaceParam, retryPage } from './native-form'
import { mutateIntakeSettings } from './intake-settings'

export async function handleIntakeSettingsForm(request: Request, workspace: string): Promise<Response> {
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/intake`
  const cookies = getCookies()
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  if (!checkOrigin(request)) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf'), action = value('action'), consent = value('consent')
  if (cookies[sessionCookieName] && (!csrf || csrf !== cookies[csrfCookieName])) return new Response('Forbidden', { status: 403, headers })
  if (action !== 'create' && action !== 'consent' && action !== 'rotate' && action !== 'disable' && action !== 'offering') return new Response('Invalid action', { status: 400, headers })
  const es = localeFromForm(form) === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const destructive = action === 'rotate' || action === 'disable'
  const validConsent = action === 'disable' || action === 'offering' || (consent.trim().length > 0 && consent.length <= 2000)
  const confirmed = value('confirmed') === 'yes'
  let outcome
  if (cookies[sessionCookieName] && validConsent && (!destructive || confirmed)) {
    try {
      outcome = await mutateIntakeSettings({ data: { workspaceId, action, csrf, body: action === 'offering' ? { entryId: Number(value('entryId')), priceId: Number(value('priceId')), published: value('published') === 'true' } : action === 'disable' ? { confirmed: true } : { consentText: consent, ...(action === 'rotate' ? { confirmed: true } : {}) } } })
    } catch { /* Keep the draft when the result is unknown. */ }
    if (outcome?.context && !outcome.problem) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  }
  const signedOut = !cookies[sessionCookieName] || outcome?.status === 401
  const confirmation = !signedOut && validConsent && destructive && !confirmed
  const message = confirmation
    ? action === 'rotate' ? t('Replace this link? Existing links and QR codes will stop working immediately.', '¿Reemplazar este enlace? Los enlaces y códigos QR existentes dejarán de funcionar de inmediato.') : t('Disable this form? Existing links and QR codes will stop working immediately.', '¿Desactivar este formulario? Los enlaces y códigos QR existentes dejarán de funcionar de inmediato.')
    : signedOut ? t('Your session ended. Copy your draft before signing in again.', 'Tu sesión terminó. Copia tu borrador antes de volver a iniciar sesión.')
      : !validConsent || outcome?.problem?.code === 'intake-consent-invalid' ? t('Enter consent text of up to 2,000 characters.', 'Introduce un texto de consentimiento de hasta 2.000 caracteres.')
      : outcome?.status === 403 ? t('You do not have permission to make this change.', 'No tienes permiso para realizar este cambio.')
        : outcome?.problem?.code === 'intake-conflict' ? t('The link state changed. Review the current settings before retrying.', 'El estado del enlace cambió. Revisa la configuración actual antes de volver a intentarlo.')
          : t('The request could not be completed. Check the current link before retrying.', 'No se pudo completar la solicitud. Revisa el enlace actual antes de volver a intentarlo.')
  const label = action === 'disable' ? t('Confirm disable', 'Confirmar desactivación') : action === 'rotate' ? t('Confirm rotate', 'Confirmar rotación') : t('Retry', 'Reintentar')
  const fields = action === 'offering' ? `<input type="hidden" name="entryId" value="${escapeHTML(value('entryId'))}"><input type="hidden" name="priceId" value="${escapeHTML(value('priceId'))}"><input type="hidden" name="published" value="${escapeHTML(value('published'))}">` : `<label for="consent">${t('Consent text', 'Texto de consentimiento')}</label><textarea id="consent" name="consent" rows="5" maxlength="2000"${action === 'disable' ? '' : ' required'}>${escapeHTML(consent)}</textarea>`
  const retry = signedOut || outcome?.status === 403 ? fields : `<form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${es ? 'es' : 'en'}">${fields}${destructive ? '<input type="hidden" name="confirmed" value="yes">' : ''}<button type="submit" name="action" value="${escapeHTML(action)}">${label}</button></form>`
  const title = t('Client request form', 'Formulario de solicitud de clientes')
  return retryPage({ lang: es ? 'es' : 'en', title, message: confirmation ? undefined : escapeHTML(message), content: `${confirmation ? `<p role="status">${escapeHTML(message)}</p>` : ''}${retry}`, backLink: { href: signedOut ? `/login?return_to=${encodeURIComponent(page)}` : escapeHTML(page), label: signedOut ? t('Sign in', 'Iniciar sesión') : t('Back to settings', 'Volver a la configuración') }, viewport: 'width=device-width,initial-scale=1', status: confirmation ? 200 : signedOut ? 401 : outcome?.status ?? (validConsent ? 503 : 422), headers })
}

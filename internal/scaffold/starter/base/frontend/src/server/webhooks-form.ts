import { getCookies } from '@tanstack/react-start/server'
import { publicOrigin, csrfCookieName, sessionCookieName } from './private-ui'
import { createWorkspaceWebhook, deleteWorkspaceWebhook, loadWorkspaceWebhooks, rotateWorkspaceWebhookSecret } from './webhooks'
import { loadShellContext } from './shell'

const escape = (value: string) => value.replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char] ?? char)

export async function handleWebhookForm(request: Request, workspace: string): Promise<Response> {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin' }
  const workspaceId = Number(workspace)
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/webhooks/`
  const cookies = getCookies()
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf'), action = value('action'), id = value('id'), name = value('name'), url = value('url'), tokenId = value('token_id')
  const events = form.getAll('events').filter((item): item is string => typeof item === 'string' && item !== '')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  if (!['create', 'rotate', 'delete'].includes(action) || (action !== 'create' && (!id || value('confirm') !== 'yes'))) return new Response('Invalid action', { status: 400, headers })
  let outcome
  try {
    outcome = action === 'create' ? await createWorkspaceWebhook({ data: { workspaceId, csrf, body: { name, url, tokenId, events } } }) : action === 'rotate' ? await rotateWorkspaceWebhookSecret({ data: { workspaceId, webhookId: id, csrf } }) : await deleteWorkspaceWebhook({ data: { workspaceId, webhookId: id, confirm: true, csrf } })
  } catch { /* Preserve the submitted draft below. */ }
  if (outcome?.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (outcome?.result && (outcome.status === 200 || outcome.status === 201) && !('secret' in outcome.result)) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  const locale = (await loadShellContext({ data: { workspaceId } }).catch(() => null))?.shell?.user.locale === 'es' ? 'es' : 'en'
  const t = locale === 'es'
    ? { title: 'Error del webhook', secretTitle: 'Secreto del webhook', secretHelp: 'Copia este secreto ahora. No volverá a mostrarse.', secret: 'Secreto', back: 'Volver a webhooks', retry: 'Volver a intentar', name: 'Nombre', endpoint: 'URL de destino', token: 'Token', tokenId: 'ID del token', select: 'Selecciona un token', events: 'Eventos', event: 'Evento', confirmRotate: 'Confirma que quieres rotar el secreto.', confirmDelete: 'Confirma que quieres eliminar este webhook.', failure: 'No se pudo completar la solicitud. Revisa la información actual antes de volver a intentarlo.', invalidName: 'Introduce un nombre válido.', invalidUrl: 'Introduce una URL de destino válida.', invalidEvents: 'Selecciona al menos un evento compatible.', invalidToken: 'Selecciona un token válido.', limit: 'Se alcanzó el límite de webhooks.', missingKey: 'El secreto de firma no está configurado.' }
    : { title: 'Webhook error', secretTitle: 'Webhook secret', secretHelp: 'Copy this secret now. It will not be shown again.', secret: 'Secret', back: 'Back to webhooks', retry: 'Retry', name: 'Name', endpoint: 'Endpoint', token: 'Token', tokenId: 'Token ID', select: 'Select a token', events: 'Events', event: 'Event', confirmRotate: 'Confirm that you want to rotate the secret.', confirmDelete: 'Confirm that you want to delete this webhook.', failure: 'The request could not be completed. Review the current information before retrying.', invalidName: 'Enter a valid name.', invalidUrl: 'Enter a valid endpoint URL.', invalidEvents: 'Select at least one supported event.', invalidToken: 'Select a valid token.', limit: 'The webhook limit has been reached.', missingKey: 'The signing secret is not configured.' }
  if (outcome?.result && (outcome.status === 200 || outcome.status === 201) && 'secret' in outcome.result) return new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><title>${t.secretTitle}</title></head><body><main><h1>${t.secretTitle}</h1><p>${t.secretHelp}</p><label>${t.secret} <input readonly value="${escape(outcome.result.secret)}"></label><p><a href="${escape(page)}">${t.back}</a></p></main></body></html>`, { headers })
  const messages: Record<string, string> = { 'webhook-name-invalid': t.invalidName, 'webhook-url-invalid': t.invalidUrl, 'webhook-events-invalid': t.invalidEvents, 'webhook-token-invalid': t.invalidToken, 'webhook-limit-reached': t.limit, 'webhook-secret-key-missing': t.missingKey }
  const message = messages[outcome?.problem?.code ?? ''] ?? t.failure
  let fields = ''
  if (action === 'create') {
    const loaded = await loadWorkspaceWebhooks({ data: { workspaceId } }).catch(() => null)
    if (loaded?.status === 'ok' && loaded.context.canCreate) {
      const options = loaded.context.tokens.map((token) => `<option value="${escape(token.id)}"${token.id === tokenId ? ' selected' : ''}>${escape(token.name)}</option>`).join('')
      const choices = loaded.context.supportedEvents.map((event) => `<label><input type="checkbox" name="events" value="${escape(event)}"${events.includes(event) ? ' checked' : ''}>${escape(event)}</label>`).join('')
      fields = `<label>${t.name} <input name="name" maxlength="100" value="${escape(name)}"></label><label>${t.endpoint} <input name="url" value="${escape(url)}"></label><label>${t.token} <select name="token_id"><option value="">${t.select}</option>${options}</select></label><fieldset><legend>${t.events}</legend>${choices}</fieldset>`
    } else if (!loaded) {
      fields = `<label>${t.name} <input name="name" maxlength="100" value="${escape(name)}"></label><label>${t.endpoint} <input name="url" value="${escape(url)}"></label><label>${t.tokenId} <input name="token_id" value="${escape(tokenId)}"></label><fieldset><legend>${t.events}</legend>${events.map((event) => `<label>${t.event} <input name="events" value="${escape(event)}"></label>`).join('')}<label>${t.event} <input name="events"></label></fieldset>`
    }
  } else fields = `<p>${action === 'rotate' ? t.confirmRotate : t.confirmDelete}</p><input type="hidden" name="confirm" value="yes">`
  const retry = outcome?.status === 403 || !fields ? '' : `<form method="post" action="${escape(page)}"><input type="hidden" name="csrf" value="${escape(csrf)}"><input type="hidden" name="id" value="${escape(id)}">${fields}<button name="action" value="${escape(action)}">${t.retry}</button></form>`
  return new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><title>${t.title}</title></head><body><main><h1>${t.title}</h1><p role="alert">${escape(message)}</p>${retry}<p><a href="${escape(page)}">${t.back}</a></p></main></body></html>`, { status: outcome?.status ?? 503, headers })
}

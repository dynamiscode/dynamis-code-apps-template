import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type StripeSettings = {
  connection: { connected: boolean; accountId: string; environment: string }
  reviews: { id: number; objectType: string; objectId: string; amountMinor: number | null; currency: string; providerStatus: string; reconciliationStatus: string }[]
  canManage: boolean
  canRead: boolean
  canReconcile: boolean
  page: number
  hasNext: boolean
}

const base = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/stripe`

export const loadStripeSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; page: number }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<StripeSettings>(context, { path: `${base(data.workspaceId)}?page=${data.page}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load Stripe settings' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { ...result, csrf: context.csrfCookie } : result
  })

export const handleStripeForm = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/stripe`
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: page, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const pageNumber = Number(value('page'))
  const returnPage = Number.isInteger(pageNumber) && pageNumber > 1 && pageNumber <= 10000 ? `${page}?page=${pageNumber}` : page
  const action = value('action')
  if (action !== 'connect' && action !== 'disconnect' && action !== 'reconcile') return new Response('Invalid action.', { status: 400, headers })
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const resultPage = (status: number, message: string, content = '') => retryPage({
    lang: es ? 'es' : 'en', title: 'Stripe', message: escapeHTML(message), content,
    backLink: { href: escapeHTML(returnPage), label: t('Back to Stripe settings', 'Volver a la configuración de Stripe') }, status, headers,
  })
  const reviewId = value('reviewId')
  const status = value('status')
  if ((action === 'connect' && (!value('environment') || !value('apiKey') || !value('webhookSecret'))) || (action === 'reconcile' && (!/^[1-9][0-9]*$/.test(reviewId) || !status))) {
    return resultPage(422, t('Failed: complete all required fields and try again.', 'Falló: completa todos los campos obligatorios e inténtalo de nuevo.'))
  }
  const path = action === 'connect' ? base(workspaceId) : action === 'disconnect' ? `${base(workspaceId)}/disconnect` : `${base(workspaceId)}/reviews/${encodeURIComponent(reviewId)}/reconcile`
  const body = action === 'connect' ? { environment: value('environment'), apiKey: value('apiKey'), webhookSecret: value('webhookSecret') } : action === 'reconcile' ? { status, note: value('note') } : undefined
  try {
    const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path, method: 'POST', csrf, ...(body ? { body: JSON.stringify(body) } : {}) })
    if (!response.ok) return resultPage(response.status, response.status >= 500
      ? t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.')
      : t('Failed: the request was not accepted. Review your permissions and details before trying again.', 'Falló: la solicitud no fue aceptada. Revisa tus permisos y datos antes de volver a intentarlo.'))
    if (action === 'connect') {
      const result: { endpointToken?: unknown } = await response.json()
      if (typeof result.endpointToken !== 'string' || !result.endpointToken) return resultPage(502, t('Outcome unknown. Review the current connection before trying again.', 'Resultado desconocido. Revisa la conexión actual antes de volver a intentarlo.'))
      const webhookURL = `${request.headers.get('origin')}/webhooks/stripe/${encodeURIComponent(result.endpointToken)}`
      const events = ['payment_intent.succeeded', 'refund.created', 'refund.updated', 'refund.failed', 'charge.dispute.created', 'charge.dispute.closed']
      return resultPage(200, t('Connection confirmed. Save this webhook URL now; it is not shown again here.', 'Conexión confirmada. Guarda esta URL del webhook ahora; aquí no se volverá a mostrar.'), `<p><strong>${t('Webhook URL', 'URL del webhook')}</strong></p><p><code>${escapeHTML(webhookURL)}</code></p><p>${t('Configure this endpoint in Stripe with API version 2026-10-28.endive and these events:', 'Configura este endpoint en Stripe con la versión de API 2026-10-28.endive y estos eventos:')}</p><ul>${events.map(event => `<li><code>${event}</code></li>`).join('')}</ul><p>${t('Your public proxy must route this webhook path to the application server.', 'El proxy público debe dirigir esta ruta de webhook al servidor de la aplicación.')}</p>`)
    }
    return new Response(null, { status: 303, headers: { ...headers, Location: returnPage } })
  } catch {
    return resultPage(502, t('Outcome unknown. Review the current settings before trying again.', 'Resultado desconocido. Revisa la configuración actual antes de volver a intentarlo.'))
  }
})

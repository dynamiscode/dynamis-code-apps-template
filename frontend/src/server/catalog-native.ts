import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem } from './private-ui'
import type { WorkspaceCatalogContext } from './private-ui-types'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export async function handleCatalogCreate(request: Request, rawWorkspaceId: string): Promise<Response> {
  const headers = { 'Cache-Control': 'private, no-store' }
  const workspaceId = Number(rawWorkspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  const cookies = getCookies()
  if (!cookies['__Host-session']) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page + '?create=true')}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies['__Host-csrf']) return new Response('Invalid CSRF token', { status: 403, headers })
  const name = text('name')
  const duration = text('duration_minutes')
  const amount = text('amount')
  const currency = text('currency')
  const spanish = text('locale') === 'es'
  const parsedDuration = duration.trim() === '' ? null : Number(duration)
  const validDuration = parsedDuration === null || (Number.isSafeInteger(parsedDuration) && parsedDuration > 0)
  let response: Response | undefined
  if (validDuration) {
    response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/catalog`, method: 'POST', session: cookies['__Host-session'], csrf,
      origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined,
      body: JSON.stringify({ name, durationMinutes: parsedDuration, price: { amount: amount.trim() || null, currency, variant: 'Standard', eligibility: '' } }),
    }).catch(() => undefined)
    if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: `${page}?created=1` } })
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const contextResponse = await privateUIFetch({
    path: `/_internal/ui/v1/workspaces/${workspaceId}/catalog`, method: 'GET', session: cookies['__Host-session'],
    requestId: request.headers.get('x-request-id') ?? undefined,
  }).catch(() => undefined)
  const context: WorkspaceCatalogContext | null = contextResponse?.ok
    ? await contextResponse.json().catch(() => null) : null
  const currencies = context?.catalogEnabled && context.canCreate ? context.currencies : []
  const options = currencies.map((item) =>
    `<option value="${escapeHTML(item.code)}"${item.code === currency ? ' selected' : ''}>${escapeHTML(item.code)} — ${item.decimals}</option>`,
  ).join('')
  const unavailable = !currencies.some((item) => item.code === currency)
    ? `<option value="" selected disabled>${escapeHTML(currency || (spanish ? 'Selecciona una moneda' : 'Select a currency'))}</option>` : ''
  const labels = spanish
    ? { title: 'Añadir entrada', name: 'Nombre', duration: 'Duración en minutos (opcional)', amount: 'Precio (opcional)', currency: 'Moneda', retry: 'Crear', back: 'Volver al catálogo', invalid: 'Revisa los campos obligatorios, la duración y el precio.', forbidden: 'No tienes permiso para hacer este cambio.', failure: 'No se pudo completar la solicitud. Revisa el catálogo antes de volver a intentarlo.' }
    : { title: 'Add entry', name: 'Name', duration: 'Duration in minutes (optional)', amount: 'Price (optional)', currency: 'Currency', retry: 'Create', back: 'Back to catalog', invalid: 'Check the required fields, duration, and price.', forbidden: 'You do not have permission to make this change.', failure: 'The request could not be completed. Check the catalog before trying again.' }
  const message = !validDuration || problem?.code === 'catalog-invalid' ? labels.invalid : response?.status === 403 ? labels.forbidden : labels.failure
  return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1><p role="alert">${message}</p><form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><p><label>${labels.name} <input name="name" value="${escapeHTML(name)}" required></label></p><p><label>${labels.duration} <input name="duration_minutes" type="number" min="1" step="1" value="${escapeHTML(duration)}"></label></p><p><label>${labels.amount} <input name="amount" inputmode="decimal" value="${escapeHTML(amount)}"></label></p><p><label>${labels.currency} <select name="currency" required>${unavailable}${options}</select></label></p><button type="submit"${currencies.length ? '' : ' disabled'}>${labels.retry}</button></form><p><a href="${escapeHTML(page)}">${labels.back}</a></p></main></body></html>`, {
    status: response?.status ?? (validDuration ? 503 : 422), headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' },
  })
}

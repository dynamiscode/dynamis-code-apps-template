import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { StockView } from './stock'

export async function handleStockMutation(request: Request, rawWorkspaceId: string, form: FormData): Promise<Response> {
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const entry = text('entry')
  const filters = new URLSearchParams()
  const incoming = new URL(request.url).searchParams
  for (const key of ['includeArchived', 'sort', 'direction']) {
    const value = incoming.get(key)
    if (value) filters.set(key, value)
  }
  const basePage = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  const formPage = filters.size ? `${basePage}?${filters}` : basePage
  filters.set('entry', entry)
  const page = `${basePage}?${filters}`
  const cookies = getCookies()
  const signedOut = requireSessionRedirect({ session: cookies[sessionCookieName], returnTo: page, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request) || !text('csrf') || text('csrf') !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  if (!entry) return new Response('Invalid form', { status: 400, headers })
  const spanish = localeFromForm(form) === 'es'
  const labels = spanish ? {
    title: 'Ajuste de existencias', review: 'Revisar ajuste', confirm: 'Confirmar ajuste', cancel: 'Cancelar', retry: 'Revisar de nuevo',
    change: 'Cambio', date: 'Fecha', reason: 'Motivo', current: 'Existencias actuales', result: 'Existencias resultantes',
    invalid: 'Introduce un cambio entero distinto de cero, una fecha y un motivo. Las existencias no pueden ser negativas.',
    conflict: 'Las existencias cambiaron. Revisa el ajuste con la cantidad actual antes de confirmarlo.',
    forbidden: 'No tienes permiso para modificar las existencias.', failure: 'No se pudo completar la solicitud. Revisa los datos y vuelve a intentarlo.', back: 'Volver al elemento',
  } : {
    title: 'Stock adjustment', review: 'Review adjustment', confirm: 'Confirm adjustment', cancel: 'Cancel', retry: 'Review again',
    change: 'Change', date: 'Date', reason: 'Reason', current: 'Current stock', result: 'Resulting stock',
    invalid: 'Enter a nonzero whole-unit change, a date and a reason. Stock cannot be negative.',
    conflict: 'Stock changed. Review the adjustment against the current quantity before confirming.',
    forbidden: 'You do not have permission to change stock.', failure: 'The request could not be completed. Check the details and try again.', back: 'Back to item',
  }
  const base = `/_internal/ui/v1/workspaces/${workspaceId}/catalog/${encodeURIComponent(entry)}/stock`
  const context = { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const action = text('action')
  const quantityText = text('quantity')
  const quantity = Number(quantityText)
  const date = text('effectiveOn')
  const reason = text('reason')
  const unit = text('unit')
  const thresholdText = text('threshold')
  const threshold = thresholdText === '' ? null : Number(thresholdText)
  const operationKey = text('operationKey') || crypto.randomUUID()
  const fields = hiddenField('csrf', text('csrf')) + hiddenField('locale', spanish ? 'es' : 'en') + hiddenField('entry', entry) + hiddenField('operationKey', operationKey)
  const formAction = escapeHTML(formPage)
  const adjustmentForm = (message: string, status: number) => retryPage({ lang: spanish ? 'es' : 'en', title: labels.title, content: `<p id="stock-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${formAction}">${fields}${hiddenField('action', 'stock-review')}<p><label>${labels.change} <input name="quantity" type="number" step="1" value="${escapeHTML(quantityText)}" aria-describedby="stock-error" required></label></p><p><label>${labels.date} <input name="effectiveOn" type="date" value="${escapeHTML(date)}" aria-describedby="stock-error" required></label></p><p><label>${labels.reason} <textarea name="reason" aria-describedby="stock-error" required>${escapeHTML(reason)}</textarea></label></p><button type="submit">${labels.retry}</button></form>`, backLink: { href: escapeHTML(page), label: labels.back }, status, headers })
  const isEnable = action === 'stock-enable'
  const validQuantity = quantityText.trim() !== '' && Number.isSafeInteger(quantity) && (isEnable ? quantity >= 0 : quantity !== 0)
  const validThreshold = threshold === null || (Number.isSafeInteger(threshold) && threshold >= 0)
  const enableForm = (message: string, status: number) => retryPage({ lang: spanish ? 'es' : 'en', title: labels.title, content: `<p id="stock-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${formAction}">${fields}${hiddenField('action', 'stock-enable')}<p><label>${spanish ? 'Unidad' : 'Unit'} <input name="unit" value="${escapeHTML(unit)}" aria-describedby="stock-error" required></label></p><p><label>${spanish ? 'Cantidad inicial' : 'Opening quantity'} <input type="number" name="quantity" min="0" step="1" value="${escapeHTML(quantityText)}" aria-describedby="stock-error" required></label></p><p><label>${spanish ? 'Umbral bajo (opcional)' : 'Low-stock threshold (optional)'} <input type="number" name="threshold" min="0" step="1" value="${escapeHTML(thresholdText)}" aria-describedby="stock-error"></label></p><p><label>${labels.date} <input type="date" name="effectiveOn" value="${escapeHTML(date)}" aria-describedby="stock-error" required></label></p><button type="submit">${spanish ? 'Activar' : 'Enable'}</button></form>`, backLink: { href: escapeHTML(page), label: labels.back }, status, headers })
  if (!validQuantity || !date || (isEnable ? !unit.trim() || !validThreshold : !reason.trim())) {
    return isEnable ? enableForm(labels.invalid, 422) : adjustmentForm(labels.invalid, 422)
  }
  if (action === 'stock-review') {
    const response = await fetchAuthed(context, { path: base, method: 'GET' }).catch(() => null)
    if (!response?.ok) return adjustmentForm(response?.status === 403 ? labels.forbidden : labels.failure, response?.status ?? 503)
    const view: StockView = await response.json()
    if (!view.canAdjust || !view.stock) return adjustmentForm(labels.forbidden, 403)
    const result = view.stock.quantity + quantity
    if (!Number.isSafeInteger(result) || result < 0) return adjustmentForm(labels.invalid, 422)
    const reviewFields = fields + hiddenField('action', 'stock-confirm') + hiddenField('quantity', quantityText) + hiddenField('effectiveOn', date) + hiddenField('reason', reason) + hiddenField('revision', view.stock.revision)
    return retryPage({ lang: spanish ? 'es' : 'en', title: labels.review, message: labels.review, content: `<dl><dt>${labels.current}</dt><dd>${view.stock.quantity} ${escapeHTML(view.stock.unit)}</dd><dt>${labels.change}</dt><dd>${quantity > 0 ? '+' : ''}${quantity}</dd><dt>${labels.result}</dt><dd>${result} ${escapeHTML(view.stock.unit)}</dd><dt>${labels.date}</dt><dd>${escapeHTML(date)}</dd><dt>${labels.reason}</dt><dd>${escapeHTML(reason)}</dd></dl><form method="post" action="${formAction}">${reviewFields}<button type="submit">${labels.confirm}</button></form>`, backLink: { href: escapeHTML(page), label: labels.cancel }, status: 200, headers })
  }
  if (!isEnable && action !== 'stock-confirm') return new Response('Invalid form', { status: 400, headers })
  const body = isEnable ? { unit, quantity, threshold, effectiveOn: date, operationKey } : { quantity, effectiveOn: date, reason, operationKey, expectedRevision: Number(text('revision')) }
  const response = await fetchAuthed(context, { path: `${base}/${isEnable ? 'enable' : 'adjustments'}`, method: 'POST', csrf: text('csrf'), body: JSON.stringify(body) }).catch(() => null)
  if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: `${page}&stockSaved=1` } })
  const message = response?.status === 409 ? labels.conflict : response?.status === 403 ? labels.forbidden : response?.status === 400 || response?.status === 422 ? labels.invalid : labels.failure
  if (!isEnable) return adjustmentForm(message, response?.status ?? 503)
  return enableForm(message, response?.status ?? 503)
}

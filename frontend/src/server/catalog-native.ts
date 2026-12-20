import { getCookies } from '@tanstack/react-start/server'
import { handleStockMutation } from './stock-native'
import { handlePurchaseMutation } from './purchase-native'
import { handleCostLotMutation } from './cost-lot-native'
import { handleConsumptionMutation } from './consumption-native'
import { handleSaleMutation } from './sale-native'
import { fetchAuthed, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, fetchRetryContext, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { WorkspaceCatalogContext } from './private-ui-types'

export async function handleCatalogCreate(request: Request, rawWorkspaceId: string): Promise<Response> {
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  const cookies = getCookies()
  const signedOut = requireSessionRedirect({ session: cookies[sessionCookieName], returnTo: `${page}?create=true`, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request)) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const name = text('name')
  const duration = text('duration_minutes')
  const amount = text('amount')
  const currency = text('currency')
  const spanish = localeFromForm(form) === 'es'
  const parsedDuration = duration.trim() === '' ? null : Number(duration)
  const validDuration = parsedDuration === null || (Number.isSafeInteger(parsedDuration) && parsedDuration > 0)
  let response: Response | undefined
  if (validDuration) {
    response = await fetchAuthed(
      { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined },
      {
        path: `/_internal/ui/v1/workspaces/${workspaceId}/catalog`, method: 'POST', csrf,
        body: JSON.stringify({ name, durationMinutes: parsedDuration, price: { amount: amount.trim() || null, currency, variant: 'Standard', eligibility: '' } }),
      },
    ).catch(() => undefined)
    if (response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: `${page}?created=1` } })
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const context = await fetchRetryContext<WorkspaceCatalogContext>(fetchAuthed(
    { session: cookies[sessionCookieName], origin: undefined, requestId: request.headers.get('x-request-id') ?? undefined },
    { path: `/_internal/ui/v1/workspaces/${workspaceId}/catalog/context`, method: 'GET' },
  ))
  const currencies = context?.catalogEnabled && context.canCreate ? context.currencies : []
  const options = currencies.map((item) =>
    `<option value="${escapeHTML(item.code)}"${item.code === currency ? ' selected' : ''}>${escapeHTML(item.code)} — ${item.decimals}</option>`,
  ).join('')
  const unavailable = !currencies.some((item) => item.code === currency)
    ? `<option value="" selected disabled>${escapeHTML(currency || (spanish ? 'Selecciona una moneda' : 'Select a currency'))}</option>` : ''
  const labels = spanish
    ? { title: 'Nuevo elemento', name: 'Nombre', duration: 'Duración en minutos (opcional)', amount: 'Precio (opcional)', currency: 'Moneda', retry: 'Crear', back: 'Volver al catálogo', invalid: 'Revisa los campos obligatorios, la duración y el precio.', forbidden: 'No tienes permiso para hacer este cambio.', failure: 'No se pudo completar la solicitud. Revisa el catálogo antes de volver a intentarlo.' }
    : { title: 'New item', name: 'Name', duration: 'Duration in minutes (optional)', amount: 'Price (optional)', currency: 'Currency', retry: 'Create', back: 'Back to catalog', invalid: 'Check the required fields, duration, and price.', forbidden: 'You do not have permission to make this change.', failure: 'The request could not be completed. Check the catalog before trying again.' }
  const message = !validDuration || problem?.code === 'catalog-invalid' ? labels.invalid : response?.status === 403 ? labels.forbidden : labels.failure
  return retryPage({ lang: spanish ? 'es' : 'en', title: labels.title, message, content: `<form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><p><label>${labels.name} <input name="name" value="${escapeHTML(name)}" required></label></p><p><label>${labels.duration} <input name="duration_minutes" type="number" min="1" step="1" value="${escapeHTML(duration)}"></label></p><p><label>${labels.amount} <input name="amount" inputmode="decimal" value="${escapeHTML(amount)}"></label></p><p><label>${labels.currency} <select name="currency" required>${unavailable}${options}</select></label></p><button type="submit"${currencies.length ? '' : ' disabled'}>${labels.retry}</button></form>`, backLink: { href: escapeHTML(page), label: labels.back }, viewport: 'width=device-width,initial-scale=1', status: response?.status ?? (validDuration ? 503 : 422), headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
}

export async function handleCatalogMutation(request: Request, rawWorkspaceId: string): Promise<Response> {
  const headers = { ...SECURITY_HEADERS }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  let form: FormData
  try { form = await request.clone().formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const action = text('action')
  if (action.startsWith('stock-')) return handleStockMutation(request, rawWorkspaceId, form)
  if (action.startsWith('purchase-')) return handlePurchaseMutation(request, rawWorkspaceId, form)
  if (action.startsWith('cost-lot-')) return handleCostLotMutation(request, rawWorkspaceId, form)
  if (action.startsWith('consumption-')) return handleConsumptionMutation(request, rawWorkspaceId, form)
  if (action.startsWith('sale-')) return handleSaleMutation(request, rawWorkspaceId, form)
  if (!action) return handleCatalogCreate(request, rawWorkspaceId)
  const cookies = getCookies()
  const signedOut = requireSessionRedirect({ session: cookies[sessionCookieName], returnTo: page, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request)) return new Response('Forbidden', { status: 403, headers })
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const entryId = text('entry')
  const priceId = text('price')
  const actions = ['edit-entry', 'archive', 'restore', 'delete-entry', 'add-price', 'edit-price', 'delete-price']
  if (!actions.includes(action) || !entryId || ((action === 'edit-price' || action === 'delete-price') && !priceId)) {
    return new Response('Invalid form', { status: 400, headers })
  }
  const durationText = text('duration_minutes')
  const duration = durationText.trim() === '' ? null : Number(durationText)
  const revision = Number(text('revision'))
  const validDuration = duration === null || (Number.isSafeInteger(duration) && duration > 0)
  const validRevision = text('revision') !== '' && Number.isSafeInteger(revision) && revision > 0
  const confirmed = text('confirm') === 'true'
  const price = { mode: text('mode'), amount: text('mode') === 'manual' || !text('amount').trim() ? null : text('amount').trim(), currency: text('currency'), variant: text('variant'), eligibility: text('eligibility') }
  const base = `/_internal/ui/v1/workspaces/${workspaceId}/catalog/${encodeURIComponent(entryId)}`
  const path = action === 'edit-entry' ? `${base}/edit`
    : action === 'archive' || action === 'restore' ? `${base}/${action === 'archive' ? 'archive' : 'unarchive'}`
      : action === 'delete-entry' ? `${base}/delete`
        : action === 'add-price' ? `${base}/prices`
          : `${base}/prices/${encodeURIComponent(priceId)}/${action === 'edit-price' ? 'edit' : 'delete'}`
  const body = action === 'edit-entry' ? { name: text('name'), durationMinutes: duration, revision }
    : action === 'archive' ? { archived: true }
      : action === 'delete-entry' ? { confirm: confirmed }
        : action === 'add-price' ? price
          : action === 'edit-price' ? { ...price, revision } : {}
  const valid = (action !== 'edit-entry' || (validDuration && validRevision))
    && (action !== 'edit-price' || validRevision)
    && ((action !== 'delete-entry' && action !== 'delete-price') || confirmed)
  let response: Response | undefined
  if (valid) {
    response = await fetchAuthed(
      { session: cookies[sessionCookieName], origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined },
      { path, method: 'POST', csrf, body: JSON.stringify(body) },
    ).catch(() => undefined)
    if (response?.ok) {
      const location = action === 'delete-entry' ? page : `${page}?entry=${encodeURIComponent(entryId)}`
      return new Response(null, { status: 303, headers: { ...headers, Location: location } })
    }
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const contextResponse = await fetchAuthed(
    { session: cookies[sessionCookieName], origin: undefined, requestId: request.headers.get('x-request-id') ?? undefined },
    { path: `/_internal/ui/v1/workspaces/${workspaceId}/catalog/context`, method: 'GET' },
  ).catch(() => undefined)
  const context: WorkspaceCatalogContext | null = contextResponse?.ok ? await contextResponse.json().catch(() => null) : null
  const entry = context?.entries.find((item) => item.id === entryId)
  const currentPrice = entry?.prices.find((item) => item.id === priceId)
  const allowed = action === 'edit-entry' ? context?.catalogEnabled && context.canUpdate
    : action === 'archive' ? context?.catalogEnabled && context.canArchive
      : action === 'restore' ? context?.catalogEnabled && context.canRestore
        : action === 'delete-entry' ? context?.canDelete
          : action === 'add-price' ? context?.catalogEnabled && context.canPriceCreate && !entry?.archived
            : action === 'edit-price' ? context?.catalogEnabled && context.canPriceUpdate
              : context?.catalogEnabled && context.canPriceDelete
  const spanish = localeFromForm(form) === 'es'
  const labels = spanish
    ? { title: 'Revisar cambio', invalid: 'Revisa los campos y vuelve a intentarlo.', conflict: 'Los datos cambiaron. Revisa los valores actuales antes de volver a intentarlo.', last: 'Una entrada debe tener al menos un precio.', inUse: 'Esta entrada está en uso. Archívala en lugar de eliminarla.', forbidden: 'No tienes permiso para hacer este cambio.', failure: 'No se pudo completar la solicitud.', retry: 'Confirmar', back: 'Volver al catálogo', name: 'Nombre', duration: 'Duración en minutos', mode: 'Tipo de precio', manual: 'Precio manual', fixed: 'Precio fijo', amount: 'Importe', currency: 'Moneda', variant: 'Variante', eligibility: 'Elegibilidad', current: 'Valor actual', confirmEntry: '¿Eliminar esta entrada permanentemente?', confirmPrice: '¿Eliminar este precio permanentemente?' }
    : { title: 'Review change', invalid: 'Check the fields and try again.', conflict: 'The data changed. Review the current values before retrying.', last: 'An entry must have at least one price.', inUse: 'This entry is in use. Archive it instead of deleting it.', forbidden: 'You do not have permission to make this change.', failure: 'The request could not be completed.', retry: 'Confirm', back: 'Back to catalog', name: 'Name', duration: 'Duration in minutes', mode: 'Pricing mode', manual: 'Manual price', fixed: 'Fixed price', amount: 'Amount', currency: 'Currency', variant: 'Variant', eligibility: 'Eligibility', current: 'Current value', confirmEntry: 'Delete this entry permanently?', confirmPrice: 'Delete this price permanently?' }
  const message = !valid || problem?.code === 'catalog-invalid' ? labels.invalid
    : problem?.code === 'catalog-changed' || problem?.code === 'catalog-price-conflict' ? labels.conflict
      : problem?.code === 'catalog-last-price' ? labels.last
        : problem?.code === 'catalog-in-use' ? labels.inUse
          : response?.status === 403 ? labels.forbidden : labels.failure
  const field = (name: string, label: string, value: string, extra = '') => `<p><label>${label} <input name="${name}" value="${escapeHTML(value)}" ${extra}></label></p>`
  const options = (context?.currencies ?? []).map((item) => `<option value="${escapeHTML(item.code)}"${item.code === text('currency') ? ' selected' : ''}>${escapeHTML(item.code)} — ${item.decimals}</option>`).join('')
  const missingCurrency = !context?.currencies.some((item) => item.code === text('currency')) ? `<option value="${escapeHTML(text('currency'))}" selected>${escapeHTML(text('currency'))}</option>` : ''
  const editing = action === 'edit-entry' || action === 'edit-price'
  const latestRevision = action === 'edit-entry' ? entry?.revision : currentPrice?.revision
  const current = editing && latestRevision ? `<p>${labels.current}: ${escapeHTML(action === 'edit-entry' ? `${entry?.name ?? ''} — ${entry?.durationMinutes ?? ''}` : `${currentPrice?.variant ?? ''} — ${currentPrice?.amount ?? labels.manual} ${currentPrice?.currency ?? ''} — ${currentPrice?.eligibility ?? ''}`)}</p>` : ''
  const fields = action === 'edit-entry'
    ? field('name', labels.name, text('name'), 'required') + field('duration_minutes', labels.duration, durationText, 'type="number" min="1" step="1"')
    : action === 'add-price' || action === 'edit-price'
      ? `<p><label>${labels.mode} <select name="mode"><option value="manual"${text('mode') === 'manual' ? ' selected' : ''}>${labels.manual}</option><option value="fixed"${text('mode') === 'fixed' ? ' selected' : ''}>${labels.fixed}</option></select></label></p>${field('amount', labels.amount, text('amount'), 'inputmode="decimal"')}<p><label>${labels.currency} <select name="currency" required>${missingCurrency}${options}</select></label></p>${field('variant', labels.variant, text('variant'), 'required')}${field('eligibility', labels.eligibility, text('eligibility'))}`
      : action === 'delete-entry' ? `<p>${labels.confirmEntry}</p>` : action === 'delete-price' ? `<p>${labels.confirmPrice}</p>` : ''
  const canRetry = Boolean(allowed && entry && (!editing || latestRevision) && (action !== 'delete-price' || currentPrice))
  const retry = canRetry ? `<form method="post" action="${escapeHTML(page)}">${hiddenField('csrf', csrf)}${hiddenField('locale', spanish ? 'es' : 'en')}${hiddenField('action', action)}${hiddenField('entry', entryId)}${hiddenField('price', priceId)}${editing ? hiddenField('revision', String(latestRevision)) : ''}${fields}<button type="submit" name="confirm" value="true">${labels.retry}</button></form>` : `<fieldset disabled>${fields}</fieldset>`
  return retryPage({ lang: spanish ? 'es' : 'en', title: labels.title, message, content: `${current}${retry}`, backLink: { href: escapeHTML(page + '?entry=' + encodeURIComponent(entryId)), label: labels.back }, viewport: 'width=device-width,initial-scale=1', status: response?.status ?? (valid ? 503 : 422), headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
}

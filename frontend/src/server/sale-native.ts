import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, getShellOrNull } from './native-form'
import type { WorkspaceCatalogContext } from './private-ui-types'
import type { StockView } from './stock'

type SaleRow = { id: string; movementId: string; correctionOf: string; quantity: number; agreedPriceMinor: string; currency: string; currencyDecimals: number; effectiveOn: string; reason: string }
type SaleHistory = { sales: SaleRow[]; canSell: boolean; canCorrect: boolean }

export async function handleSaleMutation(request: Request, rawWorkspaceId: string, form: FormData): Promise<Response> {
  const headers = { ...SECURITY_HEADERS, 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const entry = value('entry')
  const action = value('action')
  const correction = action.startsWith('sale-correction-')
  if (!entry || !['sale-start', 'sale-edit', 'sale-review', 'sale-confirm', 'sale-correction-start', 'sale-correction-edit', 'sale-correction-review', 'sale-correction-confirm'].includes(action)) return new Response('Invalid form', { status: 400, headers })
  const filters = new URLSearchParams()
  const incoming = new URL(request.url).searchParams
  for (const key of ['includeArchived', 'sort', 'direction']) { const item = incoming.get(key); if (item) filters.set(key, item) }
  const base = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  const formPage = filters.size ? `${base}?${filters}` : base
  filters.set('entry', entry)
  const itemPage = `${base}?${filters}`
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: itemPage, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request) || !value('csrf') || value('csrf') !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  const es = localeFromForm(form) === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const context = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const api = `/_internal/ui/v1/workspaces/${workspaceId}`
  const operationKey = value('operationKey') || crypto.randomUUID()
  const fields = ['priceId', 'quantity', 'agreedPrice', 'currency', 'effectiveOn', 'reason', 'saleId', 'expectedRevision', 'expectedPriceRevision']
  const common = hiddenField('csrf', value('csrf')) + hiddenField('locale', es ? 'es' : 'en') + hiddenField('entry', entry) + hiddenField('operationKey', operationKey)
  const hidden = () => common + fields.map(key => hiddenField(key, value(key))).join('')
  const fieldClass = 'min-h-11 w-full min-w-0 max-w-full rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
  const buttonClass = 'min-h-11 w-fit rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
  const page = async (title: string, content: string, status = 200) => {
    const shell = await getShellOrNull(context, workspaceId)
    const theme = shell?.user.theme === 'light' ? 'brand-light' : shell?.user.theme === 'dark' ? 'brand-dark' : 'brand'
    return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="/workspaces/${workspaceId}/engagements/actions/recovery-style"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4 break-words"><h1 class="text-2xl font-semibold">${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemPage)}">${t('Back to item', 'Volver al elemento')}</a></p></main></body></html>`, { status, headers })
  }
  const read = async <T,>(path: string): Promise<T | null> => {
    try { const response = await fetchAuthed(context, { path: `${api}${path}`, method: 'GET' }); return response.ok ? await response.json() as T : null } catch { return null }
  }
  const unknown = (status: number) => page(t('Result unknown', 'Resultado desconocido'), `<p role="alert">${t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button class="${buttonClass}" name="action" value="${correction ? 'sale-correction-confirm' : 'sale-confirm'}">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, status)
  let error = ''
  let errorStatus = 200
  if (action === 'sale-confirm' || action === 'sale-correction-confirm') {
    const body = correction
      ? { effectiveOn: value('effectiveOn'), reason: value('reason'), expectedRevision: Number(value('expectedRevision')), operationKey }
      : { priceId: value('priceId'), quantity: Number(value('quantity')), agreedPrice: value('agreedPrice'), currency: value('currency'), effectiveOn: value('effectiveOn'), reason: value('reason'), expectedRevision: Number(value('expectedRevision')), expectedPriceRevision: Number(value('expectedPriceRevision')), operationKey }
    const suffix = correction ? `/${encodeURIComponent(value('saleId'))}/corrections` : ''
    try {
      const response = await fetchAuthed(context, { path: `${api}/catalog/${encodeURIComponent(entry)}/sales${suffix}`, method: 'POST', csrf: value('csrf'), body: JSON.stringify(body) })
      if (response.ok) {
        const result: { sale?: SaleRow } = await response.json()
        if (!result.sale?.id || !result.sale.movementId) return unknown(502)
        return page(t('Sale recorded', 'Venta registrada'), `<p role="status">${correction ? t('The sale was canceled with a compensating stock movement.', 'La venta se canceló con un movimiento compensatorio de existencias.') : t('The sale and stock movement were recorded. No payment was recorded.', 'Se registraron la venta y el movimiento de existencias. No se registró ningún pago.')}</p><p><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemPage)}#sale-${encodeURIComponent(result.sale.id)}">${t('View sale', 'Ver venta')}</a> · <a class="text-primary underline underline-offset-4" href="${escapeHTML(itemPage)}#movement-${encodeURIComponent(result.sale.movementId)}">${t('View stock movement', 'Ver movimiento de existencias')}</a></p>`)
      }
      if (response.status >= 500) return unknown(response.status)
      const problem: unknown = await response.json().catch(() => null)
      const code = problem && typeof problem === 'object' && 'code' in problem ? problem.code : ''
      error = code === 'stock-backdated-conflict' ? t('This date conflicts with later stock costs. Choose a later date or reconcile inventory history.', 'Esta fecha entra en conflicto con costos posteriores. Elige una fecha posterior o concilia el historial de existencias.')
        : code === 'stock-uncosted' ? t('Record supported acquisition costs for uncosted stock before selling it.', 'Registra costos de adquisición respaldados para las unidades sin costo antes de venderlas.')
          : response.status === 409 ? t('Stock or the listed price changed, or stock is insufficient. Review the current details and your draft.', 'Las existencias o el precio de catálogo cambiaron, o no hay suficientes existencias. Revisa los datos actuales y tu borrador.')
            : response.status === 403 ? t('Your access may have changed. Only owners and admins can change a fixed price; use the listed price or ask an owner or admin.', 'Tu acceso puede haber cambiado. Solo los propietarios y administradores pueden cambiar un precio fijo; usa el precio de catálogo o consulta a un propietario o administrador.')
              : t('Check the sale details and try again.', 'Revisa los datos de la venta e inténtalo de nuevo.')
      errorStatus = response.status
    } catch { return unknown(502) }
  }
  const [stock, catalog, history] = await Promise.all([
    read<StockView>(`/catalog/${encodeURIComponent(entry)}/stock`), read<WorkspaceCatalogContext>('/catalog/context'), read<SaleHistory>(`/catalog/${encodeURIComponent(entry)}/sales`),
  ])
  const item = catalog?.entries.find(candidate => candidate.id === entry)
  const original = history?.sales.find(candidate => candidate.id === value('saleId') && !candidate.correctionOf)
  if (!stock?.stock || !item || !history || (correction ? !history.canCorrect || !original : !history.canSell || item.archived)) {
    const draft = fields.map(key => `<dt>${escapeHTML(key)}</dt><dd>${escapeHTML(value(key))}</dd>`).join('')
    return page(t('Sale unavailable', 'Venta no disponible'), `<p role="alert">${t('Required details or permissions are unavailable. Your draft is shown below.', 'Los datos o permisos necesarios no están disponibles. Tu borrador se muestra a continuación.')}</p><dl>${draft}</dl><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button class="${buttonClass}" name="action" value="${correction ? 'sale-correction-edit' : 'sale-edit'}">${t('Retry', 'Reintentar')}</button></form>`, 403)
  }
  const current = stock.stock
  const selected = item.prices.find(price => price.id === value('priceId')) ?? item.prices[0]
  if (action === 'sale-start' && selected) {
    form.set('priceId', selected.id)
    form.set('agreedPrice', selected.amount ?? '')
    form.set('currency', selected.currency)
  }
  const input = (name: string, label: string, type = 'text', extra = '') => `<label class="grid gap-1 font-medium">${escapeHTML(label)}<input class="${fieldClass}" id="${name}" name="${name}" type="${type}" value="${escapeHTML(value(name))}" ${extra}></label>`
  const edit = (message = '', status = 200) => {
    const prices = item.prices.map(price => `<option value="${escapeHTML(price.id)}"${price.id === value('priceId') ? ' selected' : ''}>${escapeHTML(`${price.variant} — ${price.amount ?? t('Manual price', 'Precio manual')} ${price.currency}`)}</option>`).join('')
    const saleFields = correction ? hiddenField('saleId', value('saleId')) : `<label class="grid gap-1 font-medium">${t('Catalog price', 'Precio de catálogo')}<select class="${fieldClass}" name="priceId" required>${prices}</select></label>${input('quantity', t('Whole units', 'Unidades enteras'), 'number', 'required min="1" step="1"')}${input('agreedPrice', t('Agreed unit price', 'Precio unitario acordado'), 'text', 'required inputmode="decimal"')}<p>${t('Only owners and admins can change a fixed price, and a reason is required.', 'Solo los propietarios y administradores pueden cambiar un precio fijo y deben indicar un motivo.')}</p>`
    return page(correction ? t('Cancel sale', 'Cancelar venta') : t('Record sale', 'Registrar venta'), `${message ? `<p role="alert" tabindex="-1" autofocus>${escapeHTML(message)}</p>` : ''}<p>${t('Current quantity', 'Cantidad actual')}: ${current.quantity} ${escapeHTML(current.unit)}</p>${correction && original ? `<p>${t('Original sale', 'Venta original')}: ${original.quantity} ${escapeHTML(current.unit)} — ${escapeHTML(original.effectiveOn)}</p>` : `<p>${t('The listed price is a starting value. Enter the agreed price. No payment will be recorded.', 'El precio de catálogo es un valor inicial. Introduce el precio acordado. No se registrará ningún pago.')}</p>`}<form class="grid gap-4" method="post" action="${escapeHTML(formPage)}">${common}${saleFields}${input('effectiveOn', t('Effective date', 'Fecha efectiva'), 'date', 'required')}${input('reason', correction ? t('Reason', 'Motivo') : t('Reason for a backdated sale or fixed-price override', 'Motivo de venta con fecha anterior o cambio de precio fijo'), 'text', correction ? 'required maxlength="1000"' : 'maxlength="1000"')}<button class="${buttonClass}" name="action" value="${correction ? 'sale-correction-review' : 'sale-review'}">${t('Review', 'Revisar')}</button></form>`, status)
  }
  if (action !== 'sale-review' && action !== 'sale-correction-review') return edit(error, errorStatus)
  const quantity = correction ? original?.quantity : Number(value('quantity'))
  const price = item.prices.find(candidate => candidate.id === value('priceId'))
  if (quantity === undefined || !Number.isSafeInteger(quantity) || quantity < 1 || (!correction && quantity > current.quantity)) return edit(t('Enter a quantity available in stock.', 'Introduce una cantidad disponible en existencias.'), 422)
  if (!value('effectiveOn') || (correction && !value('reason').trim())) return edit(t('Enter an effective date and required reason.', 'Introduce una fecha efectiva y el motivo requerido.'), 422)
  if (!correction && (!price || !/^\d+(?:\.\d+)?$/.test(value('agreedPrice')))) return edit(t('Select a price and enter a nonnegative agreed price.', 'Selecciona un precio e introduce un precio acordado no negativo.'), 422)
  if (!correction && price?.mode === 'fixed' && price.amount && /^\d+(?:\.\d+)?$/.test(price.amount)) {
    const canonicalAmount = (amount: string) => amount.replace(/^0+(?=\d)/, '').replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '')
    if (canonicalAmount(value('agreedPrice')) !== canonicalAmount(price.amount)) {
      if (!history.canCorrect) return edit(t('Only owners and admins can change a fixed price. Use the listed price or ask an owner or admin.', 'Solo los propietarios y administradores pueden cambiar un precio fijo. Usa el precio de catálogo o consulta a un propietario o administrador.'), 403)
      if (!value('reason').trim()) return edit(t('Enter a reason for changing the fixed price.', 'Introduce un motivo para cambiar el precio fijo.'), 422)
    }
  }
  if (price) {
    form.set('currency', price.currency)
    form.set('expectedPriceRevision', String(price.revision))
  }
  form.set('expectedRevision', String(current.revision))
  const digits = original?.agreedPriceMinor.padStart((original.currencyDecimals ?? 0) + 1, '0') ?? ''
  const originalPrice = original?.currencyDecimals ? `${digits.slice(0, -original.currencyDecimals)}.${digits.slice(-original.currencyDecimals)}` : digits
  return page(correction ? t('Review cancellation', 'Revisar cancelación') : t('Review sale', 'Revisar venta'), `<dl class="grid gap-3"><dt>${t('Item', 'Elemento')}</dt><dd>${escapeHTML(item.name)}</dd><dt>${t('Quantity', 'Cantidad')}</dt><dd>${quantity} ${escapeHTML(current.unit)}</dd>${correction && original ? `<dt>${t('Original unit price', 'Precio unitario original')}</dt><dd>${escapeHTML(originalPrice)} ${escapeHTML(original.currency)}</dd><dt>${t('Original date', 'Fecha original')}</dt><dd>${escapeHTML(original.effectiveOn)}</dd>` : `<dt>${t('Listed unit price', 'Precio unitario de catálogo')}</dt><dd>${escapeHTML(price?.amount ?? t('Manual', 'Manual'))} ${escapeHTML(value('currency'))}</dd><dt>${t('Agreed unit price', 'Precio unitario acordado')}</dt><dd>${escapeHTML(value('agreedPrice'))} ${escapeHTML(value('currency'))}</dd>`}<dt>${t('Date', 'Fecha')}</dt><dd>${escapeHTML(value('effectiveOn'))}</dd><dt>${t('Reason', 'Motivo')}</dt><dd>${escapeHTML(value('reason') || '—')}</dd><dt>${t('Resulting stock', 'Existencias resultantes')}</dt><dd>${correction ? current.quantity + quantity : current.quantity - quantity} ${escapeHTML(current.unit)}</dd></dl><p>${correction ? t('This adds a compensating movement and retains the original sale.', 'Esto añade un movimiento compensatorio y conserva la venta original.') : t('No payment will be recorded.', 'No se registrará ningún pago.')}</p><form class="grid gap-4" method="post" action="${escapeHTML(formPage)}">${hidden()}<button class="${buttonClass}" name="action" value="${correction ? 'sale-correction-confirm' : 'sale-confirm'}">${t('Confirm', 'Confirmar')}</button><button class="${buttonClass}" name="action" value="${correction ? 'sale-correction-edit' : 'sale-edit'}">${t('Edit draft', 'Editar borrador')}</button></form>`)
}

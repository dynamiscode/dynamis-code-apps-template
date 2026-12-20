import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, getShellOrNull } from './native-form'
import type { WorkspaceCatalogContext, WorkspacePaymentMethodsContext } from './private-ui-types'
import type { StockView } from './stock'
import type { FinanceList } from './finance-accounts'

type SaleReceiptView = { id: string; accountId: string; accountName: string; directId: string; movementId: string; transactionId: string; amountMinor: string; currency: string; currencyDecimals: number; effectiveOn: string; paymentMethod: string; supportReference: string; correctionOf: string }
type SaleRow = { id: string; movementId: string; correctionOf: string; quantity: number; agreedPriceMinor: string; saleValueMinor?: string; totalMinor?: string; marginMinor?: string | null; costAmounts?: { currency: string; currencyDecimals?: number; amountMinor: string }[]; currency: string; currencyDecimals: number; effectiveOn: string; reason: string; supportReference?: string; hasReceipt?: boolean; receipt?: SaleReceiptView | null }
type SaleHistory = { sales: SaleRow[]; canSell: boolean; canCorrect: boolean; canReceipt?: boolean }

const FIELD_CLASS = 'min-h-11 w-full min-w-0 max-w-full rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
const BUTTON_CLASS = 'min-h-11 w-fit max-w-full rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'

function formatMinor(minor: string, decimals: number): string | null {
  if (!/^-?\d+$/.test(minor) || !Number.isSafeInteger(decimals) || decimals < 0 || decimals > 18) return null
  const negative = minor.startsWith('-')
  const digits = (negative ? minor.slice(1) : minor).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  const fraction = decimals ? `.${digits.slice(-decimals)}` : ''
  return `${negative ? '-' : ''}${whole}${fraction}`
}

function validDate(value: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(Date.parse(`${value}T00:00:00Z`)) && new Date(`${value}T00:00:00Z`).toISOString().slice(0, 10) === value
}

function integerMinor(value: string, decimals: number): bigint | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(value.trim())
  if (!match || (match[2]?.length ?? 0) > decimals) return null
  return BigInt(match[1]) * 10n ** BigInt(decimals) + BigInt((match[2] ?? '').padEnd(decimals, '0') || '0')
}

export async function handleSaleMutation(request: Request, rawWorkspaceId: string, form: FormData): Promise<Response> {
  const headers = { ...SECURITY_HEADERS, 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const entry = value('entry')
  const action = value('action')
  const correction = action.startsWith('sale-correction-')
  const actions = ['sale-start', 'sale-edit', 'sale-review', 'sale-confirm', 'sale-correction-start', 'sale-correction-edit', 'sale-correction-review', 'sale-correction-confirm']
  if (!entry || !actions.includes(action)) return new Response('Invalid form', { status: 400, headers })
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
  const fields = ['priceId', 'quantity', 'agreedPrice', 'currency', 'effectiveOn', 'reason', 'saleId', 'expectedRevision', 'expectedPriceRevision', 'recordReceipt', 'accountId', 'paymentMethod', 'supportReference']
  const common = hiddenField('csrf', value('csrf')) + hiddenField('locale', es ? 'es' : 'en') + hiddenField('entry', entry) + hiddenField('operationKey', operationKey)
  const hidden = () => common + fields.filter(key => !correction || !['recordReceipt', 'accountId', 'paymentMethod', 'supportReference'].includes(key)).map(key => hiddenField(key, value(key))).join('')
  const page = async (title: string, content: string, status = 200) => {
    const shell = await getShellOrNull(context, workspaceId)
    const theme = shell?.user.theme === 'light' ? 'brand-light' : shell?.user.theme === 'dark' ? 'brand-dark' : 'brand'
    return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="/workspaces/${workspaceId}/engagements/actions/recovery-style"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4 break-words"><h1 class="text-2xl font-semibold">${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemPage)}">${escapeHTML(t('Back to item', 'Volver al elemento'))}</a></p></main></body></html>`, { status, headers })
  }
  const read = async <T,>(path: string): Promise<T | null> => {
    try { const response = await fetchAuthed(context, { path: `${api}${path}`, method: 'GET' }); return response.ok ? await response.json() as T : null } catch { return null }
  }
  const unknown = (status: number) => page(t('Result unknown', 'Resultado desconocido'), `<p role="alert" tabindex="-1" autofocus>${t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button class="${BUTTON_CLASS}" name="action" value="${correction ? 'sale-correction-confirm' : 'sale-confirm'}">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, status)
  let error = ''
  let errorStatus = 200
  let errorField = ''
  if (action === 'sale-confirm' || action === 'sale-correction-confirm') {
    const recordReceipt = value('recordReceipt') === '1' || value('recordReceipt') === 'true'
    const body = correction
      ? { effectiveOn: value('effectiveOn'), reason: value('reason'), expectedRevision: Number(value('expectedRevision')), operationKey }
      : { priceId: value('priceId'), quantity: Number(value('quantity')), agreedPrice: value('agreedPrice'), currency: value('currency'), effectiveOn: value('effectiveOn'), reason: value('reason'), expectedRevision: Number(value('expectedRevision')), expectedPriceRevision: Number(value('expectedPriceRevision')), recordReceipt, accountId: recordReceipt ? value('accountId') : '', paymentMethod: recordReceipt ? value('paymentMethod') : '', supportReference: value('supportReference'), operationKey }
    const suffix = correction ? `/${encodeURIComponent(value('saleId'))}/corrections` : ''
    try {
      const response = await fetchAuthed(context, { path: `${api}/catalog/${encodeURIComponent(entry)}/sales${suffix}`, method: 'POST', csrf: value('csrf'), body: JSON.stringify(body) })
      if (response.ok) {
        const result: { sale?: SaleRow; stock?: { quantity: number; unit: string } } = await response.json()
        if (!result.sale?.id || !result.sale.movementId) return unknown(502)
        const sale = result.sale
        const links = [`<li><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemPage)}#sale-${encodeURIComponent(sale.id)}">${t('View sale', 'Ver venta')}</a></li>`, `<li><a class="text-primary underline underline-offset-4" href="${escapeHTML(itemPage)}#movement-${encodeURIComponent(sale.movementId)}">${t('View stock movement', 'Ver movimiento de existencias')}</a></li>`]
        if (sale.receipt?.accountId && sale.receipt.movementId) links.push(`<li><a class="text-primary underline underline-offset-4" href="/workspaces/${encodeURIComponent(rawWorkspaceId)}/finance/accounts/${encodeURIComponent(sale.receipt.accountId)}#movement-${encodeURIComponent(sale.receipt.movementId)}">${correction ? t('View account reversal', 'Ver reversión de cuenta') : t('View account receipt', 'Ver recibo de cuenta')}</a></li>`)
        const status = correction
          ? t('Sale canceled with a compensating stock and cost movement. Original history is retained.', 'La venta se canceló con un movimiento compensatorio de existencias y costo. Se conserva el historial original.')
          : sale.receipt
            ? t('Sale and immediate receipt recorded. Stock was reduced and FIFO cost recognized. The account receipt is not bank settlement evidence.', 'Se registraron la venta y el recibo inmediato. Se redujeron las existencias y se reconoció el costo FIFO. El recibo en la cuenta no es prueba de liquidación bancaria.')
            : t('Sale recorded without a receipt. No payment was recorded.', 'Se registró la venta sin recibo. No se registró ningún pago.')
        return page(t('Sale recorded', 'Venta registrada'), `<p role="status">${status}</p><ul class="grid gap-2">${links.join('')}</ul>`)
      }
      if (response.status >= 500) return unknown(response.status)
      const problem: unknown = await response.json().catch(() => null)
      const code = problem && typeof problem === 'object' && 'code' in problem ? problem.code : ''
      error = code === 'stock-backdated-conflict' ? t('This date conflicts with later stock costs. Choose a later date or reconcile inventory history.', 'Esta fecha entra en conflicto con costos posteriores. Elige una fecha posterior o concilia el historial de existencias.')
        : code === 'stock-uncosted' ? t('Record supported acquisition costs for uncosted stock before selling it.', 'Registra costos de adquisición respaldados para las unidades sin costo antes de venderlas.')
          : code === 'sale-insufficient-account-funds' ? t('The selected account cannot cover this cancellation on the selected date without a negative balance. Review the account or date.', 'La cuenta seleccionada no puede cubrir esta cancelación en la fecha indicada sin un saldo negativo. Revisa la cuenta o la fecha.')
            : response.status === 409 ? t('Stock, the listed price or related receipt records changed. Review the current details and your draft.', 'Las existencias, el precio de catálogo o los registros de recibo cambiaron. Revisa los datos actuales y tu borrador.')
              : response.status === 403 ? t('Your access may have changed. Recording this sale or receipt requires current inventory and finance permissions.', 'Tu acceso puede haber cambiado. Registrar esta venta o recibo requiere permisos actuales de inventario y finanzas.')
                : t('Check the sale details and try again. A backdated sale requires a reason.', 'Revisa los datos de la venta e inténtalo de nuevo. Una venta con fecha anterior requiere un motivo.')
      errorStatus = response.status
      if (code === 'sale-insufficient-account-funds' && !correction) errorField = 'accountId'
      else if (code === 'stock-backdated-conflict') errorField = 'effectiveOn'
      else if (response.status === 422) errorField = correction ? 'reason' : 'quantity'
    } catch { return unknown(502) }
  }
  const accounts = async (): Promise<{ list: FinanceList['accounts']; canCreate: boolean }> => {
    if (correction) return { list: [], canCreate: false }
    const list: FinanceList['accounts'] = []
    let canCreate = false
    for (let page = 1; page <= 10000; page++) {
      const result = await read<FinanceList>(`/finance/accounts?page=${page}`)
      if (!result?.canRead) return { list: [], canCreate: false }
      canCreate = result.canCreate
      list.push(...result.accounts.filter(item => !item.archived))
      if (!result.hasNext) break
      if (page === 10000) return { list: [], canCreate: false }
    }
    return { list, canCreate }
  }
  const [stock, catalog, history, methods, financeAccounts] = await Promise.all([
    read<StockView>(`/catalog/${encodeURIComponent(entry)}/stock`), read<WorkspaceCatalogContext>('/catalog/context'), read<SaleHistory>(`/catalog/${encodeURIComponent(entry)}/sales`),
    correction ? Promise.resolve(null) : read<WorkspacePaymentMethodsContext>('/settings/transactions/payment-methods'),
    accounts(),
  ])
  const item = catalog?.entries.find(candidate => candidate.id === entry)
  const original = history?.sales.find(candidate => candidate.id === value('saleId') && !candidate.correctionOf)
  if (!stock?.stock || !item || !history || (correction ? !history.canCorrect || !original : !history.canSell || item.archived)) {
    const draft = fields.map(key => `<dt>${escapeHTML(key)}</dt><dd>${escapeHTML(value(key))}</dd>`).join('')
    return page(t('Sale unavailable', 'Venta no disponible'), `<p role="alert">${t('Required details or permissions are unavailable. Your draft is shown below.', 'Los datos o permisos necesarios no están disponibles. Tu borrador se muestra a continuación.')}</p><dl>${draft}</dl><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button class="${BUTTON_CLASS}" name="action" value="${correction ? 'sale-correction-edit' : 'sale-edit'}">${t('Retry', 'Reintentar')}</button></form>`, 403)
  }
  const current = stock.stock
  const selected = item.prices.find(price => price.id === value('priceId')) ?? item.prices[0]
  if (action === 'sale-start' && selected) {
    form.set('priceId', selected.id)
    form.set('agreedPrice', selected.amount ?? '')
    form.set('currency', selected.currency)
  }
  const methodOptions = (methods?.methods ?? []).filter(item => item.enabled)
  const accountOptions = financeAccounts.list
  const canReceipt = !correction && history.canReceipt === true
  const receiptSelected = value('recordReceipt') === '1' || value('recordReceipt') === 'true'
  const input = (name: string, label: string, type = 'text', extra = '') => `<label class="grid min-w-0 gap-1 font-medium">${escapeHTML(label)}<input class="${FIELD_CLASS}" id="${name}" name="${name}" type="${type}" value="${escapeHTML(value(name))}" ${extra}></label>`
  const options = (name: string, label: string, items: { id: string; name: string }[], required = false) => `<label class="grid min-w-0 gap-1 font-medium">${escapeHTML(label)}<select class="${FIELD_CLASS}" id="${name}" name="${name}"${required ? ' required' : ''}><option value="">${t('Select', 'Seleccionar')}</option>${value(name) && !items.some(item => item.id === value(name)) ? `<option value="${escapeHTML(value(name))}" selected>${t('Unavailable', 'No disponible')}: ${escapeHTML(value(name))}</option>` : ''}${items.map(item => `<option value="${escapeHTML(item.id)}"${item.id === value(name) ? ' selected' : ''}>${escapeHTML(item.name)}</option>`).join('')}</select></label>`
  const currencyDecimals = (currency: string) => catalog?.currencies.find(item => item.code === currency)?.decimals
  const formatAmounts = (amounts: { currency: string; amountMinor: string }[]) => amounts.length ? `<ul class="grid gap-1">${amounts.map(amount => {
    const decimals = currencyDecimals(amount.currency)
    const formatted = decimals === undefined ? null : formatMinor(amount.amountMinor, decimals)
    return `<li>${escapeHTML(formatted ?? `${amount.amountMinor} ${amount.currency} ${t('minor units', 'unidades menores')}`)} ${escapeHTML(amount.currency)}</li>`
  }).join('')}</ul>` : `<p>${t('No FIFO cost available.', 'No hay costo FIFO disponible.')}</p>`
  const edit = (message = '', status = 200, field = '') => {
    const prices = item.prices.map(price => `<option value="${escapeHTML(price.id)}"${price.id === value('priceId') ? ' selected' : ''}>${escapeHTML(`${price.variant} — ${price.amount ?? t('Manual price', 'Precio manual')} ${price.currency}`)}</option>`).join('')
    const saleFields = correction ? hiddenField('saleId', value('saleId')) : `<label class="grid min-w-0 gap-1 font-medium">${t('Catalog price', 'Precio de catálogo')}<select class="${FIELD_CLASS}" name="priceId" required>${prices}</select></label>${input('quantity', t('Whole units', 'Unidades enteras'), 'number', 'required min="1" step="1"')}${input('agreedPrice', t('Agreed unit price', 'Precio unitario acordado'), 'text', 'required inputmode="decimal"')}<p>${t('Only owners and admins can change a fixed price, and a reason is required.', 'Solo los propietarios y administradores pueden cambiar un precio fijo y deben indicar un motivo.')}</p>`
    const receiptFields = !correction && canReceipt ? `<fieldset class="grid gap-3"><legend class="font-semibold">${t('Payment', 'Pago')}</legend><label class="flex min-h-11 items-center gap-2"><input type="checkbox" name="recordReceipt" value="1"${receiptSelected ? ' checked' : ''} /> ${t('Record immediate receipt', 'Registrar recibo inmediato')}</label><p>${t('Leave unchecked to record an unpaid sale. No receipt is created for an unpaid sale.', 'Déjalo desmarcado para registrar una venta sin cobro. No se crea ningún recibo para una venta sin cobro.')}</p>${accountOptions.length ? options('accountId', t('Receipt account', 'Cuenta de recibo'), accountOptions.map(account => ({ id: account.id, name: `${account.name} (${account.currency})` }))) : `<p>${t('No active accounts are available.', 'No hay cuentas activas disponibles.')}${financeAccounts.canCreate ? ` <a class="text-primary underline underline-offset-4" href="/workspaces/${encodeURIComponent(rawWorkspaceId)}/finance/accounts/new" target="_blank" rel="noopener">${t('Create a receipt account', 'Crear cuenta de recibo')}</a>. ${t('Opens in a new tab. Return and refresh the options to keep your draft.', 'Se abre en una pestaña nueva. Vuelve y actualiza las opciones para conservar el borrador.')}` : ` ${t('Ask someone with permission to create one, then refresh the options.', 'Pide a una persona con permiso que cree una y actualiza las opciones.')}`}</p>`}${methodOptions.length ? options('paymentMethod', t('Payment method', 'Método de pago'), methodOptions.map(method => ({ id: method.id, name: method.name }))) : `<p>${t('No enabled payment methods are available.', 'No hay métodos de pago habilitados disponibles.')}</p>`}${input('supportReference', t('Support reference (optional)', 'Referencia de respaldo (opcional)'), 'text', 'maxlength="1000"')}</fieldset>` : ''
    const unavailableReceipt = !correction && !canReceipt ? `<p role="status">${t('Immediate receipt is unavailable for your permissions or workspace setup. You can still record an unpaid sale.', 'El recibo inmediato no está disponible por tus permisos o la configuración del espacio. Aún puedes registrar una venta sin cobro.')}</p>` : ''
    return page(correction ? t('Cancel sale', 'Cancelar venta') : t('Record sale', 'Registrar venta'), `${message ? `<div class="rounded-md border border-destructive bg-destructive/10 px-4 py-3" role="alert" tabindex="-1" autofocus><p>${escapeHTML(message)}</p>${field ? `<p><a class="text-primary underline underline-offset-4" href="#${escapeHTML(field)}">${t('Go to field', 'Ir al campo')}</a></p>` : ''}</div>` : ''}<p>${t('Current quantity', 'Cantidad actual')}: ${current.quantity} ${escapeHTML(current.unit)}</p>${correction && original ? `<p>${t('Original sale', 'Venta original')}: ${original.quantity} ${escapeHTML(current.unit)} — ${escapeHTML(original.effectiveOn)}</p>` : `<p>${t('The listed price is a starting value. Enter the agreed price. Unpaid sales do not create a receipt.', 'El precio de catálogo es un valor inicial. Introduce el precio acordado. Las ventas sin cobro no crean recibo.')}</p>`}${unavailableReceipt}<form class="grid gap-4" method="post" action="${escapeHTML(formPage)}">${common}${saleFields}${input('effectiveOn', t('Effective date', 'Fecha efectiva'), 'date', 'required')}${input('reason', correction ? t('Reason', 'Motivo') : t('Reason for a backdated sale or fixed-price override', 'Motivo de venta con fecha anterior o cambio de precio fijo'), 'text', correction ? 'required maxlength="1000"' : 'maxlength="1000"')}${receiptFields}<button class="${BUTTON_CLASS}" name="action" value="${correction ? 'sale-correction-review' : 'sale-review'}">${t('Review', 'Revisar')}</button></form>`, status)
  }
  if (action !== 'sale-review' && action !== 'sale-correction-review') return edit(error, errorStatus, errorField)
  const quantity = correction ? original?.quantity : Number(value('quantity'))
  const price = item.prices.find(candidate => candidate.id === value('priceId'))
  if (quantity === undefined || !Number.isSafeInteger(quantity) || quantity < 1 || (!correction && quantity > current.quantity)) return edit(t('Enter a quantity available in stock.', 'Introduce una cantidad disponible en existencias.'), 422, 'quantity')
  const effectiveOn = value('effectiveOn')
  if (!validDate(effectiveOn) || (correction && !value('reason').trim())) return edit(t('Enter a valid effective date and required reason.', 'Introduce una fecha efectiva válida y el motivo requerido.'), 422, !validDate(effectiveOn) ? 'effectiveOn' : 'reason')
  if (correction && original && effectiveOn < original.effectiveOn) return edit(t('The correction date cannot precede the original sale date.', 'La fecha de corrección no puede preceder la fecha de la venta original.'), 422, 'effectiveOn')
  if (!correction && (!price || !/^\d+(?:\.\d+)?$/.test(value('agreedPrice').trim()))) return edit(t('Select a price and enter a nonnegative agreed price.', 'Selecciona un precio e introduce un precio acordado no negativo.'), 422, 'agreedPrice')
  if (!correction && price?.mode === 'fixed' && price.amount && /^\d+(?:\.\d+)?$/.test(price.amount)) {
    const canonicalAmount = (amount: string) => amount.replace(/^0+(?=\d)/, '').replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '')
    if (canonicalAmount(value('agreedPrice').trim()) !== canonicalAmount(price.amount)) {
      if (!history.canCorrect) return edit(t('Only owners and admins can change a fixed price. Use the listed price or ask an owner or admin.', 'Solo los propietarios y administradores pueden cambiar un precio fijo. Usa el precio de catálogo o consulta a un propietario o administrador.'), 403, 'agreedPrice')
      if (!value('reason').trim()) return edit(t('Enter a reason for changing the fixed price.', 'Introduce un motivo para cambiar el precio fijo.'), 422, 'reason')
    }
  }
  if (price) {
    form.set('currency', price.currency)
    form.set('expectedPriceRevision', String(price.revision))
  }
  form.set('expectedRevision', String(current.revision))
  let resultingStock = correction ? current.quantity + quantity : current.quantity - quantity
  let saleValueMinor = ''
  let costAmounts: { currency: string; currencyDecimals?: number; amountMinor: string }[] = []
  let marginMinor: string | null = null
  if (!correction && price) {
    const decimals = currencyDecimals(price.currency)
    const unitMinor = decimals === undefined ? null : integerMinor(value('agreedPrice'), decimals)
    if (unitMinor === null) return edit(t('Enter a valid agreed price using the selected currency precision.', 'Introduce un precio acordado válido con la precisión de la moneda seleccionada.'), 422, 'agreedPrice')
    const total = unitMinor * BigInt(quantity)
    const wantsReceipt = receiptSelected && total > 0n
    if (receiptSelected && total > 0n) {
      const account = accountOptions.find(item => item.id === value('accountId'))
      if (!account || account.currency !== price.currency) return edit(t('Select an active receipt account in the sale currency, or leave the receipt unchecked for an unpaid sale.', 'Selecciona una cuenta de recibo activa en la moneda de la venta, o desmarca el recibo para una venta sin cobro.'), 422, 'accountId')
      if (!methodOptions.some(item => item.id === value('paymentMethod'))) return edit(t('Select an enabled payment method for the immediate receipt.', 'Selecciona un método de pago habilitado para el recibo inmediato.'), 422, 'paymentMethod')
    }
    try {
      const response = await fetchAuthed(context, { path: `${api}/catalog/${encodeURIComponent(entry)}/sales/preview`, method: 'POST', csrf: value('csrf'), body: JSON.stringify({ priceId: price.id, quantity, agreedPrice: value('agreedPrice'), currency: price.currency, effectiveOn, reason: value('reason'), expectedRevision: current.revision, expectedPriceRevision: price.revision, recordReceipt: wantsReceipt, accountId: wantsReceipt ? value('accountId') : '', paymentMethod: wantsReceipt ? value('paymentMethod') : '', supportReference: value('supportReference') }) })
      if (!response.ok) {
        const problem: unknown = await response.json().catch(() => null)
        const code = problem && typeof problem === 'object' && 'code' in problem ? problem.code : ''
        const message = code === 'stock-backdated-conflict' ? t('This date conflicts with later stock costs. Choose a later date or reconcile inventory history.', 'Esta fecha entra en conflicto con costos posteriores. Elige una fecha posterior o concilia el historial de existencias.')
          : code === 'stock-uncosted' ? t('Record supported acquisition costs for uncosted stock before selling it.', 'Registra costos de adquisición respaldados para las unidades sin costo antes de venderlas.')
            : response.status === 409 ? t('Stock, the listed price or related records changed. Review the current details and your draft.', 'Las existencias, el precio de catálogo o los registros relacionados cambiaron. Revisa los datos actuales y tu borrador.')
              : response.status === 403 ? t('Your access may have changed. Reviewing this sale requires current inventory and finance permissions.', 'Tu acceso puede haber cambiado. Revisar esta venta requiere permisos actuales de inventario y finanzas.')
                : t('Check the sale details and try again. A backdated sale requires a reason.', 'Revisa los datos de la venta e inténtalo de nuevo. Una venta con fecha anterior requiere un motivo.')
        return edit(message, response.status, response.status === 409 ? 'quantity' : 'agreedPrice')
      }
      const result: { sale?: SaleRow; stock?: { quantity: number } } = await response.json()
      if (!result.sale || !result.stock) return edit(t('Could not load authorized cost and margin. Review the current details and try again.', 'No se pudieron cargar el costo y el margen autorizados. Revisa los datos actuales e inténtalo de nuevo.'), 503)
      resultingStock = result.stock.quantity
      saleValueMinor = result.sale.totalMinor ?? result.sale.saleValueMinor ?? ''
      costAmounts = result.sale.costAmounts ?? []
      marginMinor = result.sale.marginMinor ?? null
    } catch { return edit(t('Could not load authorized cost and margin. Review the current details and try again.', 'No se pudieron cargar el costo y el margen autorizados. Revisa los datos actuales e inténtalo de nuevo.'), 503) }
  } else if (original) {
    const total = original.totalMinor ?? original.saleValueMinor ?? (BigInt(original.agreedPriceMinor) * BigInt(quantity)).toString()
    saleValueMinor = total
    costAmounts = original.costAmounts ?? []
    marginMinor = original.marginMinor ?? null
  }
  const details: [string, string][] = []
  details.push([t('Item', 'Elemento'), item.name], [t('Quantity', 'Cantidad'), `${quantity} ${current.unit}`])
  if (correction && original) {
    const originalPrice = formatMinor(original.agreedPriceMinor, original.currencyDecimals) ?? original.agreedPriceMinor
    details.push([t('Original unit price', 'Precio unitario original'), `${originalPrice} ${original.currency}`], [t('Original date', 'Fecha original'), original.effectiveOn])
  } else if (price) {
    details.push([t('Listed unit price', 'Precio unitario de catálogo'), `${price.amount ?? t('Manual', 'Manual')} ${price.currency}`], [t('Agreed unit price', 'Precio unitario acordado'), `${value('agreedPrice')} ${price.currency}`])
  }
  const valueDecimals = price ? currencyDecimals(price.currency) : original ? original.currencyDecimals : undefined
  const currency = price?.currency ?? original?.currency ?? ''
  const formattedValue = valueDecimals === undefined ? saleValueMinor : formatMinor(saleValueMinor, valueDecimals) ?? saleValueMinor
  const formattedMargin = marginMinor === null ? t('Unavailable across currencies', 'No disponible entre monedas') : valueDecimals === undefined ? marginMinor : formatMinor(marginMinor, valueDecimals) ?? marginMinor
  details.push([t('Sale value', 'Valor de la venta'), `${formattedValue || '—'} ${currency}`], [t('Date', 'Fecha'), effectiveOn], [t('Reason', 'Motivo'), value('reason') || '—'], [t('Support reference', 'Referencia de respaldo'), value('supportReference') || '—'])
  if (!correction) {
    const immediate = receiptSelected && saleValueMinor !== '' && !/^0+$/.test(saleValueMinor)
    const account = accountOptions.find(item => item.id === value('accountId'))
    details.push([t('Payment', 'Pago'), immediate ? t('Record immediate receipt', 'Registrar recibo inmediato') : t('Unpaid sale (no receipt)', 'Venta sin cobro (sin recibo)')])
    if (immediate) {
      details.push([t('Receipt account', 'Cuenta de recibo'), account ? `${account.name} (${account.currency})` : '—'], [t('Payment method', 'Método de pago'), methodOptions.find(item => item.id === value('paymentMethod'))?.name ?? '—'])
    }
  } else if (original) {
    details.push([t('Receipt reversal', 'Reversión de recibo'), original.hasReceipt ? (original.receipt ? t('Compensating reversal recorded', 'Reversión compensatoria registrada') : t('Receipt details restricted by permissions', 'Detalles del recibo restringidos por permisos')) : t('No receipt to reverse', 'No hay recibo que revertir')])
  }
  details.push([t('Resulting stock', 'Existencias resultantes'), `${resultingStock} ${current.unit}`], [t('FIFO inventory cost', 'Costo FIFO de existencias'), costAmounts.length ? costAmounts.map(cost => { const decimals = cost.currencyDecimals ?? currencyDecimals(cost.currency); const formatted = decimals === undefined ? null : formatMinor(cost.amountMinor, decimals); return `${formatted ?? cost.amountMinor} ${cost.currency}` }).join(', ') : t('Unavailable', 'No disponible')], [t('Gross margin', 'Margen bruto'), marginMinor === null ? formattedMargin : `${formattedMargin} ${currency}`])
  const detailHTML = `<dl class="grid gap-3 break-words">${details.map(([label, text]) => `<dt class="font-medium">${escapeHTML(label)}</dt><dd>${escapeHTML(text)}</dd>`).join('')}</dl>`
  const note = correction
    ? original?.hasReceipt ? t('This adds a compensating stock and cost movement and reverses the original receipt in the same account. Original sale and receipt history is preserved.', 'Esto añade un movimiento compensatorio de existencias y costo y revierte el recibo original en la misma cuenta. Se conserva el historial original de venta y recibo.') : t('This adds a compensating stock and cost movement and restores FIFO cost. No receipt is reversed.', 'Esto añade un movimiento compensatorio de existencias y costo y restaura el costo FIFO. No se revierte ningún recibo.')
    : receiptSelected && saleValueMinor !== '' && !/^0+$/.test(saleValueMinor)
      ? t('This records one sale, one receipt to the selected account, reduced stock and FIFO cost. The account receipt records movement only; it is not proof of bank settlement.', 'Esto registra una venta, un recibo en la cuenta seleccionada, menos existencias y el costo FIFO. El recibo en la cuenta solo registra el movimiento; no es prueba de liquidación bancaria.')
      : t('This records the sale and reduced stock with FIFO cost. No receipt is recorded.', 'Esto registra la venta y menos existencias con costo FIFO. No se registra ningún recibo.')
  return page(correction ? t('Review cancellation', 'Revisar cancelación') : t('Review sale', 'Revisar venta'), `${detailHTML}<p>${note}</p><form class="grid gap-4" method="post" action="${escapeHTML(formPage)}">${hidden()}<button class="${BUTTON_CLASS}" name="action" value="${correction ? 'sale-correction-confirm' : 'sale-confirm'}">${t('Confirm', 'Confirmar')}</button><button class="${BUTTON_CLASS}" name="action" value="${correction ? 'sale-correction-edit' : 'sale-edit'}">${t('Edit draft', 'Editar borrador')}</button></form>`)
}

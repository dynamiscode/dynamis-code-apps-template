import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, localeFromForm, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { StockView } from './stock'
import type { CurrencySettingsContext, ExpenseCategoriesContext, WorkspacePaymentMethodsContext } from './private-ui-types'
import type { FinanceList } from './finance-accounts'
import type { SupplierList } from './finance-suppliers'

export async function handlePurchaseMutation(request: Request, rawWorkspaceId: string, form: FormData): Promise<Response> {
  const headers = { ...SECURITY_HEADERS, 'Content-Security-Policy': `${SECURITY_HEADERS['Content-Security-Policy']}; style-src 'unsafe-inline'` }
  const workspaceId = parseWorkspaceParam(rawWorkspaceId, { safe: true })
  if (workspaceId === null) return new Response('Invalid workspace', { status: 400, headers })
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const entry = value('entry')
  const filters = new URLSearchParams()
  const incoming = new URL(request.url).searchParams
  for (const key of ['includeArchived', 'sort', 'direction']) {
    const item = incoming.get(key)
    if (item) filters.set(key, item)
  }
  const basePage = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/catalog`
  const formPage = filters.size ? `${basePage}?${filters}` : basePage
  filters.set('entry', entry)
  const itemPage = `${basePage}?${filters}`
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: itemPage, headers })
  if (signedOut) return signedOut
  if (!checkOrigin(request) || !value('csrf') || value('csrf') !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  if (!entry || !['purchase-start', 'purchase-edit', 'purchase-review', 'purchase-confirm'].includes(value('action'))) return new Response('Invalid form', { status: 400, headers })
  const es = localeFromForm(form) === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const action = value('action')
  let error = ''
  let errorStatus = 200
  let errorField = ''
  const context = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const api = `/_internal/ui/v1/workspaces/${workspaceId}`
  const fields = ['supplierId', 'quantity', 'unitCost', 'currency', 'effectiveOn', 'reference', 'dueOn', 'accountId', 'categoryId', 'paymentMethod', 'reason']
  const operationKey = value('operationKey') || crypto.randomUUID()
  const common = hiddenField('csrf', value('csrf')) + hiddenField('locale', es ? 'es' : 'en') + hiddenField('entry', entry) + hiddenField('operationKey', operationKey)
  const hidden = () => common + fields.map(key => hiddenField(key, value(key))).join('') + hiddenField('expectedRevision', value('expectedRevision'))
  const page = (title: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title, content: `<style>*,*::before,*::after{box-sizing:border-box}input,select,textarea,button{max-width:100%}main{overflow-wrap:anywhere}</style>${content}`, status, headers, viewport: 'width=device-width,initial-scale=1', backLink: { href: escapeHTML(itemPage), label: t('Back to item', 'Volver al elemento') } })
  const unknown = (status: number) => page(t('Purchase result unknown', 'Resultado de la compra desconocido'), `<p role="alert" tabindex="-1" autofocus>${t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.')}</p><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button name="action" value="purchase-confirm">${t('Retry same request', 'Reintentar la misma solicitud')}</button></form>`, status)
  if (action === 'purchase-confirm') {
    const body = { supplierId: value('supplierId'), quantity: Number(value('quantity')), unitCost: value('unitCost'), currency: value('currency'), effectiveOn: value('effectiveOn'), reference: value('reference'), dueOn: value('dueOn'), accountId: value('accountId'), categoryId: value('categoryId'), paymentMethod: value('paymentMethod'), reason: value('reason'), expectedRevision: Number(value('expectedRevision')), operationKey }
    try {
      const response = await fetchAuthed(context, { path: `${api}/catalog/${encodeURIComponent(entry)}/purchases`, method: 'POST', csrf: value('csrf'), body: JSON.stringify(body) })
      if (response.ok) {
        const result: { purchaseId: string; payableId: string; accountMovementId: string } = await response.json()
        if (!result.purchaseId) return unknown(502)
        const finance = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/finance`
        const links = `${result.payableId ? `<li><a href="${finance}/payables/${encodeURIComponent(result.payableId)}">${t('View supplier bill', 'Ver factura del proveedor')}</a></li>` : ''}${result.accountMovementId && value('accountId') ? `<li><a href="${finance}/accounts/${encodeURIComponent(value('accountId'))}#movement-${encodeURIComponent(result.accountMovementId)}">${t('View account movement', 'Ver movimiento de cuenta')}</a></li>` : ''}`
        return page(t('Purchase recorded', 'Compra registrada'), `<p role="status">${t('The purchase and stock lot were recorded.', 'Se registraron la compra y el lote de existencias.')}</p><dl><dt>${t('Quantity', 'Cantidad')}</dt><dd>${escapeHTML(value('quantity'))}</dd><dt>${t('Unit cost', 'Costo unitario')}</dt><dd>${escapeHTML(value('unitCost'))} ${escapeHTML(value('currency'))}</dd></dl><ul>${links}<li><a href="${escapeHTML(itemPage)}">${t('View item and stock', 'Ver elemento y existencias')}</a></li></ul>`)
      }
      if (response.status >= 500) return unknown(response.status)
      const problem: unknown = await response.json().catch(() => null)
      const insufficientFunds = typeof problem === 'object' && problem !== null && 'code' in problem && problem.code === 'purchase-insufficient-funds'
      error = insufficientFunds
        ? t('The selected account has insufficient funds on the purchase date or a later date. Choose another account or adjust the purchase.', 'La cuenta seleccionada no tiene fondos suficientes en la fecha de compra o en una fecha posterior. Elige otra cuenta o ajusta la compra.')
        : response.status === 409 ? t('Stock changed or the operation conflicts. Review the current stock and your draft.', 'Las existencias cambiaron o la operación está en conflicto. Revisa las existencias actuales y el borrador.')
          : response.status === 403 ? t('You do not have permission for this purchase.', 'No tienes permiso para esta compra.')
            : t('The purchase could not be recorded. Review your details and try again. A backdated purchase requires a reason.', 'No se pudo registrar la compra. Revisa los datos e inténtalo de nuevo. Una compra con fecha anterior requiere un motivo.')
      errorStatus = response.status
      if (insufficientFunds) errorField = 'accountId'
    } catch { return unknown(502) }
  }
  const read = async <T,>(path: string): Promise<T | null> => {
    try { const response = await fetchAuthed(context, { path: `${api}${path}`, method: 'GET' }); return response.ok ? await response.json() as T : null } catch { return null }
  }
  const [stock, suppliers, currencies, categories, methods] = await Promise.all([
    read<StockView>(`/catalog/${encodeURIComponent(entry)}/stock`), read<SupplierList>('/finance/suppliers'),
    read<CurrencySettingsContext>('/settings/currencies'), read<ExpenseCategoriesContext>('/settings/transactions/categories'),
    read<WorkspacePaymentMethodsContext>('/settings/transactions/payment-methods'),
  ])
  let accounts: FinanceList['accounts'] = []
  for (let n = 1; n <= 10000; n++) {
    const result = await read<FinanceList>(`/finance/accounts?page=${n}`)
    if (!result?.canRead) { accounts = []; break }
    accounts.push(...result.accounts.filter(item => !item.archived))
    if (!result.hasNext) break
    if (n === 10000) accounts = []
  }
  if (!stock?.stock || !stock.canPurchase || !suppliers?.canRead || !currencies?.canRead || !categories?.canRead) {
    const draft = fields.map(key => `<dt>${escapeHTML(key)}</dt><dd>${escapeHTML(value(key))}</dd>`).join('')
    return page(t('Purchase unavailable', 'Compra no disponible'), `<p role="alert" tabindex="-1" autofocus>${t('Purchase details or required permissions are unavailable. Your draft is shown below.', 'Los datos o permisos necesarios no están disponibles. Tu borrador se muestra a continuación.')}</p><dl>${draft}</dl><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button name="action" value="purchase-edit">${t('Retry', 'Reintentar')}</button></form>`, 403)
  }
  const supplierOptions = suppliers.suppliers.filter(item => !item.archived)
  const currencyOptions = currencies.currencies.filter(item => !item.legacy)
  const categoryOptions = categories.categories.filter(item => !item.archived)
  const methodOptions = (methods?.methods ?? []).filter(item => item.enabled)
  const options = (name: string, label: string, items: { id: string; name: string }[], required = false) => `<p><label>${escapeHTML(label)} <select id="${name}" name="${name}"${required ? ' required' : ''}><option value="">${t('Select', 'Seleccionar')}</option>${value(name) && !items.some(item => item.id === value(name)) ? `<option value="${escapeHTML(value(name))}" selected>${t('Unavailable', 'No disponible')}: ${escapeHTML(value(name))}</option>` : ''}${items.map(item => `<option value="${escapeHTML(item.id)}"${item.id === value(name) ? ' selected' : ''}>${escapeHTML(item.name)}</option>`).join('')}</select></label></p>`
  const input = (name: string, label: string, type = 'text', required = false, extra = '') => `<p><label>${escapeHTML(label)} <input id="${name}" name="${name}" type="${type}" value="${escapeHTML(value(name))}"${required ? ' required' : ''}${extra}></label></p>`
  const workspace = `/workspaces/${encodeURIComponent(rawWorkspaceId)}`
  const prerequisite = (kind: 'supplier' | 'category', canCreate: boolean) => {
    const supplier = kind === 'supplier'
    const message = supplier
      ? t('No active suppliers are available.', 'No hay proveedores activos disponibles.')
      : t('No active expense categories are available.', 'No hay categorías de gasto activas disponibles.')
    const guidance = canCreate
      ? `<a href="${workspace}${supplier ? '/finance/suppliers/new' : '/settings/transactions/categories'}" target="_blank" rel="noopener">${supplier ? t('Create a supplier', 'Crear proveedor') : t('Create an expense category', 'Crear categoría de gasto')}</a>. ${t('Opens in a new tab. Return here and refresh the options to keep your draft.', 'Se abre en una pestaña nueva. Vuelve aquí y actualiza las opciones para conservar el borrador.')}`
      : t('Ask someone with permission to create one, then refresh the options.', 'Pide a una persona con permiso que cree uno y después actualiza las opciones.')
    return `<p>${message} ${guidance}</p>`
  }
  const edit = (message = '', status = 200, field = '') => page(t('Record purchase', 'Registrar compra'), `${message ? `<div role="alert" tabindex="-1" autofocus><p>${escapeHTML(message)}</p>${field ? `<p><a href="#${field}">${t('Go to field', 'Ir al campo')}</a></p>` : ''}</div>` : ''}<p>${t('Enter a due date for credit, or select an account and payment method for immediate payment.', 'Introduce un vencimiento para crédito, o selecciona una cuenta y un método de pago inmediato.')}</p><form method="post" action="${escapeHTML(formPage)}">${common}${!supplierOptions.length ? prerequisite('supplier', suppliers.canCreate) : ''}${options('supplierId', t('Supplier', 'Proveedor'), supplierOptions, true)}${input('quantity', t('Whole units', 'Unidades enteras'), 'number', true, ' min="1" step="1"')}${input('unitCost', t('Unit cost', 'Costo unitario'), 'text', true, ' inputmode="decimal"')}${options('currency', t('Currency', 'Moneda'), currencyOptions.map(item => ({ id: item.code, name: `${item.code} (${item.decimals})` })), true)}${input('effectiveOn', t('Purchase date', 'Fecha de compra'), 'date', true)}${input('reference', t('External support reference (optional)', 'Referencia externa de respaldo (opcional)'))}${!categoryOptions.length ? prerequisite('category', categories.canCreate) : ''}${options('categoryId', t('Expense category', 'Categoría de gasto'), categoryOptions, true)}${input('dueOn', t('Credit due date', 'Vencimiento del crédito'), 'date')}${options('accountId', t('Immediate payment account', 'Cuenta para pago inmediato'), accounts.map(item => ({ id: item.id, name: `${item.name} (${item.currency})` })))}${options('paymentMethod', t('Immediate payment method', 'Método de pago inmediato'), methodOptions)}${input('reason', t('Reason (required for a backdated purchase)', 'Motivo (obligatorio para una compra con fecha anterior)'))}${!supplierOptions.length || !categoryOptions.length ? `<button name="action" value="purchase-edit" formnovalidate>${t('Refresh options', 'Actualizar opciones')}</button> ` : ''}<button name="action" value="purchase-review">${t('Review purchase', 'Revisar compra')}</button></form>`, status)
  if (action !== 'purchase-review') return edit(error, errorStatus, errorField)
  const quantity = Number(value('quantity'))
  const currency = currencyOptions.find(item => item.code === value('currency'))
  const cost = value('unitCost').trim()
  const match = /^(\d+)(?:\.(\d+))?$/.exec(cost)
  const credit = !!value('dueOn') && !value('accountId') && !value('paymentMethod')
  const account = accounts.find(item => item.id === value('accountId'))
  const immediate = !value('dueOn') && !!account && account.currency === value('currency') && methodOptions.some(item => item.id === value('paymentMethod'))
  if (!supplierOptions.some(item => item.id === value('supplierId'))) return edit(t('Select an active supplier.', 'Selecciona un proveedor activo.'), 422, 'supplierId')
  if (!categoryOptions.some(item => item.id === value('categoryId'))) return edit(t('Select an active expense category.', 'Selecciona una categoría de gasto activa.'), 422, 'categoryId')
  if (!Number.isSafeInteger(quantity) || quantity < 1) return edit(t('Enter a positive whole number of units.', 'Introduce una cantidad positiva de unidades enteras.'), 422, 'quantity')
  if (!currency) return edit(t('Select an available currency.', 'Selecciona una moneda disponible.'), 422, 'currency')
  if (!match || (match[2]?.length ?? 0) > currency.decimals) return edit(t('Enter a valid unit cost using the selected currency precision.', 'Introduce un costo unitario válido con la precisión de la moneda seleccionada.'), 422, 'unitCost')
  const validDate = (date: string) => /^\d{4}-\d{2}-\d{2}$/.test(date) && !Number.isNaN(Date.parse(`${date}T00:00:00Z`)) && new Date(`${date}T00:00:00Z`).toISOString().slice(0, 10) === date
  if (!validDate(value('effectiveOn'))) return edit(t('Enter a valid purchase date.', 'Introduce una fecha de compra válida.'), 422, 'effectiveOn')
  if (value('dueOn') && !validDate(value('dueOn'))) return edit(t('Enter a valid credit due date.', 'Introduce un vencimiento de crédito válido.'), 422, 'dueOn')
  if (credit && value('dueOn') < value('effectiveOn')) return edit(t('Credit due date must be on or after the purchase date.', 'El vencimiento del crédito debe ser igual o posterior a la fecha de compra.'), 422, 'dueOn')
  if (!credit && !immediate) return edit(t('Enter a credit due date only, or select an account in the purchase currency and a payment method for immediate payment.', 'Introduce solo un vencimiento de crédito, o selecciona una cuenta en la moneda de compra y un método de pago inmediato.'), 422, 'dueOn')
  const minor = BigInt(match[1]) * 10n ** BigInt(currency.decimals) + BigInt((match[2] ?? '').padEnd(currency.decimals, '0') || '0')
  if (minor <= 0n) return edit(t('Enter a positive unit cost.', 'Introduce un costo unitario positivo.'), 422, 'unitCost')
  if (!Number.isSafeInteger(stock.stock.quantity + quantity)) return edit(t('Enter a quantity that does not exceed the stock limit.', 'Introduce una cantidad que no supere el límite de existencias.'), 422, 'quantity')
  const total = minor * BigInt(quantity)
  const scale = 10n ** BigInt(currency.decimals)
  const totalText = currency.decimals ? `${total / scale}.${String(total % scale).padStart(currency.decimals, '0')}` : String(total)
  form.set('expectedRevision', String(stock.stock.revision))
  const details = [
    [t('Supplier', 'Proveedor'), supplierOptions.find(item => item.id === value('supplierId'))?.name ?? ''],
    [t('Quantity', 'Cantidad'), `${quantity} ${stock.stock.unit}`], [t('Unit cost', 'Costo unitario'), `${cost} ${currency.code}`],
    [t('Total', 'Total'), `${totalText} ${currency.code}`], [t('Purchase date', 'Fecha de compra'), value('effectiveOn')],
    [t('External support reference', 'Referencia externa de respaldo'), value('reference')], [t('Expense category', 'Categoría de gasto'), categoryOptions.find(item => item.id === value('categoryId'))?.name ?? ''],
    [t('Due date', 'Vencimiento'), value('dueOn')], [t('Account', 'Cuenta'), account?.name ?? ''],
    [t('Payment method', 'Método de pago'), methodOptions.find(item => item.id === value('paymentMethod'))?.name ?? ''], [t('Reason', 'Motivo'), value('reason')],
    [t('Current stock', 'Existencias actuales'), `${stock.stock.quantity} ${stock.stock.unit}`],
    [t('Stock after purchase', 'Existencias después de la compra'), `${stock.stock.quantity + quantity} ${stock.stock.unit}`],
    [t('Current account balance', 'Saldo actual de la cuenta'), account?.balance ?? ''],
  ].map(([label, text]) => `<dt>${escapeHTML(label)}</dt><dd>${escapeHTML(text || '—')}</dd>`).join('')
  return page(t('Review purchase', 'Revisar compra'), `<dl>${details}</dl><p>${credit ? t('This creates a supplier bill and adds a FIFO stock lot.', 'Esto crea una factura del proveedor y añade un lote FIFO.') : t('This debits the selected account and adds a FIFO stock lot.', 'Esto debita la cuenta seleccionada y añade un lote FIFO.')}</p><form method="post" action="${escapeHTML(formPage)}">${hidden()}<button name="action" value="purchase-confirm">${t('Confirm purchase', 'Confirmar compra')}</button><button name="action" value="purchase-edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
}

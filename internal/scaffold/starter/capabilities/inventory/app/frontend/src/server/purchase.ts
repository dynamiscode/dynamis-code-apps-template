import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { responseProblem, text, validDate, type FlowLocale } from './stock-shared'
import type { StockView } from './stock'
import type { CurrencySettingsContext, ExpenseCategoriesContext, WorkspacePaymentMethodsContext } from './private-ui-types'
import type { FinanceList } from './finance-accounts'
import type { SupplierList } from './finance-suppliers'

export type PurchaseDraft = {
  supplierId: string
  quantity: string
  unitCost: string
  currency: string
  effectiveOn: string
  reference: string
  dueOn?: string
  accountId?: string
  categoryId: string
  paymentMethod?: string
  reason: string
}

export type PurchaseContext = {
  stock: { quantity: number; unit: string; revision: number }
  suppliers: { canRead: boolean; canCreate: boolean; active: { id: string; name: string }[] }
  categories: { canRead: boolean; canCreate: boolean; active: { id: string; name: string }[] }
  currencies: { code: string; decimals: number }[]
  methods: { id: string; name: string }[]
  accounts: { id: string; name: string; currency: string; balance: string }[]
}

export type PurchaseLoadResult = { status: 200; context: PurchaseContext } | { status: number; message: string }

export type PurchaseReview = {
  details: [string, string][]
  note: string
  expectedRevision: number
}

export type PurchaseReviewResult =
  | { status: 200; review: PurchaseReview }
  | { status: number; message: string; field?: string }

export type PurchaseConfirmResult = {
  status: number
  ok: boolean
  unknown: boolean
  message?: string
  field?: string
  purchaseId?: string
  payableId?: string
  accountMovementId?: string
}

const apiBase = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}`

async function readPurchaseContext(context: Parameters<typeof fetchAuthed>[0], workspaceId: number, entryId: string, locale: FlowLocale): Promise<{ ok: true; data: PurchaseContext } | { ok: false; status: number; message: string }> {
  const api = apiBase(workspaceId)
  const read = async <T,>(path: string): Promise<T | null> => {
    try {
      const response = await fetchAuthed(context, { path: `${api}${path}`, method: 'GET' })
      if (response.status === 401) clearSessionCookies()
      return response.ok ? await response.json() as T : null
    } catch {
      return null
    }
  }
  const [stock, suppliers, currencies, categories, methods] = await Promise.all([
    read<StockView>(`/catalog/${encodeURIComponent(entryId)}/stock`),
    read<SupplierList>('/finance/suppliers'),
    read<CurrencySettingsContext>('/settings/currencies'),
    read<ExpenseCategoriesContext>('/settings/transactions/categories'),
    read<WorkspacePaymentMethodsContext>('/settings/transactions/payment-methods'),
  ])
  let accounts: FinanceList['accounts'] = []
  for (let page = 1; page <= 10000; page++) {
    const result = await read<FinanceList>(`/finance/accounts?page=${page}`)
    if (!result?.canRead) { accounts = []; break }
    accounts.push(...result.accounts.filter(item => !item.archived))
    if (!result.hasNext) break
    if (page === 10000) accounts = []
  }
  if (!stock?.stock || !stock.canPurchase || !suppliers?.canRead || !currencies?.canRead || !categories?.canRead) {
    return { ok: false, status: 403, message: text(locale, 'Purchase details or required permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.') }
  }
  return {
    ok: true,
    data: {
      stock: stock.stock,
      suppliers: { canRead: suppliers.canRead, canCreate: suppliers.canCreate, active: suppliers.suppliers.filter(item => !item.archived).map(item => ({ id: item.id, name: item.name })) },
      categories: { canRead: categories.canRead, canCreate: categories.canCreate, active: categories.categories.filter(item => !item.archived).map(item => ({ id: item.id, name: item.name })) },
      currencies: currencies.currencies.filter(item => !item.legacy).map(item => ({ code: item.code, decimals: item.decimals })),
      methods: (methods?.methods ?? []).filter(item => item.enabled).map(item => ({ id: item.id, name: item.name })),
      accounts: accounts.map(item => ({ id: item.id, name: item.name, currency: item.currency, balance: item.balance })),
    },
  }
}

export const loadPurchaseContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<PurchaseLoadResult> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId) {
      return { status: 400, message: text(data.locale, 'Invalid request.', 'Solicitud no válida.') }
    }
    const loaded = await readPurchaseContext(context, data.workspaceId, data.entryId, data.locale)
    return loaded.ok ? { status: 200, context: loaded.data } : { status: loaded.status, message: loaded.message }
  })

export const reviewPurchase = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; draft: PurchaseDraft; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<PurchaseReviewResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    const loaded = await readPurchaseContext(context, data.workspaceId, data.entryId, locale)
    if (!loaded.ok) return { status: loaded.status, message: loaded.message }
    const { stock, suppliers, categories, currencies, methods, accounts } = loaded.data
    const quantity = Number(draft.quantity)
    const currency = currencies.find(item => item.code === draft.currency)
    const cost = draft.unitCost.trim()
    const match = /^(\d+)(?:\.(\d+))?$/.exec(cost)
    const { dueOn } = draft
    const credit = !!dueOn && !draft.accountId && !draft.paymentMethod
    const account = accounts.find(item => item.id === draft.accountId)
    const immediate = !dueOn && !!account && account.currency === draft.currency && methods.some(item => item.id === draft.paymentMethod)
    const fail = (status: number, message: string, field?: string): PurchaseReviewResult => ({ status, message, field })
    if (!suppliers.active.some(item => item.id === draft.supplierId)) return fail(422, t('Select an active supplier.', 'Selecciona un proveedor activo.'), 'supplierId')
    if (!categories.active.some(item => item.id === draft.categoryId)) return fail(422, t('Select an active expense category.', 'Selecciona una categoría de gasto activa.'), 'categoryId')
    if (!Number.isSafeInteger(quantity) || quantity < 1) return fail(422, t('Enter a positive whole number of units.', 'Introduce una cantidad positiva de unidades enteras.'), 'quantity')
    if (!currency) return fail(422, t('Select an available currency.', 'Selecciona una moneda disponible.'), 'currency')
    if (!match || (match[2]?.length ?? 0) > currency.decimals) return fail(422, t('Enter a valid unit cost using the selected currency precision.', 'Introduce un costo unitario válido con la precisión de la moneda seleccionada.'), 'unitCost')
    if (!validDate(draft.effectiveOn)) return fail(422, t('Enter a valid purchase date.', 'Introduce una fecha de compra válida.'), 'effectiveOn')
    if (dueOn && !validDate(dueOn)) return fail(422, t('Enter a valid credit due date.', 'Introduce un vencimiento de crédito válido.'), 'dueOn')
    if (credit && dueOn < draft.effectiveOn) return fail(422, t('Credit due date must be on or after the purchase date.', 'El vencimiento del crédito debe ser igual o posterior a la fecha de compra.'), 'dueOn')
    if (!credit && !immediate) return dueOn === undefined
      ? fail(422, t('Select an account in the purchase currency and an active payment method.', 'Selecciona una cuenta en la moneda de compra y un método de pago activo.'), 'accountId')
      : fail(422, t('Enter a due date without immediate payment details.', 'Introduce un vencimiento sin datos de pago inmediato.'), 'dueOn')
    const minor = BigInt(match[1]) * 10n ** BigInt(currency.decimals) + BigInt((match[2] ?? '').padEnd(currency.decimals, '0') || '0')
    if (minor <= 0n) return fail(422, t('Enter a positive unit cost.', 'Introduce un costo unitario positivo.'), 'unitCost')
    if (!Number.isSafeInteger(stock.quantity + quantity)) return fail(422, t('Enter a quantity that does not exceed the stock limit.', 'Introduce una cantidad que no supere el límite de existencias.'), 'quantity')
    const total = minor * BigInt(quantity)
    const scale = 10n ** BigInt(currency.decimals)
    const totalText = currency.decimals ? `${total / scale}.${String(total % scale).padStart(currency.decimals, '0')}` : String(total)
    const details: [string, string][] = [
      [t('Supplier', 'Proveedor'), suppliers.active.find(item => item.id === draft.supplierId)?.name ?? ''],
      [t('Quantity', 'Cantidad'), `${quantity} ${stock.unit}`],
      [t('Unit cost', 'Costo unitario'), `${cost} ${currency.code}`],
      [t('Total', 'Total'), `${totalText} ${currency.code}`],
      [t('Purchase date', 'Fecha de compra'), draft.effectiveOn],
      [t('External support reference', 'Referencia externa de respaldo'), draft.reference],
      [t('Expense category', 'Categoría de gasto'), categories.active.find(item => item.id === draft.categoryId)?.name ?? ''],
      [t('Reason', 'Motivo'), draft.reason],
      [t('Current stock', 'Existencias actuales'), `${stock.quantity} ${stock.unit}`],
      [t('Stock after purchase', 'Existencias después de la compra'), `${stock.quantity + quantity} ${stock.unit}`],
    ]
    if (credit) {
      details.push([t('Due date', 'Vencimiento'), dueOn])
    } else {
      details.push(
        [t('Account', 'Cuenta'), account?.name ?? ''],
        [t('Payment method', 'Método de pago'), methods.find(item => item.id === draft.paymentMethod)?.name ?? ''],
        [t('Current account balance', 'Saldo actual de la cuenta'), account?.balance ?? ''],
      )
    }
    return {
      status: 200,
      review: {
        details,
        note: credit ? t('This creates a supplier bill and adds a FIFO stock lot.', 'Esto crea una factura del proveedor y añade un lote FIFO.') : t('This debits the selected account and adds a FIFO stock lot.', 'Esto debita la cuenta seleccionada y añade un lote FIFO.'),
        expectedRevision: stock.revision,
      },
    }
  })

export const confirmPurchase = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; csrf: string; draft: PurchaseDraft; expectedRevision: number; operationKey: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<PurchaseConfirmResult> => {
    const { draft, locale } = data
    const t = (en: string, es: string) => text(locale, en, es)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !data.operationKey || !Number.isSafeInteger(data.expectedRevision) || data.expectedRevision < 0) {
      return { status: 422, ok: false, unknown: false, message: t('The purchase could not be recorded. Review your details and try again. A backdated purchase requires a reason.', 'No se pudo registrar la compra. Revisa los datos e inténtalo de nuevo. Una compra con fecha anterior requiere un motivo.') }
    }
    const body = {
      supplierId: draft.supplierId, quantity: Number(draft.quantity), unitCost: draft.unitCost, currency: draft.currency,
      effectiveOn: draft.effectiveOn, reference: draft.reference, dueOn: draft.dueOn, accountId: draft.accountId,
      categoryId: draft.categoryId, paymentMethod: draft.paymentMethod, reason: draft.reason,
      expectedRevision: data.expectedRevision, operationKey: data.operationKey,
    }
    let response: Response
    try {
      response = await fetchAuthed(context, { path: `${apiBase(data.workspaceId)}/catalog/${encodeURIComponent(data.entryId)}/purchases`, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
    } catch {
      return { status: 502, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    }
    if (response.status === 401) clearSessionCookies()
    if (response.ok) {
      const result: { purchaseId?: string; payableId?: string; accountMovementId?: string } = await response.json().catch(() => ({}))
      if (!result.purchaseId) return { status: 502, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
      return { status: response.status, ok: true, unknown: false, purchaseId: result.purchaseId, payableId: result.payableId ?? '', accountMovementId: result.accountMovementId ?? '' }
    }
    if (response.status >= 500) {
      return { status: response.status, ok: false, unknown: true, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    }
    const problem = await responseProblem(response)
    const insufficientFunds = problem?.code === 'purchase-insufficient-funds'
    const message = insufficientFunds
      ? t('The selected account has insufficient funds on the purchase date or a later date. Choose another account or adjust the purchase.', 'La cuenta seleccionada no tiene fondos suficientes en la fecha de compra o en una fecha posterior. Elige otra cuenta o ajusta la compra.')
      : response.status === 409 ? t('Stock changed or the operation conflicts. Review the current stock and your draft.', 'Las existencias cambiaron o la operación está en conflicto. Revisa las existencias actuales y el borrador.')
        : response.status === 403 ? t('You do not have permission for this purchase.', 'No tienes permiso para esta compra.')
          : t('The purchase could not be recorded. Review your details and try again. A backdated purchase requires a reason.', 'No se pudo registrar la compra. Revisa los datos e inténtalo de nuevo. Una compra con fecha anterior requiere un motivo.')
    return { status: response.status, ok: false, unknown: false, message, field: insufficientFunds ? 'accountId' : undefined }
  })

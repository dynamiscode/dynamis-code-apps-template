import { createServerFn } from '@tanstack/react-start'
import { fetchAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { formatMinor, integerMinor, responseProblem, text, validDate, type FlowLocale } from './stock-shared'
import type { WorkspaceCatalogContext, WorkspacePaymentMethodsContext } from './private-ui-types'
import type { StockView } from './stock'
import type { FinanceList } from './finance-accounts'

export type SaleReceiptView = { id: string; accountId: string; accountName: string; directId: string; movementId: string; transactionId: string; amountMinor: string; currency: string; currencyDecimals: number; effectiveOn: string; paymentMethod: string; supportReference: string; correctionOf: string }
export type SaleRow = { id: string; movementId: string; correctionOf: string; quantity: number; agreedPriceMinor: string; saleValueMinor?: string; totalMinor?: string; marginMinor?: string | null; costAmounts?: { currency: string; currencyDecimals?: number; amountMinor: string }[]; currency: string; currencyDecimals: number; effectiveOn: string; reason: string; supportReference?: string; hasReceipt?: boolean; receipt?: SaleReceiptView | null }
export type SaleHistory = { sales: SaleRow[]; canSell: boolean; canCorrect: boolean; canReceipt?: boolean }

export type SaleDraft = {
  priceId: string
  quantity: string
  agreedPrice: string
  currency: string
  effectiveOn: string
  reason: string
  saleId: string
  recordReceipt: boolean
  accountId: string
  paymentMethod: string
  supportReference: string
}

export type SaleContext = {
  stock: { quantity: number; unit: string; revision: number }
  item: { id: string; name: string; archived: boolean; prices: { id: string; mode: string; amount: string | null; currency: string; variant: string; eligibility: string; revision: number }[] }
  history: { canSell: boolean; canCorrect: boolean; canReceipt?: boolean }
  currencies: { code: string; decimals: number }[]
  methods: { id: string; name: string }[]
  accounts: { id: string; name: string; currency: string }[]
  canCreateAccount: boolean
  original: SaleRow | null
}

export type SaleLoadResult = { status: 200; context: SaleContext } | { status: number; message: string }

export type SaleReviewMeta = { expectedRevision: number; expectedPriceRevision: number; currency: string; recordReceipt: boolean }

export type SaleReview = {
  details: [string, string][]
  note: string
  meta: SaleReviewMeta
}

export type SaleReviewResult =
  | { status: 200; review: SaleReview }
  | { status: number; message: string; field?: string }

export type SaleConfirmResult = {
  status: number
  ok: boolean
  unknown: boolean
  message?: string
  field?: string
  sale?: { id: string; movementId: string; receipt: { accountId: string; movementId: string } | null }
  correction?: boolean
}

type SaleData = {
  stock: NonNullable<StockView['stock']>
  catalog: WorkspaceCatalogContext
  item: WorkspaceCatalogContext['entries'][number]
  history: SaleHistory
  methods: { id: string; name: string }[]
  accounts: { id: string; name: string; currency: string }[]
  canCreateAccount: boolean
}

async function readSaleData(context: Parameters<typeof fetchAuthed>[0], workspaceId: number, entryId: string, correction: boolean): Promise<{ ok: true; data: SaleData } | { ok: false; status: number }> {
  const api = `/_internal/ui/v1/workspaces/${workspaceId}`
  const read = async <T,>(path: string): Promise<T | null> => {
    try {
      const response = await fetchAuthed(context, { path: `${api}${path}`, method: 'GET' })
      if (response.status === 401) clearSessionCookies()
      return response.ok ? await response.json() as T : null
    } catch {
      return null
    }
  }
  const readAccounts = async (): Promise<{ list: FinanceList['accounts']; canCreate: boolean }> => {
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
    read<StockView>(`/catalog/${encodeURIComponent(entryId)}/stock`),
    read<WorkspaceCatalogContext>('/catalog/context'),
    read<SaleHistory>(`/catalog/${encodeURIComponent(entryId)}/sales`),
    correction ? Promise.resolve(null) : read<WorkspacePaymentMethodsContext>('/settings/transactions/payment-methods'),
    readAccounts(),
  ])
  const item = catalog?.entries.find(candidate => candidate.id === entryId)
  if (!stock?.stock || !catalog || !item || !history) return { ok: false, status: 403 }
  return {
    ok: true,
    data: {
      stock: stock.stock,
      catalog,
      item,
      history,
      methods: (methods?.methods ?? []).filter(item => item.enabled).map(item => ({ id: item.id, name: item.name })),
      accounts: financeAccounts.list.map(item => ({ id: item.id, name: item.name, currency: item.currency })),
      canCreateAccount: financeAccounts.canCreate,
    },
  }
}

function historyPermissions(data: SaleData, original: SaleRow | undefined, correction: boolean): boolean {
  return correction ? data.history.canCorrect && Boolean(original) : data.history.canSell && !data.item.archived
}

export const loadSaleContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; saleId: string; correction: boolean; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<SaleLoadResult> => {
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId) return { status: 400, message: text(data.locale, 'Invalid request.', 'Solicitud no válida.') }
    const loaded = await readSaleData(context, data.workspaceId, data.entryId, data.correction)
    if (!loaded.ok) return { status: 403, message: text(data.locale, 'Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.') }
    const original = data.correction ? loaded.data.history.sales.find(candidate => candidate.id === data.saleId && !candidate.correctionOf) : undefined
    if (!historyPermissions(loaded.data, original, data.correction) || (data.correction && !data.saleId)) {
      return { status: 403, message: text(data.locale, 'Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.') }
    }
    return {
      status: 200,
      context: {
        stock: loaded.data.stock,
        item: {
          id: loaded.data.item.id, name: loaded.data.item.name, archived: loaded.data.item.archived,
          prices: loaded.data.item.prices.map(price => ({ id: price.id, mode: price.mode, amount: price.amount ?? null, currency: price.currency, variant: price.variant, eligibility: price.eligibility, revision: price.revision })),
        },
        history: loaded.data.history,
        currencies: loaded.data.catalog.currencies.map(item => ({ code: item.code, decimals: item.decimals })),
        methods: loaded.data.methods,
        accounts: loaded.data.accounts,
        canCreateAccount: loaded.data.canCreateAccount,
        original: original ?? null,
      },
    }
  })

export const reviewSale = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; correction: boolean; draft: SaleDraft; csrf: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<SaleReviewResult> => {
    const { draft, locale, correction } = data
    const es = locale === 'es'
    const t = (en: string, spanish: string) => text(locale, en, spanish)
    const loaded = await readSaleData(context, data.workspaceId, data.entryId, correction)
    if (!loaded.ok) return { status: 403, message: t('Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.') }
    const saleData = loaded.data
    const original = correction ? saleData.history.sales.find(candidate => candidate.id === draft.saleId && !candidate.correctionOf) : undefined
    if (!historyPermissions(saleData, original, correction)) return { status: 403, message: t('Required details or permissions are unavailable.', 'Los datos o permisos necesarios no están disponibles.') }
    const current = saleData.stock
    const item = saleData.item
    const history = saleData.history
    const fail = (status: number, message: string, field?: string): SaleReviewResult => ({ status, message, field })
    const quantity = correction ? original?.quantity : Number(draft.quantity)
    const price = item.prices.find(candidate => candidate.id === draft.priceId)
    if (quantity === undefined || !Number.isSafeInteger(quantity) || quantity < 1 || (!correction && quantity > current.quantity)) return fail(422, t('Enter a quantity available in stock.', 'Introduce una cantidad disponible en existencias.'), 'quantity')
    const effectiveOn = draft.effectiveOn
    if (!validDate(effectiveOn) || (correction && !draft.reason.trim())) return fail(422, t('Enter a valid effective date and required reason.', 'Introduce una fecha efectiva válida y el motivo requerido.'), !validDate(effectiveOn) ? 'effectiveOn' : 'reason')
    if (correction && original && effectiveOn < original.effectiveOn) return fail(422, t('The correction date cannot precede the original sale date.', 'La fecha de corrección no puede preceder la fecha de la venta original.'), 'effectiveOn')
    if (!correction && (!price || !/^\d+(?:\.\d+)?$/.test(draft.agreedPrice.trim()))) return fail(422, t('Select a price and enter a nonnegative agreed price.', 'Selecciona un precio e introduce un precio acordado no negativo.'), 'agreedPrice')
    if (!correction && price?.currency !== draft.currency) return fail(409, t('The currency changed. Refresh options and check the price.', 'La moneda cambió. Actualiza las opciones y revisa el precio.'), 'priceId')
    if (!correction && price?.mode === 'fixed' && price.amount && /^\d+(?:\.\d+)?$/.test(price.amount)) {
      const canonicalAmount = (amount: string) => amount.replace(/^0+(?=\d)/, '').replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '')
      if (canonicalAmount(draft.agreedPrice.trim()) !== canonicalAmount(price.amount)) {
        if (!history.canCorrect) return fail(403, t('Only owners and admins can change a fixed price. Use the listed price or ask an owner or admin.', 'Solo los propietarios y administradores pueden cambiar un precio fijo. Usa el precio de catálogo o consulta a un propietario o administrador.'), 'agreedPrice')
        if (!draft.reason.trim()) return fail(422, t('Enter a reason for changing the fixed price.', 'Introduce un motivo para cambiar el precio fijo.'), 'reason')
      }
    }
    const expectedRevision = current.revision
    const expectedPriceRevision = price?.revision ?? 0
    let resultingStock = correction ? current.quantity + quantity : current.quantity - quantity
    let saleValueMinor = ''
    let costAmounts: { currency: string; currencyDecimals?: number; amountMinor: string }[] = []
    let marginMinor: string | null = null
    let effectiveRecordReceipt = false
    const currencyDecimals = (currency: string) => saleData.catalog.currencies.find(entry => entry.code === currency)?.decimals
    if (!correction && price) {
      const decimals = currencyDecimals(price.currency)
      const unitMinor = decimals === undefined ? null : integerMinor(draft.agreedPrice, decimals)
      if (unitMinor === null) return fail(422, t('Enter a valid agreed price using the selected currency precision.', 'Introduce un precio acordado válido con la precisión de la moneda seleccionada.'), 'agreedPrice')
      const total = unitMinor * BigInt(quantity)
      const wantsReceipt = draft.recordReceipt && total > 0n
      effectiveRecordReceipt = wantsReceipt
      if (draft.recordReceipt && total > 0n) {
        if (!history.canReceipt) return fail(403, t('Receipt permission changed. Refresh options.', 'Cambió el permiso de cobro. Actualiza las opciones.'))
        const account = saleData.accounts.find(entry => entry.id === draft.accountId)
        if (!account || account.currency !== price.currency) return fail(422, t('Select an active receipt account in the sale currency, or choose an unpaid sale.', 'Selecciona una cuenta de recibo activa en la moneda de la venta, o elige una venta sin cobro.'), 'accountId')
        if (!saleData.methods.some(entry => entry.id === draft.paymentMethod)) return fail(422, t('Select an enabled payment method for the immediate receipt.', 'Selecciona un método de pago habilitado para el recibo inmediato.'), 'paymentMethod')
      }
      try {
        const response = await fetchAuthed(context, {
          path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/sales/preview`,
          method: 'POST', csrf: data.csrf,
          body: JSON.stringify({ priceId: price.id, quantity, agreedPrice: draft.agreedPrice, currency: price.currency, effectiveOn, reason: draft.reason, expectedRevision: current.revision, expectedPriceRevision: price.revision, recordReceipt: wantsReceipt, accountId: wantsReceipt ? draft.accountId : '', paymentMethod: wantsReceipt ? draft.paymentMethod : '', supportReference: wantsReceipt ? draft.supportReference : '' }),
        })
        if (response.status === 401) clearSessionCookies()
        if (!response.ok) {
          const problem = await responseProblem(response)
          const code = problem?.code ?? ''
          const message = code === 'stock-backdated-conflict' ? t('This date conflicts with later stock costs. Choose a later date or reconcile inventory history.', 'Esta fecha entra en conflicto con costos posteriores. Elige una fecha posterior o concilia el historial de existencias.')
            : code === 'stock-uncosted' ? t('Record supported acquisition costs for uncosted stock before selling it.', 'Registra costos de adquisición respaldados para las unidades sin costo antes de venderlas.')
              : response.status === 409 ? t('Stock, the listed price or related records changed. Review the current details and your draft.', 'Las existencias, el precio de catálogo o los registros relacionados cambiaron. Revisa los datos actuales y tu borrador.')
                : response.status === 403 ? t('Your access may have changed. Reviewing this sale requires current inventory and finance permissions.', 'Tu acceso puede haber cambiado. Revisar esta venta requiere permisos actuales de inventario y finanzas.')
                  : t('Check the sale details and try again. A backdated sale requires a reason.', 'Revisa los datos de la venta e inténtalo de nuevo. Una venta con fecha anterior requiere un motivo.')
          return fail(response.status, message, response.status === 409 ? 'quantity' : 'agreedPrice')
        }
        const result: { sale?: SaleRow; stock?: { quantity: number } } = await response.json()
        if (!result.sale || !result.stock) return fail(503, t('Could not load authorized cost and margin. Review the current details and try again.', 'No se pudieron cargar el costo y el margen autorizados. Revisa los datos actuales e inténtalo de nuevo.'))
        resultingStock = result.stock.quantity
        saleValueMinor = result.sale.totalMinor ?? result.sale.saleValueMinor ?? ''
        costAmounts = result.sale.costAmounts ?? []
        marginMinor = result.sale.marginMinor ?? null
      } catch {
        return fail(503, t('Could not load authorized cost and margin. Review the current details and try again.', 'No se pudieron cargar el costo y el margen autorizados. Revisa los datos actuales e inténtalo de nuevo.'))
      }
    } else if (original) {
      saleValueMinor = original.totalMinor ?? original.saleValueMinor ?? (BigInt(original.agreedPriceMinor) * BigInt(quantity)).toString()
      costAmounts = original.costAmounts ?? []
      marginMinor = original.marginMinor ?? null
    }
    const details: [string, string][] = []
    details.push([t('Item', 'Elemento'), item.name], [t('Quantity', 'Cantidad'), `${quantity} ${current.unit}`])
    if (correction && original) {
      const originalPrice = formatMinor(original.agreedPriceMinor, original.currencyDecimals) ?? original.agreedPriceMinor
      details.push([t('Original unit price', 'Precio unitario original'), `${originalPrice} ${original.currency}`], [t('Original date', 'Fecha original'), original.effectiveOn])
    } else if (price) {
      details.push([t('Variant', 'Variante'), price.variant], [t('Listed unit price', 'Precio unitario de catálogo'), `${price.amount ?? t('Manual', 'Manual')} ${price.currency}`], [t('Agreed unit price', 'Precio unitario acordado'), `${draft.agreedPrice} ${price.currency}`])
    }
    const valueDecimals = price ? currencyDecimals(price.currency) : original ? original.currencyDecimals : undefined
    const currency = price?.currency ?? original?.currency ?? ''
    const formattedValue = valueDecimals === undefined ? saleValueMinor : formatMinor(saleValueMinor, valueDecimals) ?? saleValueMinor
    const formattedMargin = marginMinor === null ? t('Unavailable across currencies', 'No disponible entre monedas') : valueDecimals === undefined ? marginMinor : formatMinor(marginMinor, valueDecimals) ?? marginMinor
    details.push([t('Sale value', 'Valor de la venta'), `${formattedValue || '—'} ${currency}`], [t('Date', 'Fecha'), effectiveOn], [t('Reason', 'Motivo'), draft.reason || '—'])
    if (!correction) {
      const immediate = effectiveRecordReceipt && saleValueMinor !== '' && !/^0+$/.test(saleValueMinor)
      const account = saleData.accounts.find(entry => entry.id === draft.accountId)
      details.push([t('Payment', 'Pago'), immediate ? t('Record immediate receipt', 'Registrar recibo inmediato') : t('Unpaid sale (no receipt)', 'Venta sin cobro (sin recibo)')])
      if (immediate) {
        if (draft.supportReference) details.push([t('Support reference', 'Referencia de respaldo'), draft.supportReference])
        details.push([t('Receipt account', 'Cuenta de recibo'), account ? `${account.name} (${account.currency})` : '—'], [t('Payment method', 'Método de pago'), saleData.methods.find(entry => entry.id === draft.paymentMethod)?.name ?? '—'])
      }
    } else if (original) {
      details.push([t('Receipt reversal', 'Reversión de recibo'), original.hasReceipt ? (original.receipt ? t('Compensating reversal recorded', 'Reversión compensatoria registrada') : t('Receipt details restricted by permissions', 'Detalles del recibo restringidos por permisos')) : t('No receipt to reverse', 'No hay recibo que revertir')])
    }
    details.push(
      [t('Resulting stock', 'Existencias resultantes'), `${resultingStock} ${current.unit}`],
      [t('FIFO inventory cost', 'Costo FIFO de existencias'), costAmounts.length ? costAmounts.map(cost => { const decimals = cost.currencyDecimals ?? currencyDecimals(cost.currency); const formatted = decimals === undefined ? null : formatMinor(cost.amountMinor, decimals); return `${formatted ?? cost.amountMinor} ${cost.currency}` }).join(', ') : t('Unavailable', 'No disponible')],
      [t('Gross margin', 'Margen bruto'), marginMinor === null ? formattedMargin : `${formattedMargin} ${currency}`],
    )
    const note = correction
      ? original?.hasReceipt ? t('This adds a compensating stock and cost movement and reverses the original receipt in the same account. Original sale and receipt history is preserved.', 'Esto añade un movimiento compensatorio de existencias y costo y revierte el recibo original en la misma cuenta. Se conserva el historial original de venta y recibo.') : t('This adds a compensating stock and cost movement and restores FIFO cost. No receipt is reversed.', 'Esto añade un movimiento compensatorio de existencias y costo y restaura el costo FIFO. No se revierte ningún recibo.')
      : effectiveRecordReceipt && saleValueMinor !== '' && !/^0+$/.test(saleValueMinor)
        ? t('This records one sale, one receipt to the selected account, reduced stock and FIFO cost. The account receipt records movement only; it is not proof of bank settlement.', 'Esto registra una venta, un recibo en la cuenta seleccionada, menos existencias y el costo FIFO. El recibo en la cuenta solo registra el movimiento; no es prueba de liquidación bancaria.')
        : t('This records the sale and reduced stock with FIFO cost. No receipt is recorded.', 'Esto registra la venta y menos existencias con costo FIFO. No se registra ningún recibo.')
    return {
      status: 200,
      review: {
        details,
        note,
        meta: { expectedRevision, expectedPriceRevision, currency: correction ? (original?.currency ?? currency) : currency, recordReceipt: effectiveRecordReceipt },
      },
    }
  })

export const confirmSale = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; correction: boolean; saleId: string; csrf: string; draft: SaleDraft; meta: SaleReviewMeta; operationKey: string; locale: FlowLocale }) => input)
  .handler(async ({ data, context }): Promise<SaleConfirmResult> => {
    const { draft, meta, correction, locale } = data
    const t = (en: string, spanish: string) => text(locale, en, spanish)
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.entryId || !data.operationKey || !Number.isSafeInteger(meta.expectedRevision) || meta.expectedRevision < 0) {
      return { status: 422, ok: false, unknown: false, message: t('Check the sale details and try again. A backdated sale requires a reason.', 'Revisa los datos de la venta e inténtalo de nuevo. Una venta con fecha anterior requiere un motivo.') }
    }
    const body = correction
      ? { effectiveOn: draft.effectiveOn, reason: draft.reason, expectedRevision: meta.expectedRevision, operationKey: data.operationKey }
      : {
        priceId: draft.priceId, quantity: Number(draft.quantity), agreedPrice: draft.agreedPrice, currency: meta.currency,
        effectiveOn: draft.effectiveOn, reason: draft.reason, expectedRevision: meta.expectedRevision,
        expectedPriceRevision: meta.expectedPriceRevision, recordReceipt: meta.recordReceipt,
        accountId: meta.recordReceipt ? draft.accountId : '', paymentMethod: meta.recordReceipt ? draft.paymentMethod : '',
        supportReference: meta.recordReceipt ? draft.supportReference : '', operationKey: data.operationKey,
      }
    const suffix = correction ? `/${encodeURIComponent(data.saleId)}/corrections` : ''
    let response: Response
    try {
      response = await fetchAuthed(context, {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/${encodeURIComponent(data.entryId)}/sales${suffix}`,
        method: 'POST', csrf: data.csrf, body: JSON.stringify(body),
      })
    } catch {
      return { status: 502, ok: false, unknown: true, correction, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    }
    if (response.status === 401) clearSessionCookies()
    if (response.ok) {
      const result: { sale?: SaleRow; stock?: { quantity: number; unit: string } } = await response.json().catch(() => ({}))
      if (!result.sale?.id || !result.sale.movementId) return { status: 502, ok: false, unknown: true, correction, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
      return {
        status: response.status, ok: true, unknown: false, correction,
        sale: { id: result.sale.id, movementId: result.sale.movementId, receipt: result.sale.receipt?.accountId && result.sale.receipt.movementId ? { accountId: result.sale.receipt.accountId, movementId: result.sale.receipt.movementId } : null },
      }
    }
    if (response.status >= 500) return { status: response.status, ok: false, unknown: true, correction, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') }
    const problem = await responseProblem(response)
    const code = problem?.code ?? ''
    const message = code === 'stock-backdated-conflict' ? t('This date conflicts with later stock costs. Choose a later date or reconcile inventory history.', 'Esta fecha entra en conflicto con costos posteriores. Elige una fecha posterior o concilia el historial de existencias.')
      : code === 'stock-uncosted' ? t('Record supported acquisition costs for uncosted stock before selling it.', 'Registra costos de adquisición respaldados para las unidades sin costo antes de venderlas.')
        : code === 'sale-insufficient-account-funds' ? t('The selected account cannot cover this cancellation on the selected date without a negative balance. Review the account or date.', 'La cuenta seleccionada no puede cubrir esta cancelación en la fecha indicada sin un saldo negativo. Revisa la cuenta o la fecha.')
          : response.status === 409 ? t('Stock, the listed price or related receipt records changed. Review the current details and your draft.', 'Las existencias, el precio de catálogo o los registros de recibo cambiaron. Revisa los datos actuales y tu borrador.')
            : response.status === 403 ? t('Your access may have changed. Recording this sale or receipt requires current inventory and finance permissions.', 'Tu acceso puede haber cambiado. Registrar esta venta o recibo requiere permisos actuales de inventario y finanzas.')
              : t('Check the sale details and try again. A backdated sale requires a reason.', 'Revisa los datos de la venta e inténtalo de nuevo. Una venta con fecha anterior requiere un motivo.')
    const field = code === 'sale-insufficient-account-funds' && !correction ? 'accountId' : code === 'stock-backdated-conflict' ? 'effectiveOn' : response.status === 422 ? (correction ? 'reason' : 'quantity') : undefined
    return { status: response.status, ok: false, unknown: false, correction, message, field }
  })

import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, publicOrigin } from './private-ui'

export type Payable = { id: string; supplierId: string; categoryId: string; amount: string; outstanding: string; outstandingMinor: string; currency: string; effectiveOn: string; dueOn: string; documentNumber?: string; status: string; revision: number }
export type PayableList = { payables: Payable[]; canCreate: boolean; locale: string }
export type CardPurchase = { id: string; cardId: string; payableId: string; amount: string; amountMinor: string; creditableMinor: string; creditable: string; currency: string; effectiveOn: string; reference: string; reason: string; createdAt: string; corrected: boolean; hasCredits: boolean; correctionOn?: string; correctionReason?: string }
export type CardPurchaseCredit = { id: string; cardId: string; purchaseId: string; payableId: string; supplierId: string; amount: string; amountMinor: string; currency: string; effectiveOn: string; reference: string; reason: string; status: string; createdAt: string }
export type PayableDetail = { payable: Payable; payments: { id: string; accountId: string; accountName: string; correctionOn?: string; reversalId?: string; transactionId?: string; movementId?: string; amount: string; effectiveOn: string; corrected: boolean; reason: string; createdAt: string }[]; cardPurchases: CardPurchase[]; cardCredits: CardPurchaseCredit[]; credits: { id: string; reference: string; amount: string; currency: string; effectiveOn: string; status: string; createdAt: string; corrected: boolean; correctionOn?: string; correctionReason?: string }[]; revisions: { revision: number; amount: string; effectiveOn: string; correctionOn: string | null; reason: string; createdAt: string; canceled: boolean }[]; inventoryPurchase?: boolean; canPay: boolean; canCardPurchase: boolean; canCredit: boolean; canCorrect: boolean; locale: string }
const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/payables`

function creditAmountMinor(amount: string, formattedBill: string, locale: string): { minor: bigint; scale: number } | null {
 try {
  const decimal = locale === 'es' ? ',' : '.'
  const scale = formattedBill.split(decimal)[1]?.length ?? 0
  const group = locale === 'es' ? '.' : ','
  const parts = amount.trim().split(decimal)
  if (parts.length > 2 || (parts.length === 2 && (!parts[1] || parts[1].length > scale || !/^\d+$/.test(parts[1])))) return null
  const whole = parts[0]
  if (!(whole.includes(group) ? /^\d{1,3}(?:[.,]\d{3})+$/.test(whole) : /^\d+$/.test(whole))) return null
  return { minor: BigInt(whole.split(group).join('') + (parts[1] ?? '').padEnd(scale, '0')), scale }
 } catch { return null }
}
function formatCreditMinor(amount: bigint, scale: number, locale: string): string {
 const digits = amount.toString().padStart(scale + 1, '0')
 return scale ? `${digits.slice(0, -scale)}${locale === 'es' ? ',' : '.'}${digits.slice(-scale)}` : digits
}
export const loadPayables = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<PayableList>(context, { path: base(data.workspaceId), deniedStatuses: [403], errorMessage: 'Unable to load payables' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadPayable = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; id: string }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<PayableDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load payable' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadPayableOptions = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number }) => input).handler(async ({ data, context }) => {
 const options = await Promise.all([
  loadAuthedGet<{ categories: { id: string; name: string; archived: boolean }[] }>(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`, deniedStatuses: [403], errorMessage: 'Unable to load expense categories' }, { onUnauthorized: () => clearSessionCookies() }),
  loadAuthedGet<{ methods: { id: string; name: string; enabled: boolean }[] }>(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/payment-methods`, deniedStatuses: [403], errorMessage: 'Unable to load payment methods' }, { onUnauthorized: () => clearSessionCookies() }),
 ])
 return { categories: options[0].status === 'ok' ? options[0].data.categories.filter(item => !item.archived) : [], methods: options[1].status === 'ok' ? options[1].data.methods.filter(item => item.enabled) : [] }
})

export type PayableAction = 'create' | 'payment' | 'paymentCorrection' | 'billCorrection' | 'resolveCorrectionDate' | 'credit' | 'creditCorrection'
export type PayableDetailRow = { label: string; value: string }
export type PayableReview = {
 supplierName: string
 outstanding: string
 currency: string
 details: PayableDetailRow[]
 accountSummary: string | null
 creditReview: { due: { label: string; amount: string; currency: string } | null; message: string } | null
 explanation: string
}
export type PayableSubmitInput = {
 workspaceId: number
 id?: string
 csrf: string
 locale: 'en' | 'es'
 action: PayableAction
 step: 'review' | 'confirm'
 operationKey: string
 values: Record<string, string>
}
export type PayableSubmitResult =
 | { status: 'saved'; id: string }
 | { status: 'review'; review: PayableReview; values: Record<string, string> }
 | { status: 'edit'; statusCode: number; message: string; values: Record<string, string> }
 | { status: 'unknown'; statusCode: number; message: string; details: PayableDetailRow[]; values: Record<string, string> }
 | { status: 'signed-out' }
 | { status: 'denied'; message: string }

export const submitPayable = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: PayableSubmitInput) => input)
 .handler(async ({ data, context }): Promise<PayableSubmitResult> => {
  const es = data.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) return { status: 'denied', message: 'Request denied.' }
  if (!context.session) return { status: 'signed-out' }
  if (!context.csrfCookie || data.csrf !== context.csrfCookie || !context.origin || !publicOrigin || context.origin !== publicOrigin) {
   return { status: 'denied', message: 'Request denied.' }
  }
  const workspaceId = data.workspaceId
  const id = data.id
  const action = data.action
  const raw = data.values && typeof data.values === 'object' ? data.values : {}
  const draft: Record<string, string> = Object.fromEntries(Object.entries(raw).filter((entry): entry is [string, string] => typeof entry[1] === 'string'))
  const value = (key: string) => draft[key] ?? ''
  const edit = (message: string, statusCode: number): PayableSubmitResult => ({ status: 'edit', statusCode, message, values: { ...draft } })
  if (!['create', 'payment', 'paymentCorrection', 'billCorrection', 'resolveCorrectionDate', 'credit', 'creditCorrection'].includes(action) || (action === 'create') !== !id) {
   return edit('Invalid request.', 400)
  }
  const fields = action === 'create' ? ['supplierId','documentNumber','amount','currency','effectiveOn','dueOn','categoryId','classification','reason'] : action === 'payment' ? ['accountId','amount','currency','effectiveOn','categoryId','methodId','reason'] : action === 'credit' ? ['reference','amount','currency','effectiveOn','reason','attested'] : action === 'billCorrection' ? ['amount','currency','effectiveOn','correctionOn','dueOn','categoryId','reason','cancel'] : action === 'resolveCorrectionDate' ? ['correctionOn','reason'] : ['effectiveOn','reason']
  const labels: Record<string,string> = { documentNumber:t('Document number','Número de documento'), reference:t('Supplier credit reference','Referencia del crédito del proveedor'), attested:t('I attest that this supplier credit is valid','Confirmo que este crédito del proveedor es válido'), supplierId:t('Supplier ID','ID de proveedor'), accountId:t('Account ID','ID de cuenta'), amount:t('Amount','Importe'), currency:t('Currency','Moneda'), effectiveOn:t('Effective date','Fecha efectiva'), correctionOn:t('Correction effective date','Fecha efectiva de la corrección'), dueOn:t('Due date','Vencimiento'), reason:t('Reason','Motivo'), categoryId:t('Expense category ID','ID de categoría de gastos'), classification:t('Classification','Clasificación'), methodId:t('Payment method ID','ID de método de pago'), cancel:t('Cancel bill (1 for yes)','Cancelar factura (1 para sí)') }
  const unknownDetails = (): PayableDetailRow[] => fields.map(key => ({ label: labels[key] ?? key, value: value(key) }))
  const unknown = (message: string, statusCode: number): PayableSubmitResult => ({ status: 'unknown', statusCode, message, details: unknownDetails(), values: { ...draft } })
  if (action === 'credit' && value('attested') !== '1') return edit(t('Confirm the supplier credit attestation.','Confirma la declaración del crédito del proveedor.'), 422)
  if (data.step !== 'confirm' && action !== 'create') {
   let response: Response
   try { response = await fetchAuthed(context, { path: `${base(workspaceId)}/${encodeURIComponent(id ?? '')}`, method: 'GET' }) } catch { return edit(t('Current bill is unavailable. Your draft is retained.','La factura actual no está disponible. Se conserva el borrador.'),502) }
   if (!response.ok) return edit(t('Current bill is unavailable. Your draft is retained.','La factura actual no está disponible. Se conserva el borrador.'),response.status)
   const detail: PayableDetail = await response.json(); const p = detail.payable
   if ((action === 'payment' && !detail.canPay) || (action === 'credit' && !detail.canCredit) || (action !== 'payment' && action !== 'credit' && !detail.canCorrect)) return edit(t('You cannot perform this action.','No puedes realizar esta acción.'),403)
   if ((action === 'credit' || action === 'creditCorrection') && Number(value('revision')) !== p.revision) {
    draft.revision = String(p.revision); draft.expectedOutstandingMinor = p.outstandingMinor
    if (action === 'credit') draft.currency = p.currency
    return edit(t('The bill changed. Review the current values and your draft.','La factura cambió. Revisa los valores actuales y el borrador.'),409)
   }
   if (action === 'credit' && value('currency') !== p.currency) return edit(t('The bill currency changed. Return to the bill.','La moneda de la factura cambió. Vuelve a la factura.'),409)
   const sourceCredit = action === 'creditCorrection' ? detail.credits.find(item => item.id === value('creditId') && !item.corrected) : undefined
   if (action === 'creditCorrection' && !sourceCredit) return edit(t('This credit cannot be corrected.','Este crédito no se puede corregir.'),409)
   if (action === 'paymentCorrection' && !detail.payments.some(item => item.id === value('paymentId') && !item.corrected)) return edit(t('This payment cannot be corrected.','Este pago no se puede corregir.'),409)
   if (action === 'billCorrection' && Number(value('revision')) !== p.revision) return edit(t('The bill changed. Return to review current values.','La factura cambió. Vuelve a revisar los valores actuales.'),409)
   if (action === 'resolveCorrectionDate' && !detail.revisions.some(item => item.revision > 1 && String(item.revision) === value('targetRevision') && item.correctionOn === null)) return edit(t('This correction date is already resolved or unavailable.','Esta fecha de corrección ya está resuelta o no está disponible.'),409)
   let supplierResponse: Response
   try { supplierResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/suppliers/${encodeURIComponent(p.supplierId)}`, method: 'GET' }) } catch { return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'),502) }
   if (!supplierResponse.ok) return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'), supplierResponse.status === 403 || supplierResponse.status === 404 ? 403 : supplierResponse.status)
   let supplier: { supplier: { name: string } }
   try { supplier = await supplierResponse.json() } catch { return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'),502) }
   draft.expectedOutstandingMinor = p.outstandingMinor
   let accountSummary: string | null = null
   if (action === 'payment' || action === 'paymentCorrection') {
    const accountId = action === 'payment' ? value('accountId') : detail.payments.find(item => item.id === value('paymentId'))?.accountId
    if (!accountId) return edit(t('Account unavailable.','Cuenta no disponible.'),403)
    let accountResponse: Response
    try { accountResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts/${encodeURIComponent(accountId)}`, method: 'GET' }) } catch { return edit(t('Account unavailable. Your draft is retained.','Cuenta no disponible. Se conserva el borrador.'),502) }
    if (!accountResponse.ok) return edit(t('Account unavailable. Your draft is retained.','Cuenta no disponible. Se conserva el borrador.'),accountResponse.status)
    let accountData: { account: { name: string; balance: string; balanceMinor: string; movementVersion: string; currency: string } }
    try { accountData = await accountResponse.json() } catch { return edit(t('Account unavailable. Your draft is retained.','Cuenta no disponible. Se conserva el borrador.'),502) }
    draft.accountId = accountId; draft.expectedAccountBalanceMinor = accountData.account.balanceMinor; draft.expectedAccountRevision = accountData.account.movementVersion
    accountSummary = `${accountData.account.name}: ${accountData.account.balance} ${accountData.account.currency}`
   }
   const details: PayableDetailRow[] = []
   if (action === 'resolveCorrectionDate') details.push({ label: t('Revision','Revisión'), value: value('targetRevision') })
   if (sourceCredit) details.push({ label: t('Original credit','Crédito original'), value: `${sourceCredit.reference} · ${sourceCredit.amount} ${sourceCredit.currency} · ${sourceCredit.effectiveOn} · ${sourceCredit.status === 'pending_review' ? t('Pending review','Pendiente de revisión') : sourceCredit.status === 'applied' ? t('Applied','Aplicado') : sourceCredit.status}` })
   if (p.documentNumber) details.push({ label: labels.documentNumber, value: p.documentNumber })
   if (action === 'payment' || action === 'paymentCorrection') {
    const correcting = action === 'paymentCorrection'
    const original = correcting ? detail.payments.find(item => item.id === value('paymentId')) : null
    const amount = creditAmountMinor(original?.amount ?? value('amount'), p.amount, es ? 'es' : 'en')
    if (!amount || amount.minor <= 0n) return edit(t('Check the amount and currency precision.', 'Revisa el importe y los decimales de la moneda.'), 422)
    const remaining = BigInt(p.outstandingMinor) + (correcting ? amount.minor : -amount.minor)
    if (remaining < 0n) return edit(t('Payment exceeds the amount due.', 'El pago supera el saldo pendiente.'), 422)
    if (original) details.push({ label: t('Original payment','Pago original'), value: `${original.effectiveOn} · ${original.amount} ${p.currency}` })
    details.push({ label: correcting ? t('Due after correction','Pendiente tras corregir') : t('Due after payment','Pendiente tras pagar'), value: `${formatCreditMinor(remaining, amount.scale, es ? 'es' : 'en')} ${p.currency}` })
   }
   for (const key of fields) if (key !== 'accountId') details.push({ label: labels[key] ?? key, value: key === 'attested' ? t('Confirmed','Confirmada') : value(key) || '—' })
   let creditReview: PayableReview['creditReview'] = null
   if (action === 'credit') {
    const amount = creditAmountMinor(value('amount'), p.amount, es ? 'es' : 'en')
    if (!amount || amount.minor <= 0n || !value('reference').trim() || !value('effectiveOn')) return edit(t('Enter a valid reference, amount and effective date.','Introduce una referencia, un importe y una fecha efectiva válidos.'),422)
    const due = BigInt(p.outstandingMinor)
    const excess = amount.minor > due
    const inventory = detail.inventoryPurchase === true
    const held = excess || inventory
    const dueAfter = held ? due : due - amount.minor
    const reviewMessage = inventory ? t('Pending review: credits for inventory purchases are held for review without reducing the amount due.','Pendiente de revisión: los créditos por compras de inventario quedan pendientes de revisión sin reducir el importe pendiente.') : excess ? t('Pending review: this credit exceeds the amount due and will not reduce it.','Pendiente de revisión: este crédito supera el importe pendiente y no lo reducirá.') : t('Historical balances are checked on confirmation and may require review.','Los saldos históricos se comprueban al confirmar y pueden requerir revisión.')
    creditReview = {
     due: { label: held ? t('Amount due after confirmation','Importe pendiente tras confirmar') : t('Amount due if applied','Importe pendiente si se aplica'), amount: formatCreditMinor(dueAfter, amount.scale, es ? 'es' : 'en'), currency: p.currency },
     message: reviewMessage,
    }
   } else if (sourceCredit) {
    creditReview = {
     due: null,
     message: sourceCredit.status === 'applied' ? t('Correcting this applied credit restores its amount to the bill from the correction date.','Corregir este crédito aplicado devuelve su importe a la factura desde la fecha de corrección.') : t('Correcting a pending credit does not change the amount due.','Corregir un crédito pendiente no cambia el importe pendiente.'),
    }
   }
   return {
    status: 'review',
    review: {
     supplierName: supplier.supplier.name,
     outstanding: p.outstanding,
     currency: p.currency,
     details,
     accountSummary,
     creditReview,
     explanation: action === 'payment' ? t('The payment reduces the outstanding amount and account balance.','El pago reduce el importe pendiente y el saldo de la cuenta.') : action === 'credit' ? t('The supplier credit does not move cash.','El crédito del proveedor no mueve efectivo.') : t('The correction preserves the original history.','La corrección conserva el historial original.'),
    },
    values: { ...draft },
   }
  }
  const body: Record<string, unknown> = Object.fromEntries(fields.map(key => [key, value(key)]))
  body.operationKey = data.operationKey
  body.expectedOutstandingMinor = value('expectedOutstandingMinor')
  body.expectedAccountBalanceMinor = value('expectedAccountBalanceMinor')
  body.expectedAccountRevision = value('expectedAccountRevision')
  body.revision = value('revision')
  const payload = { ...body, revision: Number(value('revision')), cancel: value('cancel') === '1', attested: value('attested') === '1' }
  const endpoint = action === 'create' ? base(workspaceId) : `${base(workspaceId)}/${encodeURIComponent(id ?? '')}/${action === 'payment' ? 'payments' : action === 'credit' ? 'credits' : action === 'creditCorrection' ? `credits/${encodeURIComponent(value('creditId'))}/corrections` : action === 'billCorrection' ? 'corrections' : action === 'resolveCorrectionDate' ? `revisions/${encodeURIComponent(value('targetRevision'))}/correction-date` : `payments/${encodeURIComponent(value('paymentId'))}/corrections`}`
  try {
   const response = await fetchAuthed(context, { path: endpoint, method: 'POST', csrf: data.csrf, body: JSON.stringify(payload) })
   if (!response.ok) {
    if (response.status === 401) clearSessionCookies()
    const message = response.status >= 500 ? t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') : response.status === 409 ? action === 'credit' ? t('The bill changed, or this supplier credit reference was already used. Review current values and your draft.','La factura cambió o esta referencia de crédito del proveedor ya se utilizó. Revisa los valores actuales y el borrador.') : t('The record changed or the request conflicts. Review current values and your draft.','El registro cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.','No tienes permiso para esta acción.') : t('Check the details and try again.','Revisa los datos e inténtalo de nuevo.')
    if (response.status >= 500) return unknown(message, response.status)
    return edit(message, response.status)
   }
   let result: { id?: string }
   try { result = await response.json() } catch { return unknown(t('The result is unknown. Retry the same request.','Se desconoce el resultado. Reintenta la misma solicitud.'),502) }
   if (!result.id) return unknown(t('The result is unknown. Retry the same request.','Se desconoce el resultado. Reintenta la misma solicitud.'),502)
   return { status: 'saved', id: result.id }
  } catch {
   return unknown(t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'),502)
  }
 })

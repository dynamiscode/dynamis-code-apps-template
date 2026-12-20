import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, getShellOrNull, hiddenField, parseWorkspaceParam, requireSessionRedirect } from './native-form'

export type Payable = { id: string; supplierId: string; categoryId: string; amount: string; outstanding: string; outstandingMinor: string; currency: string; effectiveOn: string; dueOn: string; documentNumber?: string; status: string; revision: number }
export type PayableList = { payables: Payable[]; canCreate: boolean; locale: string }
export type CardPurchase = { id: string; cardId: string; payableId: string; amount: string; amountMinor: string; creditableMinor: string; creditable: string; currency: string; effectiveOn: string; reference: string; reason: string; createdAt: string; corrected: boolean; hasCredits: boolean; correctionOn?: string; correctionReason?: string }
export type CardPurchaseCredit = { id: string; cardId: string; purchaseId: string; payableId: string; supplierId: string; amount: string; amountMinor: string; currency: string; effectiveOn: string; reference: string; reason: string; status: string; createdAt: string }
export type PayableDetail = { payable: Payable; payments: { id: string; accountId: string; transactionId?: string; movementId?: string; amount: string; effectiveOn: string; corrected: boolean; reason: string; createdAt: string }[]; cardPurchases: CardPurchase[]; cardCredits: CardPurchaseCredit[]; credits: { id: string; reference: string; amount: string; currency: string; effectiveOn: string; status: string; createdAt: string; corrected: boolean; correctionOn?: string; correctionReason?: string }[]; revisions: { revision: number; amount: string; effectiveOn: string; correctionOn: string | null; reason: string; createdAt: string; canceled: boolean }[]; inventoryPurchase?: boolean; canPay: boolean; canCardPurchase: boolean; canCredit: boolean; canCorrect: boolean; locale: string }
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
export const handlePayableForm = createServerOnlyFn(async (request: Request, workspace: string, id?: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true }); const list = `/workspaces/${encodeURIComponent(workspace)}/finance/payables`; const detailPath = id ? `${list}/${encodeURIComponent(id)}` : `${list}/new`; const requestQuery = new URL(request.url).searchParams; const positionAsOf = requestQuery.get('positionAsOf'); const obligationsCutoff = requestQuery.get('obligationsCutoff'); const contextQuery = new URLSearchParams(); if (positionAsOf) contextQuery.set('positionAsOf', positionAsOf); if (obligationsCutoff) contextQuery.set('obligationsCutoff', obligationsCutoff); const context = contextQuery.toString(); const path = context ? `${detailPath}?${context}` : detailPath; const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]; const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }; const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const action = value('kind'); if (!['create', 'payment', 'paymentCorrection', 'billCorrection', 'resolveCorrectionDate', 'credit', 'creditCorrection'].includes(action) || (action === 'create') !== !id) return new Response('Invalid request.', { status: 400, headers })
 const fields = action === 'create' ? ['supplierId','amount','currency','effectiveOn','dueOn','categoryId','classification','reason'] : action === 'payment' ? ['accountId','amount','currency','effectiveOn','categoryId','methodId','reason'] : action === 'credit' ? ['reference','amount','currency','effectiveOn','reason','attested'] : action === 'billCorrection' ? ['amount','currency','effectiveOn','correctionOn','dueOn','categoryId','reason','cancel'] : action === 'resolveCorrectionDate' ? ['correctionOn','reason'] : ['effectiveOn','reason']
 const labels: Record<string,string> = { reference:t('Supplier credit reference','Referencia del crédito del proveedor'), attested:t('I attest that this supplier credit is valid','Confirmo que este crédito del proveedor es válido'), supplierId:t('Supplier ID','ID de proveedor'), accountId:t('Account ID','ID de cuenta'), amount:t('Amount','Importe'), currency:t('Currency','Moneda'), effectiveOn:t('Effective date','Fecha efectiva'), correctionOn:t('Correction effective date','Fecha efectiva de la corrección'), dueOn:t('Due date','Vencimiento'), reason:t('Reason','Motivo'), categoryId:t('Expense category ID','ID de categoría de gastos'), classification:t('Classification','Clasificación'), methodId:t('Payment method ID','ID de método de pago'), cancel:t('Cancel bill (1 for yes)','Cancelar factura (1 para sí)') }
 const keys = ['csrf','kind','locale','operationKey','paymentId','creditId','revision','targetRevision','expectedOutstandingMinor','expectedAccountBalanceMinor','expectedAccountRevision', ...(action === 'paymentCorrection' ? ['accountId'] : []), ...fields]
 const hidden = () => keys.map(key => hiddenField(key,value(key))).join('')
 const requestContext = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 const buttonClass = 'min-h-11 w-fit rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
 const fieldClass = 'min-h-11 w-full min-w-0 rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
 const page = async (title: string, content: string, status = 200) => {
  const shell = await getShellOrNull(requestContext, workspaceId)
  const theme = shell?.user.theme === 'light' ? 'brand-light' : shell?.user.theme === 'dark' ? 'brand-dark' : 'brand'
  const html = `<!doctype html><html lang="${es ? 'es' : 'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="/workspaces/${workspaceId}/engagements/actions/recovery-style"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4"><h1 class="text-2xl font-semibold">${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(id ? path : list)}">${escapeHTML(t('Return','Volver'))}</a></p></main></body></html>`
  return new Response(html, { status, headers: { ...headers, 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" } })
 }
 const edit = (message: string, status: number, uncertain = false) => page(uncertain ? t('Result unknown','Resultado desconocido') : action === 'credit' ? t('Supplier credit','Crédito del proveedor') : t('Review your draft','Revisa el borrador'), `<p class="${status >= 400 ? 'rounded-md border border-destructive bg-destructive/10 px-4 py-3' : 'rounded-md border border-border-strong bg-surface px-4 py-3'}" role="alert" id="payable-error" tabindex="-1" autofocus>${escapeHTML(message)}</p><form class="grid gap-4" method="post" action="${escapeHTML(path)}">${keys.filter(key => !fields.includes(key)).map(key => hiddenField(key,value(key))).join('')}${fields.map(key => uncertain ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key] ?? key)}: ${escapeHTML(value(key))}</p>` : key === 'attested' ? `<label class="flex min-h-11 items-center gap-2 font-medium"><input class="h-5 w-5" type="checkbox" name="attested" value="1" ${value('attested') === '1' ? 'checked' : ''} required> ${escapeHTML(labels[key])}</label>` : key === 'currency' && action === 'credit' ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key])}: ${escapeHTML(value(key))}</p>` : `<label class="grid gap-1 font-medium">${escapeHTML(labels[key] ?? key)} <input class="${fieldClass}" name="${key}" ${key === 'effectiveOn' ? 'type="date"' : ''} value="${escapeHTML(value(key))}" aria-describedby="payable-error" ${action === 'credit' && key !== 'reason' ? 'required' : ''}></label>`).join('')}<button class="${buttonClass}" name="step" value="${uncertain ? 'confirm' : 'review'}">${uncertain ? t('Retry the same request','Reintentar la misma solicitud') : t('Review draft','Revisar borrador')}</button></form>`,status)
 if (value('step') === 'edit') return edit(t('Edit your draft.','Edita el borrador.'),200)
 if (value('step') === 'start' && action === 'credit') return edit(t('Enter the supplier credit details.','Introduce los datos del crédito del proveedor.'),200)
 if (action === 'credit' && value('attested') !== '1') return edit(t('Confirm the supplier credit attestation.','Confirma la declaración del crédito del proveedor.'),422)
 if (value('step') !== 'confirm' && action !== 'create') {
  let response: Response; try { response = await fetchAuthed(requestContext, { path: `${base(workspaceId)}/${encodeURIComponent(id ?? '')}`, method: 'GET' }) } catch { return edit(t('Current bill is unavailable. Your draft is retained.','La factura actual no está disponible. Se conserva el borrador.'),502) }
  if (!response.ok) return edit(t('Current bill is unavailable. Your draft is retained.','La factura actual no está disponible. Se conserva el borrador.'),response.status)
  const detail: PayableDetail = await response.json(); const p = detail.payable
  if ((action === 'payment' && !detail.canPay) || (action === 'credit' && !detail.canCredit) || (action !== 'payment' && action !== 'credit' && !detail.canCorrect)) return edit(t('You cannot perform this action.','No puedes realizar esta acción.'),403)
  if ((action === 'credit' || action === 'creditCorrection') && Number(value('revision')) !== p.revision) {
   form.set('revision', String(p.revision)); form.set('expectedOutstandingMinor', p.outstandingMinor)
   if (action === 'credit') form.set('currency', p.currency)
   return edit(t('The bill changed. Review the current values and your draft.','La factura cambió. Revisa los valores actuales y el borrador.'),409)
  }
  if (action === 'credit' && value('currency') !== p.currency) return edit(t('The bill currency changed. Return to the bill.','La moneda de la factura cambió. Vuelve a la factura.'),409)
  const sourceCredit = action === 'creditCorrection' ? detail.credits.find(item => item.id === value('creditId') && !item.corrected) : undefined
  if (action === 'creditCorrection' && !sourceCredit) return edit(t('This credit cannot be corrected.','Este crédito no se puede corregir.'),409)
  if (action === 'paymentCorrection' && !detail.payments.some(item => item.id === value('paymentId') && !item.corrected)) return edit(t('This payment cannot be corrected.','Este pago no se puede corregir.'),409)
  if (action === 'billCorrection' && Number(value('revision')) !== p.revision) return edit(t('The bill changed. Return to review current values.','La factura cambió. Vuelve a revisar los valores actuales.'),409)
  if (action === 'resolveCorrectionDate' && !detail.revisions.some(item => item.revision > 1 && String(item.revision) === value('targetRevision') && item.correctionOn === null)) return edit(t('This correction date is already resolved or unavailable.','Esta fecha de corrección ya está resuelta o no está disponible.'),409)
  let supplierResponse: Response
  try { supplierResponse = await fetchAuthed(requestContext, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/suppliers/${encodeURIComponent(p.supplierId)}`, method: 'GET' }) } catch { return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'),502) }
  if (!supplierResponse.ok) return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'), supplierResponse.status === 403 || supplierResponse.status === 404 ? 403 : supplierResponse.status)
  let supplier: { supplier: { name: string } }
  try { supplier = await supplierResponse.json() } catch { return edit(t('Supplier unavailable. Your draft is retained.','Proveedor no disponible. Se conserva el borrador.'),502) }
  form.set('expectedOutstandingMinor', p.outstandingMinor)
  let accountSummary = ''
  if (action === 'payment' || action === 'paymentCorrection') {
   const accountId = action === 'payment' ? value('accountId') : detail.payments.find(item => item.id === value('paymentId'))?.accountId
   if (!accountId) return edit(t('Account unavailable.','Cuenta no disponible.'),403)
   let accountResponse: Response
   try { accountResponse = await fetchAuthed(requestContext, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts/${encodeURIComponent(accountId)}`, method: 'GET' }) } catch { return edit(t('Account unavailable. Your draft is retained.','Cuenta no disponible. Se conserva el borrador.'),502) }
   if (!accountResponse.ok) return edit(t('Account unavailable. Your draft is retained.','Cuenta no disponible. Se conserva el borrador.'),accountResponse.status)
   const accountData: { account: { name: string; balance: string; balanceMinor: string; movementVersion: string; currency: string } } = await accountResponse.json()
   form.set('accountId', accountId); form.set('expectedAccountBalanceMinor', accountData.account.balanceMinor); form.set('expectedAccountRevision', accountData.account.movementVersion)
   accountSummary = `<p>${escapeHTML(accountData.account.name)}: ${escapeHTML(accountData.account.balance)} ${escapeHTML(accountData.account.currency)}</p>`
  }
  const details = (action === 'resolveCorrectionDate' ? `<div><dt class="font-medium">${t('Revision','Revisión')}</dt><dd>${escapeHTML(value('targetRevision'))}</dd></div>` : '') + (sourceCredit ? `<div><dt class="font-medium">${t('Original credit','Crédito original')}</dt><dd>${escapeHTML(sourceCredit.reference)} · ${escapeHTML(sourceCredit.amount)} ${escapeHTML(sourceCredit.currency)} · ${escapeHTML(sourceCredit.effectiveOn)} · ${escapeHTML(sourceCredit.status === 'pending_review' ? t('Pending review','Pendiente de revisión') : sourceCredit.status === 'applied' ? t('Applied','Aplicado') : sourceCredit.status)}</dd></div>` : '') + fields.map(key => `<div><dt class="font-medium">${escapeHTML(labels[key] ?? key)}</dt><dd>${escapeHTML(key === 'attested' ? t('Confirmed','Confirmada') : value(key) || '—')}</dd></div>`).join('')
  let creditReview = ''
  if (action === 'credit') {
   const amount = creditAmountMinor(value('amount'), p.amount, es ? 'es' : 'en')
   if (!amount || amount.minor <= 0n || !value('reference').trim() || !value('effectiveOn')) return edit(t('Enter a valid reference, amount and effective date.','Introduce una referencia, un importe y una fecha efectiva válidos.'),422)
   const due = BigInt(p.outstandingMinor)
   const excess = amount.minor > due
   const inventory = detail.inventoryPurchase === true
   const held = excess || inventory
   const dueAfter = held ? due : due - amount.minor
   const reviewMessage = inventory ? t('Pending review: credits for inventory purchases are held for review without reducing the amount due.','Pendiente de revisión: los créditos por compras de inventario quedan pendientes de revisión sin reducir el importe pendiente.') : excess ? t('Pending review: this credit exceeds the amount due and will not reduce it.','Pendiente de revisión: este crédito supera el importe pendiente y no lo reducirá.') : t('Historical balances are checked on confirmation and may require review.','Los saldos históricos se comprueban al confirmar y pueden requerir revisión.')
   creditReview = `<p>${t(held ? 'Amount due after confirmation' : 'Amount due if applied', held ? 'Importe pendiente tras confirmar' : 'Importe pendiente si se aplica')}: ${formatCreditMinor(dueAfter, amount.scale, es ? 'es' : 'en')} ${escapeHTML(p.currency)}.</p><p>${reviewMessage}</p>`
  } else if (sourceCredit) {
   creditReview = `<p>${sourceCredit.status === 'applied' ? t('Correcting this applied credit restores its amount to the bill from the correction date.','Corregir este crédito aplicado devuelve su importe a la factura desde la fecha de corrección.') : t('Correcting a pending credit does not change the amount due.','Corregir un crédito pendiente no cambia el importe pendiente.')}</p>`
  }
  return page(t('Review before confirming','Revisa antes de confirmar'), `<p>${t('Supplier','Proveedor')}: ${escapeHTML(supplier.supplier.name)}. ${t('Current amount due','Importe pendiente actual')}: ${escapeHTML(p.outstanding)} ${escapeHTML(p.currency)}.</p><dl class="grid gap-3 break-words">${details}</dl>${accountSummary}${creditReview}<p>${action === 'payment' ? t('The payment reduces the outstanding amount and account balance.','El pago reduce el importe pendiente y el saldo de la cuenta.') : action === 'credit' ? t('The supplier credit does not move cash.','El crédito del proveedor no mueve efectivo.') : t('The correction preserves the original history.','La corrección conserva el historial original.')}</p><form class="flex flex-wrap gap-3" method="post" action="${escapeHTML(path)}">${hidden()}<button class="${buttonClass}" name="step" value="confirm">${t('Confirm','Confirmar')}</button><button class="min-h-11 rounded-md border border-border-strong bg-surface px-4 py-2 font-medium focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="step" value="edit">${t('Edit draft','Editar borrador')}</button></form>`)
 }
 const body = Object.fromEntries(fields.map(key => [key,value(key)])); body.operationKey = value('operationKey'); body.expectedOutstandingMinor = value('expectedOutstandingMinor'); body.expectedAccountBalanceMinor = value('expectedAccountBalanceMinor'); body.expectedAccountRevision = value('expectedAccountRevision'); body.revision = value('revision')
 const payload = { ...body, revision: Number(value('revision')), cancel: value('cancel') === '1', attested: value('attested') === '1' }
 const endpoint = action === 'create' ? base(workspaceId) : `${base(workspaceId)}/${encodeURIComponent(id ?? '')}/${action === 'payment' ? 'payments' : action === 'credit' ? 'credits' : action === 'creditCorrection' ? `credits/${encodeURIComponent(value('creditId'))}/corrections` : action === 'billCorrection' ? 'corrections' : action === 'resolveCorrectionDate' ? `revisions/${encodeURIComponent(value('targetRevision'))}/correction-date` : `payments/${encodeURIComponent(value('paymentId'))}/corrections`}`
 try {
  const response = await fetchAuthed(requestContext, { path: endpoint, method: 'POST', csrf, body: JSON.stringify(payload) })
  if (!response.ok) return edit(response.status >= 500 ? t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') : response.status === 409 ? action === 'credit' ? t('The bill changed, or this supplier credit reference was already used. Review current values and your draft.','La factura cambió o esta referencia de crédito del proveedor ya se utilizó. Revisa los valores actuales y el borrador.') : t('The record changed or the request conflicts. Review current values and your draft.','El registro cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.','No tienes permiso para esta acción.') : t('Check the details and try again.','Revisa los datos e inténtalo de nuevo.'),response.status,response.status >= 500)
  const result: { id: string } = await response.json(); if (!result.id) return edit(t('The result is unknown. Retry the same request.','Se desconoce el resultado. Reintenta la misma solicitud.'),502,true)
  return new Response(null,{status:303,headers:{...headers,Location:`${list}/${encodeURIComponent(result.id)}?saved=1${context ? `&${context}` : ''}`}})
 } catch { return edit(t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'),502,true) }
})

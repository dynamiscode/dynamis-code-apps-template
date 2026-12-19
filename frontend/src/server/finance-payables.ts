import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type Payable = { id: string; supplierId: string; categoryId: string; amount: string; outstanding: string; outstandingMinor: string; currency: string; effectiveOn: string; dueOn: string; status: string; revision: number }
export type PayableList = { payables: Payable[]; canCreate: boolean; locale: string }
export type PayableDetail = { payable: Payable; payments: { id: string; accountId: string; amount: string; effectiveOn: string; corrected: boolean; reason: string; createdAt: string }[]; revisions: { revision: number; effectiveOn: string; correctionOn: string | null; reason: string; createdAt: string; canceled: boolean }[]; canPay: boolean; canCorrect: boolean; locale: string }
const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/payables`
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
 const workspaceId = parseWorkspaceParam(workspace, { safe: true }); const list = `/workspaces/${encodeURIComponent(workspace)}/finance/payables`; const detailPath = id ? `${list}/${encodeURIComponent(id)}` : `${list}/new`; const positionAsOf = new URL(request.url).searchParams.get('positionAsOf'); const path = positionAsOf ? `${detailPath}?positionAsOf=${encodeURIComponent(positionAsOf)}` : detailPath; const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]; const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }; const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const action = value('kind'); if (!['create', 'payment', 'paymentCorrection', 'billCorrection', 'resolveCorrectionDate'].includes(action) || (action === 'create') !== !id) return new Response('Invalid request.', { status: 400, headers })
 const fields = action === 'create' ? ['supplierId','amount','currency','effectiveOn','dueOn','categoryId','reason'] : action === 'payment' ? ['accountId','amount','currency','effectiveOn','categoryId','methodId','reason'] : action === 'billCorrection' ? ['amount','currency','effectiveOn','correctionOn','dueOn','categoryId','reason','cancel'] : action === 'resolveCorrectionDate' ? ['correctionOn','reason'] : ['effectiveOn','reason']
 const labels: Record<string,string> = { supplierId:t('Supplier ID','ID de proveedor'), accountId:t('Account ID','ID de cuenta'), amount:t('Amount','Importe'), currency:t('Currency','Moneda'), effectiveOn:t('Bill effective date','Fecha efectiva de la factura'), correctionOn:t('Correction effective date','Fecha efectiva de la corrección'), dueOn:t('Due date','Vencimiento'), reason:t('Reason','Motivo'), categoryId:t('Expense category ID','ID de categoría de gastos'), methodId:t('Payment method ID','ID de método de pago'), cancel:t('Cancel bill (1 for yes)','Cancelar factura (1 para sí)') }
 const keys = ['csrf','kind','locale','operationKey','paymentId','revision','targetRevision','expectedOutstandingMinor','expectedAccountBalanceMinor','expectedAccountRevision', ...(action === 'paymentCorrection' ? ['accountId'] : []), ...fields]
 const hidden = () => keys.map(key => hiddenField(key,value(key))).join('')
 const page = (title: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: escapeHTML(id ? path : list), label: t('Return','Volver') }, status, headers, viewport: 'width=device-width,initial-scale=1' })
 const edit = (message: string, status: number, uncertain = false) => page(uncertain ? t('Result unknown','Resultado desconocido') : t('Review your draft','Revisa el borrador'), `<p role="alert" id="payable-error">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(path)}">${keys.filter(key => !fields.includes(key)).map(key => hiddenField(key,value(key))).join('')}${fields.map(key => uncertain ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key] ?? key)}: ${escapeHTML(value(key))}</p>` : `<p><label>${escapeHTML(labels[key] ?? key)} <input name="${key}" value="${escapeHTML(value(key))}" aria-describedby="payable-error"></label></p>`).join('')}<button name="step" value="${uncertain ? 'confirm' : 'review'}">${uncertain ? t('Retry the same request','Reintentar la misma solicitud') : t('Review draft','Revisar borrador')}</button></form>`,status)
 const requestContext = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 if (value('step') === 'edit') return edit(t('Edit your draft.','Edita el borrador.'),200)
 if (value('step') !== 'confirm' && action !== 'create') {
  let response: Response; try { response = await fetchAuthed(requestContext, { path: `${base(workspaceId)}/${encodeURIComponent(id ?? '')}`, method: 'GET' }) } catch { return edit(t('Current bill is unavailable. Your draft is retained.','La factura actual no está disponible. Se conserva el borrador.'),502) }
  if (!response.ok) return edit(t('Current bill is unavailable. Your draft is retained.','La factura actual no está disponible. Se conserva el borrador.'),response.status)
  const detail: PayableDetail = await response.json(); const p = detail.payable
  if ((action === 'payment' && !detail.canPay) || (action !== 'payment' && !detail.canCorrect)) return edit(t('You cannot perform this action.','No puedes realizar esta acción.'),403)
  if (action === 'paymentCorrection' && !detail.payments.some(item => item.id === value('paymentId') && !item.corrected)) return edit(t('This payment cannot be corrected.','Este pago no se puede corregir.'),409)
  if (action === 'billCorrection' && Number(value('revision')) !== p.revision) return edit(t('The bill changed. Return to review current values.','La factura cambió. Vuelve a revisar los valores actuales.'),409)
  if (action === 'resolveCorrectionDate' && !detail.revisions.some(item => item.revision > 1 && String(item.revision) === value('targetRevision') && item.correctionOn === null)) return edit(t('This correction date is already resolved or unavailable.','Esta fecha de corrección ya está resuelta o no está disponible.'),409)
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
  const details = (action === 'resolveCorrectionDate' ? `<dt>${t('Revision','Revisión')}</dt><dd>${escapeHTML(value('targetRevision'))}</dd>` : '') + fields.map(key => `<dt>${escapeHTML(labels[key] ?? key)}</dt><dd>${escapeHTML(value(key) || '—')}</dd>`).join('') + accountSummary
  return page(t('Review before confirming','Revisa antes de confirmar'), `<p>${t('Supplier','Proveedor')}: ${escapeHTML(p.supplierId)}. ${t('Current amount due','Importe pendiente actual')}: ${escapeHTML(p.outstanding)} ${escapeHTML(p.currency)}.</p><dl>${details}</dl><p>${action === 'payment' ? t('The payment reduces the outstanding amount and account balance.','El pago reduce el importe pendiente y el saldo de la cuenta.') : t('The correction preserves the original history.','La corrección conserva el historial original.')}</p><form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Confirm','Confirmar')}</button><button name="step" value="edit">${t('Edit draft','Editar borrador')}</button></form>`)
 }
 const body = Object.fromEntries(fields.map(key => [key,value(key)])); body.operationKey = value('operationKey'); body.expectedOutstandingMinor = value('expectedOutstandingMinor'); body.expectedAccountBalanceMinor = value('expectedAccountBalanceMinor'); body.expectedAccountRevision = value('expectedAccountRevision'); body.revision = value('revision')
 const payload = { ...body, revision: Number(value('revision')), cancel: value('cancel') === '1' }
 const endpoint = action === 'create' ? base(workspaceId) : `${base(workspaceId)}/${encodeURIComponent(id ?? '')}/${action === 'payment' ? 'payments' : action === 'billCorrection' ? 'corrections' : action === 'resolveCorrectionDate' ? `revisions/${encodeURIComponent(value('targetRevision'))}/correction-date` : `payments/${encodeURIComponent(value('paymentId'))}/corrections`}`
 try {
  const response = await fetchAuthed(requestContext, { path: endpoint, method: 'POST', csrf, body: JSON.stringify(payload) })
  if (!response.ok) return edit(response.status >= 500 ? t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') : response.status === 409 ? t('The record changed or the request conflicts. Review current values and your draft.','El registro cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.','No tienes permiso para esta acción.') : t('Check the details and try again.','Revisa los datos e inténtalo de nuevo.'),response.status,response.status >= 500)
  const result: { id: string } = await response.json(); if (!result.id) return edit(t('The result is unknown. Retry the same request.','Se desconoce el resultado. Reintenta la misma solicitud.'),502,true)
  return new Response(null,{status:303,headers:{...headers,Location:`${list}/${encodeURIComponent(result.id)}?saved=1${positionAsOf ? `&positionAsOf=${encodeURIComponent(positionAsOf)}` : ''}`}})
 } catch { return edit(t('The result is unknown. Retry the same request to avoid duplication.','Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'),502,true) }
})

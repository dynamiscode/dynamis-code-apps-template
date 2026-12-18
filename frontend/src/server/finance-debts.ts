import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type Debt = { id: number; counterparty: string; clientId: number | null; supplierId: string | null; direction: string; principal: string; outstanding: string; outstandingMinor: string; currency: string; startOn: string; movementId: string | null; revision: number }
export type PrincipalMovement = { movementId: string; accountId: string; amount: string; currency: string; effectiveOn: string; direction: string }
export type DebtList = { debts: Debt[]; movements: PrincipalMovement[]; canRead: boolean; canCreate: boolean; locale: string }
export type DebtDetail = { debt: Debt; history: { id: number; movementId: string; amount: string; effectiveOn: string; reversed: boolean }[]; movements: PrincipalMovement[]; canRepay: boolean; locale: string }
const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/debts`
export const loadDebts = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; movements?: boolean }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<DebtList>(context, { path: `${base(data.workspaceId)}${data.movements ? '?movements=1' : ''}`, deniedStatuses: [403], errorMessage: 'Unable to load debts' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadDebt = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; id: string }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<DebtDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load debt' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const handleDebtForm = createServerOnlyFn(async (request: Request, workspace: string, id?: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true }); const list = `/workspaces/${encodeURIComponent(workspace)}/finance/debts`; const path = id ? `${list}/${encodeURIComponent(id)}` : `${list}/new`; const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]; const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (key: string) => { const v = form.get(key); return typeof v === 'string' ? v : '' }; const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const keys = id ? ['movementId','amount','revision'] : ['counterparty','clientId','supplierId','direction','principal','currency','startOn','reason','movementId']
 const labels: Record<string,string> = { counterparty:t('Counterparty name','Nombre de la contraparte'), clientId:t('Client ID','ID de cliente'), supplierId:t('Supplier ID','ID de proveedor'), direction:t('Direction','Dirección'), principal:t('Original principal','Principal original'), currency:t('Currency','Moneda'), startOn:t('Start date','Fecha de inicio'), reason:t('Reason for backdating','Motivo para fecha anterior'), movementId:t('Money movement ID','ID del movimiento'), amount:t('Principal repayment','Pago del principal'), revision:t('Revision','Revisión') }
 let revision=value('revision'); let current=''
 const hidden = () => ['csrf','locale','operationKey',...keys].map(key => hiddenField(key,key==='revision'?revision:value(key))).join('')
 const draft = (unknown: boolean) => keys.filter(key => key !== 'revision').map(key => unknown ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key])}: ${escapeHTML(value(key))}</p>` : `<label for="debt-${key}">${escapeHTML(labels[key])}</label><input id="debt-${key}" name="${key}" value="${escapeHTML(value(key))}" aria-describedby="debt-error">`).join('')
 const retry = (status: number, message: string, unknown = false) => retryPage({ lang: es ? 'es' : 'en', title: unknown ? t('Result unknown','Resultado desconocido') : t('Debt not saved','Deuda no guardada'), content: `<p id="debt-error" role="alert">${escapeHTML(message)}</p>${current}<form method="post" action="${escapeHTML(path)}">${['csrf','locale','operationKey'].map(key => hiddenField(key,value(key))).join('')}${hiddenField('revision',revision)}${draft(unknown)}${unknown ? '<p>' + escapeHTML(t('Use the same operation to retry; do not create a new one.','Usa la misma operación para reintentar; no crees otra.')) + '</p>' : ''}<button type="submit" name="action" value="${id && !unknown ? 'review' : 'save'}">${escapeHTML(id && !unknown ? t('Review repayment','Revisar pago') : t('Retry','Reintentar'))}</button></form>`, backLink:{href:escapeHTML(id ? path : list),label:t('Return and review','Volver y revisar')}, status, headers })
 const body = { counterparty:value('counterparty'), clientId:value('clientId'), supplierId:value('supplierId'), direction:value('direction'), principal:value('principal'), currency:value('currency'), startOn:value('startOn'), reason:value('reason'), movementId:value('movementId'), amount:value('amount'), revision:Number(value('revision')), operationKey:value('operationKey') }
 const reviewing = !!id && value('action') === 'review'
 try {
  const target = id ? `${base(workspaceId)}/${encodeURIComponent(id)}/${reviewing ? 'review' : 'repayments'}` : base(workspaceId)
  const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path:target, method:'POST', csrf, body:JSON.stringify(body) })
  if (!response.ok) {
   if (response.status===409 && id) {
    const latest=await fetchAuthed({session,origin:request.headers.get('origin')??undefined},{path:`${base(workspaceId)}/${encodeURIComponent(id)}`,method:'GET'})
    if(latest.ok){const data:DebtDetail=await latest.json(); revision=String(data.debt.revision); current=`<p>${t('Current principal outstanding','Principal pendiente actual')}: ${escapeHTML(data.debt.outstanding)} ${escapeHTML(data.debt.currency)}</p>`}
   }
   return retry(response.status, response.status === 409 ? t('The debt or movement changed. Review current records and your draft before trying again.','La deuda o el movimiento cambió. Revisa los datos actuales y tu borrador antes de reintentar.') : response.status === 403 ? t('You cannot access this debt or its related records.','No tienes acceso a esta deuda o sus registros relacionados.') : response.status === 422 ? t('Check the counterparty, movement, amount, currency and dates.','Revisa la contraparte, el movimiento, el importe, la moneda y las fechas.') : response.status >= 500 ? t('The result is unknown. Retry with the same operation or check the record first.','Se desconoce el resultado. Reintenta con la misma operación o revisa el registro primero.') : t('The request could not be completed.','No se pudo completar la solicitud.'), response.status >= 500 && !reviewing)
  }
  if (reviewing) {
   const review: { outstanding: string; amount: string; remaining: string; currency: string; movement: Pick<PrincipalMovement, 'movementId' | 'effectiveOn'> } = await response.json()
   return retryPage({ lang:es?'es':'en', title:t('Review principal repayment','Revisar pago del principal'), content:`<dl><dt>${t('Principal outstanding before repayment on this date','Principal pendiente antes del pago en esta fecha')}</dt><dd>${escapeHTML(review.outstanding)} ${escapeHTML(review.currency)}</dd><dt>${t('Principal repayment','Pago del principal')}</dt><dd>${escapeHTML(review.amount)} ${escapeHTML(review.currency)}</dd><dt>${t('Principal outstanding after repayment on this date','Principal pendiente después del pago en esta fecha')}</dt><dd>${escapeHTML(review.remaining)} ${escapeHTML(review.currency)}</dd><dt>${t('Money movement and effective date','Movimiento de dinero y fecha efectiva')}</dt><dd>${escapeHTML(review.movement.movementId)} · ${escapeHTML(review.movement.effectiveOn)}</dd></dl><p>${t('Interest and fees are recorded separately.','Los intereses y cargos se registran por separado.')}</p><form method="post" action="${escapeHTML(path)}">${hidden()}<button type="submit" name="action" value="save">${t('Confirm repayment','Confirmar pago')}</button></form>`,backLink:{href:escapeHTML(path),label:t('Return to debt','Volver a la deuda')},status:200,headers })
  }
  const result: { id: number } = await response.json(); return new Response(null, { status:303, headers:{ ...headers, Location:`${list}/${encodeURIComponent(String(result.id))}?saved=1` } })
 } catch { return retry(502,reviewing ? t('The review is unavailable. Keep your draft and try again.','La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.') : t('The result is unknown. Retry with the same operation or check the record first.','Se desconoce el resultado. Reintenta con la misma operación o revisa el registro primero.'),!reviewing) }
})

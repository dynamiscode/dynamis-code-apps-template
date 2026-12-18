import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import { receiptPath, type ReceiptContext } from './finance-receipts'

export type Receivable = { id: string; clientId: number; engagementId: number | null; amount: string; currency: string; issueOn: string; dueOn: string; status: string; asOf: string; revision: number }
type List = { receivables: Receivable[]; canRead: boolean; canCreate: boolean; locale: string; page: number; hasNext: boolean }
type Detail = { receivable: Receivable; history: { revision: number; amountMinor: string; currency: string; issueOn: string; dueOn: string; reason: string; canceled: boolean; createdAt: string }[]; canUpdate: boolean; locale: string }
const base = (id: number) => `/_internal/ui/v1/workspaces/${id}/finance/receivables`
export const loadReceivables = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; asOf: string; page: number; clientId?: string; engagementId?: string; status?: string }) => input).handler(async ({ data, context }) => {
 const query = new URLSearchParams({ asOf: data.asOf, page: String(data.page) })
 if (data.clientId) query.set('clientId', data.clientId)
 if (data.engagementId) query.set('engagementId', data.engagementId)
 if (data.status) query.set('status', data.status)
 const result = await loadAuthedGet<List>(context, { path: `${base(data.workspaceId)}?${query}`, deniedStatuses: [403], errorMessage: 'Unable to load receivables' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadReceivable = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; id: string; asOf: string; receiptMode: string; accountPage: number; accountId: string }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<Detail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}?${new URLSearchParams({asOf: data.asOf})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load receivable' }, { onUnauthorized: () => clearSessionCookies() })
 if (result.status !== 'ok') return result
 const receipts = await loadAuthedGet<ReceiptContext>(context, { path: `${receiptPath(data.workspaceId, data.id)}?${new URLSearchParams({asOf:data.receiptMode ? '' : data.asOf,accountId:data.accountId})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load receipts' }, { onUnauthorized: () => clearSessionCookies() })
 const accounts = data.receiptMode === 'select' ? await loadAuthedGet<{accounts:{id:string;name:string;currency:string}[];hasNext:boolean}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts?page=${data.accountPage}`,deniedStatuses:[403],errorMessage:'Unable to load accounts'}, {onUnauthorized:()=>clearSessionCookies()}) : null
 const methods = data.receiptMode === 'record' ? await loadAuthedGet<{methods:{id:string;name:string;enabled:boolean}[]}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/payment-methods`,deniedStatuses:[403],errorMessage:'Unable to load payment methods'}, {onUnauthorized:()=>clearSessionCookies()}) : null
 return { status: 'ok' as const, data: result.data, receipts: receipts.status === 'ok' ? receipts.data : null, accounts:accounts?.status === 'ok' ? accounts.data : null, methods:methods?.status === 'ok' ? methods.data.methods : null, csrf: context.csrfCookie, operationKey: crypto.randomUUID() }
})
export const handleReceivableForm = createServerOnlyFn(async (request: Request, workspace: string, id?: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true }); const list = `/workspaces/${encodeURIComponent(workspace)}/finance/receivables`; const path = id ? `${list}/${encodeURIComponent(id)}` : `${list}/new`; const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]; const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', {status:403,headers})
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', {status:400,headers}) }
 const value = (key: string) => { const v = form.get(key); return typeof v === 'string' ? v : '' }; const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', {status:403,headers})
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const context = new URLSearchParams(); for (const key of ['asOf','page','clientId','engagementId','status']) if (value(key === 'clientId' ? 'returnClientId' : key === 'engagementId' ? 'returnEngagementId' : key === 'status' ? 'returnStatus' : key)) context.set(key, value(key === 'clientId' ? 'returnClientId' : key === 'engagementId' ? 'returnEngagementId' : key === 'status' ? 'returnStatus' : key))
 const body = { clientId: Number(value('clientId')), engagementId: value('engagementId') ? Number(value('engagementId')) : null, amount: value('amount'), currency: value('currency'), issueOn: value('issueOn'), dueOn: value('dueOn'), reason: value('reason'), cancel: value('cancel') === '1', revision: Number(value('revision')), operationKey: value('operationKey') }
 const labels: Record<string,string> = {clientId:t('Client ID','ID de cliente'),engagementId:t('Engagement ID','ID de gestión'),amount:t('Amount','Importe'),currency:t('Currency','Moneda'),issueOn:t('Issue date','Fecha de emisión'),dueOn:t('Due date','Vencimiento'),reason:t('Reason','Motivo'),cancel:t('Cancel receivable','Cancelar cuenta por cobrar')}
 const retry = (status: number, message: string, uncertain = false) => {
  const fields = ['clientId','engagementId','amount','currency','issueOn','dueOn','reason'].map(key => uncertain ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key] ?? key)}: ${escapeHTML(value(key))}</p>` : `<label>${escapeHTML(labels[key] ?? key)} <input name="${key}" value="${escapeHTML(value(key))}" aria-describedby="receivable-error"></label>`).join('')
  const hidden = ['csrf','operationKey','locale','revision','cancel','asOf','page','returnClientId','returnEngagementId','returnStatus',...(id && !uncertain ? ['review'] : [])].map(key => hiddenField(key,key === 'review' ? '1' : value(key))).join('')
  return retryPage({ lang:es?'es':'en', title:uncertain ? t('Save result unknown','Resultado del guardado desconocido') : t('Receivable not saved','Cuenta por cobrar no guardada'), content:`<p id="receivable-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(path)}">${hidden}${fields}<button type="submit">${uncertain ? t('Retry save','Reintentar guardado') : id ? t('Review correction','Revisar corrección') : t('Save receivable','Guardar cuenta por cobrar')}</button></form>`, backLink:{href:escapeHTML(`${list}?${context}`),label:t('Back to receivables','Volver a cuentas por cobrar')},status,headers })
 }
 if (id && value('review') === '1') {
  const keys = ['csrf','operationKey','locale','revision','amount','currency','issueOn','dueOn','reason','cancel','asOf','page','returnClientId','returnEngagementId','returnStatus']
  const hidden = keys.map(key => hiddenField(key,value(key))).join('')
  const details = ['amount','currency','issueOn','dueOn','reason','cancel'].map(key => `<dt>${escapeHTML(labels[key] ?? key)}</dt><dd>${escapeHTML(key === 'cancel' ? (value(key) === '1' ? t('Yes','Sí') : t('No','No')) : value(key) || '—')}</dd>`).join('')
  let current: Response
  try { current = await fetchAuthed({session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined}, {path:`${base(workspaceId)}/${encodeURIComponent(id)}`,method:'GET'}) } catch { return retry(502,t('The current receivable is unavailable. Keep your draft and try again.','La cuenta por cobrar actual no está disponible. Conserva el borrador e inténtalo de nuevo.')) }
  if (!current.ok) return retry(current.status,t('The current receivable is unavailable. Keep your draft and try again.','La cuenta por cobrar actual no está disponible. Conserva el borrador e inténtalo de nuevo.'))
  const data: Detail = await current.json(); const existing = data.receivable
  if (existing.revision !== Number(value('revision'))) return retry(409,t('This receivable changed. Keep your draft and review the current values before retrying.','La cuenta por cobrar cambió. Conserva el borrador y revisa los valores actuales antes de reintentar.'))
  const statuses: Record<string,string> = {open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),canceled:t('Canceled','Cancelada')}
  const original = `<dt>${labels.amount}</dt><dd>${escapeHTML(existing.amount)} ${escapeHTML(existing.currency)}</dd><dt>${labels.issueOn}</dt><dd>${escapeHTML(existing.issueOn)}</dd><dt>${labels.dueOn}</dt><dd>${escapeHTML(existing.dueOn || t('No due date','Sin vencimiento'))}</dd><dt>${t('Status','Estado')}</dt><dd>${escapeHTML(statuses[existing.status] ?? existing.status)}</dd>`
  return retryPage({lang:es?'es':'en',title:t('Review correction','Revisar corrección'),content:`<h2>${t('Current receivable','Cuenta por cobrar actual')}</h2><dl>${original}</dl><h2>${t('Proposed correction','Corrección propuesta')}</h2><dl>${details}</dl><p>${t('This change preserves the prior revision.','Este cambio conserva la revisión anterior.')}</p><form method="post" action="${escapeHTML(path)}">${hidden}<button type="submit">${t('Confirm correction','Confirmar corrección')}</button></form>`,backLink:{href:escapeHTML(path),label:t('Return to receivable','Volver a la cuenta por cobrar')},status:200,headers})
 }
 try {
  const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path: id ? `${base(workspaceId)}/${encodeURIComponent(id)}` : base(workspaceId), method:'POST', csrf, body:JSON.stringify(body) })
  if (!response.ok) return retry(response.status, response.status >= 500 ? t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.') : response.status === 409 ? t('This receivable changed. Review the current record before retrying.','La cuenta por cobrar cambió. Revisa el registro actual antes de reintentar.') : response.status === 403 ? t('You do not have permission to save this receivable.','No tienes permiso para guardar esta cuenta por cobrar.') : response.status === 422 ? t('Check the client, engagement, amount, currency and dates.','Revisa el cliente, la gestión, el importe, la moneda y las fechas.') : t('The receivable could not be saved. Keep your draft and try again.','No se pudo guardar la cuenta por cobrar. Conserva el borrador e inténtalo de nuevo.'), response.status >= 500)
  const result: {id:string} = await response.json(); context.set('saved','1'); return new Response(null,{status:303,headers:{...headers,Location:`${list}/${encodeURIComponent(result.id)}?${context}`}})
 } catch { return retry(502,t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'), true) }
})

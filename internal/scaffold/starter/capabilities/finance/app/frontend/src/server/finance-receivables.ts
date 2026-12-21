import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, getShellOrNull, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import { receiptPath, type ReceiptContext } from './finance-receipts'
import { providerPath, type ProviderCollections } from './finance-provider-collections'
import type { ReceivableReminderView } from './receivable-reminders'

export type Receivable = { id: string; clientId: number; engagementId: number | null; amount: string; currency: string; issueOn: string; dueOn: string; status: string; asOf: string; revision: number }
type List = { receivables: Receivable[]; canRead: boolean; canCreate: boolean; locale: string; page: number; hasNext: boolean }
type Detail = { receivable: Receivable; history: { revision: number; amountMinor: string; currency: string; issueOn: string; dueOn: string; correctionOn: string | null; reason: string; canceled: boolean; createdAt: string }[]; canUpdate: boolean; locale: string; reminder: ReceivableReminderView | null }
export type CollectionSchedule = { expectedOn: string; revision: number; history: { expectedOn: string; revision: number; createdAt: string }[]; canUpdate: boolean }
const collectionPath = (workspace: number, id: string) => `${base(workspace)}/${encodeURIComponent(id)}/collection`
const base = (id: number) => `/_internal/ui/v1/workspaces/${id}/finance/receivables`
export const loadReceivables = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; asOf: string; page: number; clientId?: string; engagementId?: string; status?: string }) => input).handler(async ({ data, context }) => {
 const query = new URLSearchParams({ asOf: data.asOf, page: String(data.page) })
 if (data.clientId) query.set('clientId', data.clientId)
 if (data.engagementId) query.set('engagementId', data.engagementId)
 if (data.status) query.set('status', data.status)
 const result = await loadAuthedGet<List>(context, { path: `${base(data.workspaceId)}?${query}`, deniedStatuses: [403], errorMessage: 'Unable to load receivables' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadReceivable = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; id: string; asOf: string; receiptMode: string; providerMode: string; accountPage: number; accountId: string; collectionAfter: string; reviewId: string }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<Detail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}?${new URLSearchParams({asOf: data.asOf})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load receivable' }, { onUnauthorized: () => clearSessionCookies() })
 if (result.status !== 'ok') return result
 const receipts = await loadAuthedGet<ReceiptContext>(context, { path: `${receiptPath(data.workspaceId, data.id)}?${new URLSearchParams({asOf:data.receiptMode ? '' : data.asOf,accountId:data.accountId})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load receipts' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const collection = await loadAuthedGet<CollectionSchedule>(context, { path: collectionPath(data.workspaceId, data.id), deniedStatuses: [403,404], errorMessage: 'Unable to load collection schedule' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const providerHistory = await loadAuthedGet<ProviderCollections>(context, { path: `${providerPath(data.workspaceId, data.id)}?${new URLSearchParams({after:data.collectionAfter})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load provider collections' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const providerPending = await loadAuthedGet<ProviderCollections>(context, { path: providerPath(data.workspaceId), deniedStatuses: [403,404], errorMessage: 'Unable to load unsettled collections' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const providerCategories = await loadAuthedGet<{categories:{id:string;name:string;archived:boolean}[]}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`,deniedStatuses:[403,404],errorMessage:'Unable to load expense categories'}, {onUnauthorized:()=>clearSessionCookies()}).catch(()=>null)
 const stripe = await loadAuthedGet<{canRead:boolean;canManage:boolean}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/stripe?page=1`,deniedStatuses:[403,404],errorMessage:'Unable to load Stripe settings'}, {onUnauthorized:()=>clearSessionCookies()}).catch(()=>null)
 const providerReview = data.reviewId ? await loadAuthedGet<{status:'matched'|'unmatched'|'not-applicable';providerStatus?:string;reconciliationStatus?:string}>(context,{path:`${providerPath(data.workspaceId)}/${encodeURIComponent(data.reviewId)}/review`,deniedStatuses:[403,404],errorMessage:'Unable to load provider review'}, {onUnauthorized:()=>clearSessionCookies()}).catch(()=>null) : null
 if (providerHistory?.status === 'signed-out' || providerPending?.status === 'signed-out' || providerCategories?.status === 'signed-out' || stripe?.status === 'signed-out' || providerReview?.status === 'signed-out') return { status: 'signed-out' as const }
 if (collection?.status === 'signed-out') return collection
 if (receipts?.status === 'signed-out') return receipts
 const accounts = data.receiptMode === 'select' || data.providerMode === 'accounts' ? await loadAuthedGet<{accounts:{id:string;name:string;currency:string}[];hasNext:boolean}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts?page=${data.accountPage}`,deniedStatuses:[403],errorMessage:'Unable to load accounts'}, {onUnauthorized:()=>clearSessionCookies()}) : null
 const methods = data.receiptMode === 'record' ? await loadAuthedGet<{methods:{id:string;name:string;enabled:boolean}[]}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/payment-methods`,deniedStatuses:[403],errorMessage:'Unable to load payment methods'}, {onUnauthorized:()=>clearSessionCookies()}) : null
 return { status: 'ok' as const, data: result.data, collection: collection?.status === 'ok' ? collection.data : null, providerHistory: providerHistory?.status === 'ok' ? providerHistory.data : null, providerPending: providerPending?.status === 'ok' ? providerPending.data : null, providerCategories: providerCategories?.status === 'ok' ? providerCategories.data.categories : null, canReadStripe:stripe?.status === 'ok' && stripe.data.canManage, providerReview:providerReview?.status === 'ok' ? providerReview.data : null, receipts: receipts?.status === 'ok' ? receipts.data : null, accounts:accounts?.status === 'ok' ? accounts.data : null, methods:methods?.status === 'ok' ? methods.data.methods : null, csrf: context.csrfCookie, operationKey: crypto.randomUUID() }
})
export const handleCollectionForm = createServerOnlyFn(async (request: Request, workspace: string, id: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true })
 const pathname = `/workspaces/${encodeURIComponent(workspace)}/finance/receivables/${encodeURIComponent(id)}`
 const context = new URLSearchParams()
 const search = new URL(request.url).searchParams
 for (const key of ['asOf','clientId','engagementId','status','page','positionAsOf','collectionAfter']) { const entry = search.get(key); if (entry) context.set(key, entry) }
 const path = `${pathname}${context.size ? `?${context}` : ''}`
 const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]
 const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }
 const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const auth = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 const retry = async (status: number, message: string, options: { uncertain?: boolean; current?: CollectionSchedule; editable?: boolean } = {}) => {
  const current = options.current
  const editable = options.editable !== false
  const key = options.uncertain ? value('operationKey') : crypto.randomUUID()
  const revision = current ? String(current.revision) : value('revision')
  const latest = current ? `<p id="collection-latest">${t('Latest expected date','Última fecha prevista')}: ${escapeHTML(current.expectedOn || t('Not set','Sin fecha'))}</p>` : ''
  const date = options.uncertain || !editable ? `${options.uncertain ? hiddenField('expectedOn',value('expectedOn')) : ''}<p id="collection-draft">${t('Your proposed date','Tu fecha propuesta')}: ${escapeHTML(value('expectedOn'))}</p>` : `<label class="grid gap-1 font-medium" for="expectedOn">${t('Expected collection date','Fecha prevista de cobro')}<input class="min-h-11 w-full min-w-0 rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" id="expectedOn" name="expectedOn" type="date" required autofocus value="${escapeHTML(value('expectedOn'))}" aria-describedby="collection-error${current ? ' collection-latest' : ''}"></label>`
  const fields = ['csrf','locale'].map(name => hiddenField(name,value(name))).join('') + hiddenField('collectionAction','update') + hiddenField('operationKey',key) + hiddenField('revision',revision)
  const formHTML = editable ? `<form class="grid gap-4" method="post" action="${escapeHTML(path)}">${fields}${date}<button class="min-h-11 w-fit rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" type="submit"${options.uncertain ? ' autofocus aria-describedby="collection-error collection-draft"' : ''}>${options.uncertain ? t('Retry save','Reintentar guardado') : t('Save expected date','Guardar fecha prevista')}</button></form>` : date
  const shell = await getShellOrNull(auth, workspaceId)
  const theme = shell?.user.theme === 'light' ? 'brand-light' : shell?.user.theme === 'dark' ? 'brand-dark' : 'brand'
  const title = t('Collection date not saved','Fecha de cobro no guardada')
  const stylesheet = `/workspaces/${workspaceId}/engagements/actions/recovery-style`
  const html = `<!doctype html><html lang="${es?'es':'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="${stylesheet}"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4"><h1 id="collection-heading" class="text-2xl font-semibold"${editable ? '' : ` tabindex="-1" autofocus aria-describedby="collection-error${current ? ' collection-latest' : ''} collection-draft"`}>${escapeHTML(title)}</h1><p class="rounded-md border border-destructive bg-destructive/10 px-4 py-3" id="collection-error" role="alert">${escapeHTML(message)}</p>${latest}${formHTML}<p><a id="collection-return" class="text-primary underline underline-offset-4" href="${escapeHTML(path)}">${t('Return to receivable','Volver a la cuenta por cobrar')}</a></p></main></body></html>`
  return new Response(html, {status, headers: {...headers, 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"}})
 }
 try {
  const response = await fetchAuthed(auth,{path:collectionPath(workspaceId,id),method:'POST',csrf,body:JSON.stringify({expectedOn:value('expectedOn'),revision:Number(value('revision')),operationKey:value('operationKey')})})
  if (response.ok) { context.set('saved','collection'); return new Response(null,{status:303,headers:{...headers,Location:`${pathname}?${context}`}}) }
  if (response.status === 409) {
   let current: Response
   try { current = await fetchAuthed(auth,{path:collectionPath(workspaceId,id),method:'GET'}) } catch { return retry(409,t('The schedule changed or the operation conflicts. Your draft is preserved; return to the receivable to load the latest date.','El calendario cambió o la operación está en conflicto. Se conserva tu borrador; vuelve a la cuenta por cobrar para cargar la fecha actual.'),{editable:false}) }
   if (!current.ok) return retry(409,t('The schedule changed or the operation conflicts. Your draft is preserved, but the latest date is unavailable.','El calendario cambió o la operación está en conflicto. Se conserva tu borrador, pero la fecha actual no está disponible.'),{editable:false})
   let schedule: CollectionSchedule
   try { schedule = await current.json() } catch { return retry(409,t('The schedule changed or the operation conflicts. Your draft is preserved, but the latest date is unavailable.','El calendario cambió o la operación está en conflicto. Se conserva tu borrador, pero la fecha actual no está disponible.'),{editable:false}) }
   return retry(409,t('The schedule changed or the operation conflicts. Review the latest date and your draft before saving again.','El calendario cambió o la operación está en conflicto. Revisa la fecha actual y tu borrador antes de volver a guardar.'),{current:schedule,editable:schedule.canUpdate})
  }
  if (response.status >= 500) return retry(response.status,t('The result is unknown. Retry the same save to avoid duplicates.','Se desconoce el resultado. Reintenta el mismo guardado para evitar duplicados.'),{uncertain:true})
  if (response.status === 401 || response.status === 403 || response.status === 404) return retry(response.status,t('You cannot update this collection schedule. Your draft is preserved.','No puedes actualizar este calendario de cobro. Se conserva tu borrador.'),{editable:false})
  return retry(response.status,response.status === 422 ? t('Enter a valid expected collection date.','Introduce una fecha prevista de cobro válida.') : t('The date could not be saved. Your draft is preserved.','No se pudo guardar la fecha. Se conserva tu borrador.'))
 } catch { return retry(502,t('The result is unknown. Retry the same save to avoid duplicates.','Se desconoce el resultado. Reintenta el mismo guardado para evitar duplicados.'),{uncertain:true}) }
})

export const handleReceivableForm = createServerOnlyFn(async (request: Request, workspace: string, id?: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true }); const list = `/workspaces/${encodeURIComponent(workspace)}/finance/receivables`; const search = new URL(request.url).searchParams; const returnContext = new URLSearchParams(); for (const key of ['positionAsOf','collectionAfter']) { const entry = search.get(key); if (entry) returnContext.set(key,entry) }; const path = `${id ? `${list}/${encodeURIComponent(id)}` : `${list}/new`}${returnContext.size ? `?${returnContext}` : ''}`; const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]; const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', {status:403,headers})
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', {status:400,headers}) }
 const value = (key: string) => { const v = form.get(key); return typeof v === 'string' ? v : '' }; const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', {status:403,headers})
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const context = new URLSearchParams(); for (const key of ['asOf','page','clientId','engagementId','status']) if (value(key === 'clientId' ? 'returnClientId' : key === 'engagementId' ? 'returnEngagementId' : key === 'status' ? 'returnStatus' : key)) context.set(key, value(key === 'clientId' ? 'returnClientId' : key === 'engagementId' ? 'returnEngagementId' : key === 'status' ? 'returnStatus' : key)); for (const [key,entry] of returnContext) context.set(key,entry)
 const body = { clientId: Number(value('clientId')), engagementId: value('engagementId') ? Number(value('engagementId')) : null, amount: value('amount'), currency: value('currency'), issueOn: value('issueOn'), dueOn: value('dueOn'), correctionOn: value('correctionOn'), reason: value('reason'), cancel: value('cancel') === '1', revision: Number(value('revision')), operationKey: value('operationKey') }
 const labels: Record<string,string> = {clientId:t('Client ID','ID de cliente'),engagementId:t('Engagement ID','ID de gestión'),amount:t('Amount','Importe'),currency:t('Currency','Moneda'),issueOn:t('Issue date','Fecha de emisión'),dueOn:t('Due date','Vencimiento'),correctionOn:t('Correction effective date','Fecha efectiva de corrección'),reason:t('Reason','Motivo'),cancel:t('Cancel receivable','Cancelar cuenta por cobrar')}
 const retry = (status: number, message: string, uncertain = false) => {
  const fields = (value('resolveDate') ? ['correctionOn','reason'] : ['clientId','engagementId','amount','currency','issueOn','dueOn',...(id ? ['correctionOn'] : []),'reason']).map(key => uncertain ? `${hiddenField(key,value(key))}<p>${escapeHTML(labels[key] ?? key)}: ${escapeHTML(value(key))}</p>` : `<label>${escapeHTML(labels[key] ?? key)} <input name="${key}" ${key === 'correctionOn' ? 'type="date" required' : ''} value="${escapeHTML(value(key))}" aria-describedby="receivable-error"></label>`).join('')
  const hidden = ['csrf','operationKey','locale','revision','resolveDate','cancel','asOf','page','returnClientId','returnEngagementId','returnStatus',...(id && !uncertain && !value('resolveDate') ? ['review'] : [])].map(key => hiddenField(key,key === 'review' ? '1' : value(key))).join('')
  return retryPage({ lang:es?'es':'en', title:uncertain ? t('Save result unknown','Resultado del guardado desconocido') : t('Receivable not saved','Cuenta por cobrar no guardada'), content:`<p id="receivable-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(path)}">${hidden}${fields}<button type="submit">${uncertain ? t('Retry save','Reintentar guardado') : value('resolveDate') ? t('Resolve date','Resolver fecha') : id ? t('Review correction','Revisar corrección') : t('Save receivable','Guardar cuenta por cobrar')}</button></form>`, backLink:{href:escapeHTML(`${list}?${context}`),label:t('Back to receivables','Volver a cuentas por cobrar')},status,headers })
 }
 if (id && value('review') === '1') {
  const keys = ['csrf','operationKey','locale','revision','amount','currency','issueOn','dueOn','correctionOn','reason','cancel','asOf','page','returnClientId','returnEngagementId','returnStatus']
  const hidden = keys.map(key => hiddenField(key,value(key))).join('')
  const details = ['amount','currency','issueOn','dueOn','correctionOn','reason','cancel'].map(key => `<dt>${escapeHTML(labels[key] ?? key)}</dt><dd>${escapeHTML(key === 'cancel' ? (value(key) === '1' ? t('Yes','Sí') : t('No','No')) : value(key) || '—')}</dd>`).join('')
  let current: Response
  try { current = await fetchAuthed({session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined}, {path:`${base(workspaceId)}/${encodeURIComponent(id)}`,method:'GET'}) } catch { return retry(502,t('The current receivable is unavailable. Keep your draft and try again.','La cuenta por cobrar actual no está disponible. Conserva el borrador e inténtalo de nuevo.')) }
  if (!current.ok) return retry(current.status,t('The current receivable is unavailable. Keep your draft and try again.','La cuenta por cobrar actual no está disponible. Conserva el borrador e inténtalo de nuevo.'))
  const data: Detail = await current.json(); const existing = data.receivable
  if (existing.revision !== Number(value('revision'))) return retry(409,t('This receivable changed. Keep your draft and review the current values before retrying.','La cuenta por cobrar cambió. Conserva el borrador y revisa los valores actuales antes de reintentar.'))
  const statuses: Record<string,string> = {open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),canceled:t('Canceled','Cancelada')}
  const original = `<dt>${labels.amount}</dt><dd>${escapeHTML(existing.amount)}</dd><dt>${labels.issueOn}</dt><dd>${escapeHTML(existing.issueOn)}</dd><dt>${labels.dueOn}</dt><dd>${escapeHTML(existing.dueOn || t('No due date','Sin vencimiento'))}</dd><dt>${t('Status','Estado')}</dt><dd>${escapeHTML(statuses[existing.status] ?? existing.status)}</dd>`
  return retryPage({lang:es?'es':'en',title:t('Review correction','Revisar corrección'),content:`<h2>${t('Current receivable','Cuenta por cobrar actual')}</h2><dl>${original}</dl><h2>${t('Proposed correction','Corrección propuesta')}</h2><dl>${details}</dl><p>${t('This change preserves the prior revision.','Este cambio conserva la revisión anterior.')}</p><form method="post" action="${escapeHTML(path)}">${hidden}<button type="submit">${t('Confirm correction','Confirmar corrección')}</button></form>`,backLink:{href:escapeHTML(path),label:t('Return to receivable','Volver a la cuenta por cobrar')},status:200,headers})
 }
 try {
  const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path: id ? `${base(workspaceId)}/${encodeURIComponent(id)}${value('resolveDate') ? `/revisions/${encodeURIComponent(value('revision'))}/resolve-date` : ''}` : base(workspaceId), method:'POST', csrf, body:JSON.stringify(body) })
  if (!response.ok) return retry(response.status, response.status >= 500 ? t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.') : response.status === 409 ? t('This receivable changed. Review the current record before retrying.','La cuenta por cobrar cambió. Revisa el registro actual antes de reintentar.') : response.status === 403 ? t('You do not have permission to save this receivable.','No tienes permiso para guardar esta cuenta por cobrar.') : response.status === 422 ? t('Check the client, engagement, amount, currency and dates.','Revisa el cliente, la gestión, el importe, la moneda y las fechas.') : t('The receivable could not be saved. Keep your draft and try again.','No se pudo guardar la cuenta por cobrar. Conserva el borrador e inténtalo de nuevo.'), response.status >= 500)
  const result: {id:string} = await response.json(); context.set('saved','1'); return new Response(null,{status:303,headers:{...headers,Location:`${list}/${encodeURIComponent(result.id)}?${context}`}})
 } catch { return retry(502,t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'), true) }
})

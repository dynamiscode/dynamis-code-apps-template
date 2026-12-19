import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type ExpectedExpense = { id: string; supplierId: string; concept: string; amount: string; currency: string; dueOn: string; payableId: string | null; status: string; createdAt: string }
type ExpenseList = { expectedExpenses: ExpectedExpense[]; canCreate: boolean; locale: string }
type ExpenseDetail = { expectedExpense: ExpectedExpense; canConvert: boolean; locale: string }
const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/expected-expenses`

export const loadExpectedExpenses = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<ExpenseList>(context, { path: base(data.workspaceId), deniedStatuses: [403], errorMessage: 'Unable to load expected expenses' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadExpectedExpense = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; id: string }) => input).handler(async ({ data, context }) => {
 const result = await loadAuthedGet<ExpenseDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load expected expense' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})

export const handleExpectedExpenseForm = createServerOnlyFn(async (request: Request, workspace: string, id?: string): Promise<Response> => {
 const workspaceId = parseWorkspaceParam(workspace, { safe: true })
 const list = `/workspaces/${encodeURIComponent(workspace)}/finance/expected-expenses`
 const path = id ? `${list}/${encodeURIComponent(id)}` : `${list}/new`
 const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
 const cookies = getCookies(); const session = cookies[sessionCookieName]
 const signedOut = requireSessionRedirect({ session, returnTo: path, headers }); if (signedOut) return signedOut
 if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
 let form: FormData; try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
 const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }
 const csrf = value('csrf'); if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
 const es = value('locale') === 'es'; const t = (en: string, spanish: string) => es ? spanish : en
 const fields = id ? ['amount', 'currency', 'effectiveOn', 'dueOn', 'documentNumber', 'categoryId', 'classification', 'reason'] : ['supplierId', 'concept', 'amount', 'currency', 'dueOn']
 const keys = ['csrf', 'locale', 'operationKey', ...(id ? ['reviewToken'] : []), ...fields]
 const labels: Record<string, string> = { supplierId: t('Supplier ID', 'ID de proveedor'), concept: t('Concept', 'Concepto'), amount: t('Amount', 'Importe'), currency: t('Currency', 'Moneda'), effectiveOn: t('Issue date', 'Fecha de emisión'), dueOn: t('Due date', 'Vencimiento'), documentNumber: t('Document number', 'Número de documento'), categoryId: t('Expense category ID', 'ID de categoría de gastos'), classification: t('Classification (fixed or variable)', 'Clasificación (fixed o variable)'), reason: t('Reason', 'Motivo') }
 const page = (title: string, content: string, status = 200) => retryPage({ lang: es ? 'es' : 'en', title, content, backLink: { href: escapeHTML(id ? path : list), label: t('Return', 'Volver') }, status, headers, viewport: 'width=device-width,initial-scale=1' })
 const hidden = () => keys.map(key => hiddenField(key, value(key))).join('')
 const edit = (message: string, status: number, uncertain = false) => page(uncertain ? t('Result unknown', 'Resultado desconocido') : t('Review your draft', 'Revisa el borrador'), `<p role="alert" id="expense-error">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(path)}">${keys.filter(key => !fields.includes(key)).map(key => hiddenField(key, value(key))).join('')}${fields.map(key => uncertain ? `${hiddenField(key, value(key))}<p>${escapeHTML(labels[key])}: ${escapeHTML(value(key))}</p>` : `<p><label>${escapeHTML(labels[key])} <input name="${key}" value="${escapeHTML(value(key))}" aria-describedby="expense-error"></label></p>`).join('')}<button name="step" value="${uncertain ? 'confirm' : 'review'}">${uncertain ? t('Retry the same request', 'Reintentar la misma solicitud') : t('Review', 'Revisar')}</button></form>`, status)
 const context = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 if (value('step') === 'edit') return edit(t('Edit your draft.', 'Edita el borrador.'), 200)
 if (value('step') !== 'confirm') {
  if (id) {
   const body = Object.fromEntries([...fields, 'operationKey'].map(key => [key, value(key)]))
   let response: Response
   try { response = await fetchAuthed(context, { path: `${base(workspaceId)}/${encodeURIComponent(id)}/convert`, method: 'POST', csrf, body: JSON.stringify({ ...body, reviewOnly: true }) }) } catch { return edit(t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.'), 502) }
   if (!response.ok) return edit(response.status === 409 ? t('The forecast changed or the request conflicts. Review current values and your draft.', 'La previsión cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'), response.status)
   let review: { reviewToken?: string }
   try { review = await response.json() } catch { return edit(t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.'), 502) }
   if (!review.reviewToken) return edit(t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.'), 502)
   form.set('reviewToken', review.reviewToken)
  }
  return page(t('Review before confirming', 'Revisa antes de confirmar'), `<p>${id ? t('This creates a supplier bill and recognizes the expense. It does not record a payment.', 'Esto crea una factura de proveedor y reconoce el gasto. No registra un pago.') : t('This forecast does not recognize an expense or create a payable.', 'Esta previsión no reconoce un gasto ni crea una cuenta por pagar.')}</p><dl>${fields.map(key => `<dt>${escapeHTML(labels[key])}</dt><dd>${escapeHTML(value(key) || '—')}</dd>`).join('')}</dl><form method="post" action="${escapeHTML(path)}">${hidden()}<button name="step" value="confirm">${t('Confirm', 'Confirmar')}</button><button name="step" value="edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
 }
 const body = Object.fromEntries([...fields, 'operationKey', ...(id ? ['reviewToken'] : [])].map(key => [key, value(key)]))
 try {
  const response = await fetchAuthed(context, { path: id ? `${base(workspaceId)}/${encodeURIComponent(id)}/convert` : base(workspaceId), method: 'POST', csrf, body: JSON.stringify(body) })
  if (!response.ok) return edit(response.status >= 500 ? t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') : response.status === 409 ? t('The forecast changed or the request conflicts. Review current values and your draft.', 'La previsión cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'), response.status, response.status >= 500)
  const result: { expectedExpense?: ExpectedExpense; payableId?: string } = await response.json()
  const destination = id ? result.payableId && `/workspaces/${encodeURIComponent(workspace)}/finance/payables/${encodeURIComponent(result.payableId)}` : result.expectedExpense?.id && `${list}/${encodeURIComponent(result.expectedExpense.id)}`
  if (!destination) return edit(t('The result is unknown. Retry the same request.', 'Se desconoce el resultado. Reintenta la misma solicitud.'), 502, true)
  return new Response(null, { status: 303, headers: { ...headers, Location: `${destination}?saved=1` } })
 } catch { return edit(t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'), 502, true) }
})

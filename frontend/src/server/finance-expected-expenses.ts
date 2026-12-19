import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, getShellOrNull, hiddenField, parseWorkspaceParam, requireSessionRedirect } from './native-form'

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
 const labels: Record<string, string> = { supplierId: t('Supplier', 'Proveedor'), concept: t('Concept', 'Concepto'), amount: t('Amount', 'Importe'), currency: t('Currency', 'Moneda'), effectiveOn: t('Issue date', 'Fecha de emisión'), dueOn: t('Due date', 'Vencimiento'), documentNumber: t('Document number', 'Número de documento'), categoryId: t('Expense category', 'Categoría de gasto'), classification: t('Classification', 'Clasificación'), reason: t('Reason', 'Motivo') }
 const hidden = () => keys.map(key => hiddenField(key, value(key))).join('')
 const context = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
 const page = async (title: string, content: string, status = 200) => {
  const shell = await getShellOrNull(context, workspaceId)
  const theme = shell?.user.theme === 'light' ? 'brand-light' : shell?.user.theme === 'dark' ? 'brand-dark' : 'brand'
  const stylesheet = `/workspaces/${workspaceId}/engagements/actions/recovery-style`
  const html = `<!doctype html><html lang="${es ? 'es' : 'en'}" data-theme="${theme}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(title)}</title><link rel="stylesheet" href="${stylesheet}"></head><body class="min-h-screen bg-background text-foreground"><main class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4"><h1 class="text-2xl font-semibold">${escapeHTML(title)}</h1>${content}<p><a class="text-primary underline underline-offset-4" href="${escapeHTML(id ? path : list)}">${escapeHTML(t('Return', 'Volver'))}</a></p></main></body></html>`
  return new Response(html, { status, headers: { ...headers, 'Content-Security-Policy': "default-src 'none'; style-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" } })
 }
 type Choice = { id: string; name: string; archived: boolean }
 const choices = async (kind: 'supplier' | 'category'): Promise<Choice[] | null> => {
  try {
   const endpoint = kind === 'supplier' ? `/_internal/ui/v1/workspaces/${workspaceId}/finance/suppliers` : `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`
   const response = await fetchAuthed(context, { path: endpoint, method: 'GET' })
   if (!response.ok) return null
   const data: { suppliers?: Choice[]; categories?: Choice[] } = await response.json()
   return (kind === 'supplier' ? data.suppliers : data.categories)?.filter(item => !item.archived) ?? null
  } catch { return null }
 }
 const edit = async (message: string, status: number, uncertain = false, focus?: string) => {
  const choiceField = id ? 'categoryId' : 'supplierId'
  const options = await choices(id ? 'category' : 'supplier')
  const selected = options?.find(item => item.id === value(choiceField))
  const unavailable = t('The selected option is unavailable. Return and try again.', 'La opción seleccionada no está disponible. Vuelve e inténtalo de nuevo.')
  const control = (key: string) => {
   if (uncertain) return `${hiddenField(key, value(key))}<p>${escapeHTML(labels[key])}: ${escapeHTML(key === choiceField ? selected?.name ?? unavailable : value(key))}</p>`
   if (key === choiceField) {
    if (!options) return `${hiddenField(key, value(key))}<p>${escapeHTML(unavailable)}</p>`
    const missing = value(key) && !selected ? `<option value="${escapeHTML(value(key))}" selected>${escapeHTML(unavailable)}</option>` : ''
    return `<label class="grid gap-1 font-medium">${escapeHTML(labels[key])}<select class="min-h-11 w-full min-w-0 rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="${key}" required aria-describedby="expense-error"><option value="">${escapeHTML(t('Select an option', 'Selecciona una opción'))}</option>${missing}${options.map(item => `<option value="${escapeHTML(item.id)}"${item.id === value(key) ? ' selected' : ''}>${escapeHTML(item.name)}</option>`).join('')}</select></label>`
   }
   if (key === 'classification') return `<label class="grid gap-1 font-medium">${escapeHTML(labels[key])}<select class="min-h-11 w-full min-w-0 rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="classification"><option value="fixed"${value(key) === 'fixed' ? ' selected' : ''}>${escapeHTML(t('Fixed', 'Fijo'))}</option><option value="variable"${value(key) === 'variable' ? ' selected' : ''}>${escapeHTML(t('Variable', 'Variable'))}</option></select></label>`
   const date = key === 'effectiveOn' || key === 'dueOn'
   return `<label class="grid gap-1 font-medium">${escapeHTML(labels[key])}<input class="min-h-11 w-full min-w-0 rounded-md border border-border-strong bg-surface px-3 py-2 text-base focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="${key}"${date ? ' type="date"' : ''} value="${escapeHTML(value(key))}"${key === focus ? ' autofocus aria-invalid="true" aria-describedby="expense-error"' : ''}></label>`
  }
  const action = uncertain ? 'confirm' : options ? 'review' : 'edit'
  const button = uncertain ? t('Retry the same request', 'Reintentar la misma solicitud') : options ? t('Review', 'Revisar') : t('Retry loading options', 'Reintentar la carga de opciones')
  return page(uncertain ? t('Result unknown', 'Resultado desconocido') : t('Review your draft', 'Revisa el borrador'), `<p class="rounded-md border border-destructive bg-destructive/10 px-4 py-3" role="alert" id="expense-error"${focus ? '' : ' tabindex="-1" autofocus'}>${escapeHTML(message)}</p><form class="grid gap-4" method="post" action="${escapeHTML(path)}">${keys.filter(key => !fields.includes(key)).map(key => hiddenField(key, value(key))).join('')}${fields.map(control).join('')}<button class="min-h-11 w-fit rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="step" value="${action}">${button}</button></form>`, status)
 }
 if (value('step') === 'edit') return edit(t('Edit your draft.', 'Edita el borrador.'), 200)
 if (value('step') !== 'confirm') {
  if (id && /^\d{4}-\d{2}-\d{2}$/.test(value('effectiveOn')) && /^\d{4}-\d{2}-\d{2}$/.test(value('dueOn')) && value('dueOn') < value('effectiveOn')) {
   return edit(t('Due date must be on or after the issue date.', 'El vencimiento debe ser igual o posterior a la fecha de emisión.'), 422, false, 'dueOn')
  }
  const options = await choices(id ? 'category' : 'supplier')
  const selected = options?.find(item => item.id === value(id ? 'categoryId' : 'supplierId'))
  if (!selected) return edit(t('The selected option is unavailable. Return and try again.', 'La opción seleccionada no está disponible. Vuelve e inténtalo de nuevo.'), 422)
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
  return page(t('Review before confirming', 'Revisa antes de confirmar'), `<p>${id ? t('This creates a supplier bill and recognizes the expense. It does not record a payment.', 'Esto crea una factura de proveedor y reconoce el gasto. No registra un pago.') : t('This forecast does not recognize an expense or create a payable.', 'Esta previsión no reconoce un gasto ni crea una cuenta por pagar.')}</p><dl class="grid gap-3">${fields.map(key => `<div><dt class="font-medium">${escapeHTML(labels[key])}</dt><dd>${escapeHTML(key === (id ? 'categoryId' : 'supplierId') ? selected.name : value(key) || '—')}</dd></div>`).join('')}</dl><form class="flex flex-wrap gap-3" method="post" action="${escapeHTML(path)}">${hidden()}<button class="min-h-11 rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="step" value="confirm">${t('Confirm', 'Confirmar')}</button><button class="min-h-11 rounded-md border border-border-strong bg-surface px-4 py-2 font-medium focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" name="step" value="edit">${t('Edit draft', 'Editar borrador')}</button></form>`)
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

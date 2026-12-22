import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, publicOrigin } from './private-ui'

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

type DetailRow = { label: string; value: string }
export type ExpectedExpenseReview = { explanation: string; details: DetailRow[] }
export type ExpectedExpenseSubmitInput = {
 workspaceId: number
 id?: string
 csrf: string
 locale: 'en' | 'es'
 step: 'review' | 'confirm'
 operationKey: string
 values: Record<string, string>
}
export type ExpectedExpenseSubmitResult =
 | { status: 'saved'; target: 'payable' | 'expense'; id: string }
 | { status: 'review'; review: ExpectedExpenseReview; values: Record<string, string> }
 | { status: 'edit'; statusCode: number; message: string; values: Record<string, string>; focus?: string }
 | { status: 'unknown'; statusCode: number; message: string; details: DetailRow[]; values: Record<string, string> }
 | { status: 'signed-out' }
 | { status: 'denied'; message: string }

type Choice = { id: string; name: string; archived: boolean }

export const submitExpectedExpense = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: ExpectedExpenseSubmitInput) => input)
 .handler(async ({ data, context }): Promise<ExpectedExpenseSubmitResult> => {
  const es = data.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) return { status: 'denied', message: 'Request denied.' }
  if (!context.session) return { status: 'signed-out' }
  if (!context.csrfCookie || data.csrf !== context.csrfCookie || !context.origin || !publicOrigin || context.origin !== publicOrigin) {
   return { status: 'denied', message: 'Request denied.' }
  }
  const workspaceId = data.workspaceId
  const id = data.id
  const fields = id ? ['amount', 'currency', 'effectiveOn', 'dueOn', 'documentNumber', 'categoryId', 'classification', 'reason'] : ['supplierId', 'concept', 'amount', 'currency', 'dueOn']
  const choiceField = id ? 'categoryId' : 'supplierId'
  const raw = data.values && typeof data.values === 'object' ? data.values : {}
  const values: Record<string, string> = Object.fromEntries(Object.entries(raw).filter((entry): entry is [string, string] => typeof entry[1] === 'string'))
  const value = (key: string) => values[key] ?? ''
  const labels: Record<string, string> = { supplierId: t('Supplier', 'Proveedor'), concept: t('Concept', 'Concepto'), amount: t('Amount', 'Importe'), currency: t('Currency', 'Moneda'), effectiveOn: t('Issue date', 'Fecha de emisión'), dueOn: t('Due date', 'Vencimiento'), documentNumber: t('Document number', 'Número de documento'), categoryId: t('Expense category', 'Categoría de gasto'), classification: t('Classification', 'Clasificación'), reason: t('Reason', 'Motivo') }
  const unavailable = t('The selected option is unavailable. Return and try again.', 'La opción seleccionada no está disponible. Vuelve e inténtalo de nuevo.')
  const choices = async (kind: 'supplier' | 'category'): Promise<Choice[] | null> => {
   try {
    const endpoint = kind === 'supplier' ? `/_internal/ui/v1/workspaces/${workspaceId}/finance/suppliers` : `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`
    const response = await fetchAuthed(context, { path: endpoint, method: 'GET' })
    if (!response.ok) return null
    const body: { suppliers?: Choice[]; categories?: Choice[] } = await response.json()
    return (kind === 'supplier' ? body.suppliers : body.categories)?.filter(item => !item.archived) ?? null
   } catch { return null }
  }
  const edit = (message: string, statusCode: number, focus?: string): ExpectedExpenseSubmitResult => ({ status: 'edit', statusCode, message, values: { ...values }, ...(focus ? { focus } : {}) })
  const details = (selected: Choice | undefined): DetailRow[] => fields.map(key => ({
   label: labels[key] ?? key,
   value: key === choiceField ? selected?.name ?? unavailable : value(key) || '—',
  }))
  if (data.step !== 'confirm') {
   if (id && /^\d{4}-\d{2}-\d{2}$/.test(value('effectiveOn')) && /^\d{4}-\d{2}-\d{2}$/.test(value('dueOn')) && value('dueOn') < value('effectiveOn')) {
    return edit(t('Due date must be on or after the issue date.', 'El vencimiento debe ser igual o posterior a la fecha de emisión.'), 422, 'dueOn')
   }
   const options = await choices(id ? 'category' : 'supplier')
   const selected = options?.find(item => item.id === value(choiceField))
   if (!selected) return edit(unavailable, 422)
   if (id) {
    const body = Object.fromEntries([...fields, 'operationKey'].map(key => [key, key === 'operationKey' ? data.operationKey : value(key)]))
    let response: Response
    try { response = await fetchAuthed(context, { path: `${base(workspaceId)}/${encodeURIComponent(id)}/convert`, method: 'POST', csrf: data.csrf, body: JSON.stringify({ ...body, reviewOnly: true }) }) } catch { return edit(t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.'), 502) }
    if (!response.ok) return edit(response.status === 409 ? t('The forecast changed or the request conflicts. Review current values and your draft.', 'La previsión cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'), response.status)
    let review: { reviewToken?: string }
    try { review = await response.json() } catch { return edit(t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.'), 502) }
    if (!review.reviewToken) return edit(t('Review is unavailable. Your draft is retained.', 'La revisión no está disponible. Se conserva el borrador.'), 502)
    values.reviewToken = review.reviewToken
   }
   return {
    status: 'review',
    review: {
     explanation: id ? t('This creates a supplier bill and recognizes the expense. It does not record a payment.', 'Esto crea una factura de proveedor y reconoce el gasto. No registra un pago.') : t('This forecast does not recognize an expense or create a payable.', 'Esta previsión no reconoce un gasto ni crea una cuenta por pagar.'),
     details: details(selected),
    },
    values: { ...values },
   }
  }
  const body = Object.fromEntries([...fields, 'operationKey', ...(id ? ['reviewToken'] : [])].map(key => [key, key === 'operationKey' ? data.operationKey : value(key)]))
  const unknown = async (message: string, statusCode: number): Promise<ExpectedExpenseSubmitResult> => {
   const options = await choices(id ? 'category' : 'supplier')
   return { status: 'unknown', statusCode, message, details: details(options?.find(item => item.id === value(choiceField))), values: { ...values } }
  }
  try {
   const response = await fetchAuthed(context, { path: id ? `${base(workspaceId)}/${encodeURIComponent(id)}/convert` : base(workspaceId), method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
   if (!response.ok) {
    if (response.status === 401) clearSessionCookies()
    if (response.status >= 500) return unknown(t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'), response.status)
    return edit(response.status === 409 ? t('The forecast changed or the request conflicts. Review current values and your draft.', 'La previsión cambió o la solicitud está en conflicto. Revisa los valores actuales y el borrador.') : response.status === 403 ? t('You do not have permission for this action.', 'No tienes permiso para esta acción.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'), response.status)
   }
   let result: { expectedExpense?: ExpectedExpense; payableId?: string }
   try { result = await response.json() } catch { return unknown(t('The result is unknown. Retry the same request.', 'Se desconoce el resultado. Reintenta la misma solicitud.'), 502) }
   if (id && result.payableId) return { status: 'saved', target: 'payable', id: result.payableId }
   if (!id && result.expectedExpense?.id) return { status: 'saved', target: 'expense', id: result.expectedExpense.id }
   return unknown(t('The result is unknown. Retry the same request.', 'Se desconoce el resultado. Reintenta la misma solicitud.'), 502)
  } catch {
   return unknown(t('The result is unknown. Retry the same request to avoid duplication.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.'), 502)
  }
 })

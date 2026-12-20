import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type FinanceAccount = { id: string; name: string; currency: string; balance: string; balanceMinor: string; movementVersion: string; openingAmount: string; openingOn: string; openingReference: string; archived: boolean; revision: number }
export type FinanceList = { accounts: FinanceAccount[]; currencies: { Code: string; Decimals: number; Default: boolean }[]; canRead: boolean; canCreate: boolean; locale: string; page: number; hasNext: boolean }
export type FinanceDetail = { account: FinanceAccount; movements: { id: string; date: string; amount: string; direction: 'in' | 'out'; sourceType: string; transactionId: string; transferId: string; counterpartAccountId: string; counterpartMovementId: string; settlementId: string; description: string; counterparty?: string; reference?: string; category: string; categoryId: string; corrected: boolean; reason: string; originalMovementId: string }[]; canUpdate: boolean; canRecord: boolean; canCorrect: boolean; canTransfer: boolean; canCorrectTransfer: boolean; locale: string }

const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/accounts`

export const loadFinanceList = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; archived: boolean; page?: number }) => input)
  .handler(async ({ data, context }) => {
    const params = new URLSearchParams({ page: String(data.page ?? 1) })
    if (data.archived) params.set('archived', '1')
    const result = await loadAuthedGet<FinanceList>(context, { path: `${base(data.workspaceId)}?${params}`, deniedStatuses: [403], errorMessage: 'Unable to load accounts' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
  })

export const loadFinanceDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<FinanceDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.accountId)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load account' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
  })

export const handleFinanceForm = createServerOnlyFn(async (request: Request, workspace: string, accountId?: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const listPath = `/workspaces/${encodeURIComponent(workspace)}/finance/accounts`
  const returnPath = accountId ? `${listPath}/${encodeURIComponent(accountId)}` : `${listPath}/new`
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: returnPath, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const contextParams = new URLSearchParams()
  if (value('returnArchived') === '1') contextParams.set('archived', '1')
  const returnPage = Number(value('returnPage'))
  if (Number.isInteger(returnPage) && returnPage > 1 && returnPage <= 10000) contextParams.set('page', String(returnPage))
  const returnQuery = contextParams.toString() ? `?${contextParams}` : ''
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const body = accountId
    ? { name: value('name'), archived: value('archived') === '1', revision: Number(value('revision')), operationKey: value('operationKey') }
    : { name: value('name'), currency: value('currency'), amount: value('amount'), effectiveOn: value('effectiveOn'), reference: value('reference'), operationKey: value('operationKey') }
  const retry = (status: number, message: string) => {
    const fields = accountId
      ? `${hiddenField('revision', value('revision'))}${hiddenField('archived', value('archived'))}`
      : `<label>${t('Currency', 'Moneda')} <input name="currency" value="${escapeHTML(value('currency'))}" required aria-describedby="finance-error"></label><label>${t('Opening balance', 'Saldo inicial')} <input name="amount" value="${escapeHTML(value('amount'))}" required aria-describedby="finance-error"></label><label>${t('Effective date', 'Fecha efectiva')} <input type="date" name="effectiveOn" value="${escapeHTML(value('effectiveOn'))}" required aria-describedby="finance-error"></label><label>${t('Support reference', 'Referencia de respaldo')} <input name="reference" value="${escapeHTML(value('reference'))}" required aria-describedby="finance-error"></label>`
    const content = `<p id="finance-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(returnPath)}">${hiddenField('csrf', csrf)}${hiddenField('operationKey', value('operationKey'))}${hiddenField('locale', value('locale'))}${hiddenField('returnArchived', value('returnArchived'))}${hiddenField('returnPage', value('returnPage'))}<label>${t('Name', 'Nombre')} <input name="name" value="${escapeHTML(value('name'))}" required aria-describedby="finance-error"></label>${fields}<button type="submit">${t('Save account', 'Guardar cuenta')}</button></form>`
    return retryPage({ lang: es ? 'es' : 'en', title: t('Account not saved', 'Cuenta no guardada'), content, backLink: { href: escapeHTML(`${listPath}${returnQuery}`), label: t('Back to accounts', 'Volver a cuentas') }, status, headers })
  }
  try {
    const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path: accountId ? `${base(workspaceId)}/${encodeURIComponent(accountId)}` : base(workspaceId), method: 'POST', csrf, body: JSON.stringify(body) })
    if (!response.ok) return retry(response.status, response.status === 409 ? t('This account changed. Keep your draft, return to the account and review the current values.', 'La cuenta cambió. Conserva tu borrador, vuelve a la cuenta y revisa los valores actuales.') : response.status === 401 ? t('Your session ended. Keep your draft and sign in again before retrying.', 'Tu sesión terminó. Conserva tu borrador e inicia sesión de nuevo antes de reintentar.') : response.status === 403 ? t('You do not have permission to save this account.', 'No tienes permiso para guardar esta cuenta.') : response.status === 422 ? t('Check the name, date and reference. Enter a nonnegative amount with the currency precision.', 'Revisa el nombre, la fecha y la referencia. Introduce un importe no negativo con la precisión de la moneda.') : t('Accounts are unavailable. Keep your draft and try again.', 'Las cuentas no están disponibles. Conserva tu borrador e inténtalo de nuevo.'))
    const result: { id?: string } = await response.json()
    const destination = accountId || result.id
    contextParams.set('saved', '1')
    const notice = `?${contextParams}`
    return new Response(null, { status: 303, headers: { ...headers, Location: destination ? `${listPath}/${encodeURIComponent(destination)}${notice}` : `${listPath}${notice}` } })
  } catch { return retry(502, t('The result is unknown. Retry using the same form to avoid a duplicate.', 'El resultado es desconocido. Reintenta con el mismo formulario para evitar duplicados.')) }
})

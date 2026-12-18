import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { FinanceDetail } from './finance-accounts'
import type { ExpenseCategoriesContext, WorkspacePaymentMethodsContext } from './private-ui-types'
import type { operations } from './private-ui-schema'

export const handleMovementForm = createServerOnlyFn(async (request: Request, workspace: string, accountId: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const accountPath = `/workspaces/${encodeURIComponent(workspace)}/finance/accounts/${encodeURIComponent(accountId)}`
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: accountPath, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const api = `/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts/${encodeURIComponent(accountId)}`
  const requestContext = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  const action = value('movementAction')
  const search = new URL(request.url).searchParams
  if (!form.has('returnArchived') && search.get('archived') === '1') form.set('returnArchived', '1')
  if (!form.has('returnPage') && search.has('page')) form.set('returnPage', search.get('page') || '')
  if (action === 'start-in') form.set('direction', 'in')
  if (action === 'start-out') form.set('direction', 'out')
  const correction = value('movementId') !== ''
  const keys = ['direction', 'amount', 'effectiveOn', 'description', 'categoryId', 'receiptCategory', 'counterparty', 'reference', 'paymentMethod', 'operationKey', 'movementId', 'reason', 'returnArchived', 'returnPage']
  const returnQuery = new URLSearchParams()
  if (value('returnArchived') === '1') returnQuery.set('archived', '1')
  const returnPage = Number(value('returnPage'))
  if (Number.isInteger(returnPage) && returnPage > 1 && returnPage <= 10000) returnQuery.set('page', String(returnPage))
  const accountReturn = `${accountPath}${returnQuery.size ? `?${returnQuery}` : ''}`
  const hidden = (extra: string[] = []) => [...keys, ...extra].map(key => hiddenField(key, value(key))).join('') + hiddenField('csrf', csrf)
  const page = (title: string, content: string, status = 200) => retryPage({ lang: 'en', title, content, backLink: { href: escapeHTML(accountReturn), label: 'Cancel and return to account' }, viewport: 'width=device-width,initial-scale=1', status, headers })
  const errorPage = (message: string, status: number, unknown = false) => page('Movement not confirmed', `<p role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(accountPath)}">${hidden(unknown ? ['expectedBalanceMinor', 'expectedRevision'] : [])}<button name="movementAction" value="${unknown ? 'confirm' : 'edit'}">${unknown ? 'Check the same request again' : 'Review draft'}</button></form>`, status)
  if (action === 'confirm') {
    const direction = value('direction')
    if (!correction && direction !== 'in' && direction !== 'out') return errorPage('Review the movement direction.', 400)
    const body = correction
      ? { effectiveOn: value('effectiveOn'), reason: value('reason'), operationKey: value('operationKey'), expectedBalanceMinor: value('expectedBalanceMinor'), expectedRevision: value('expectedRevision') } satisfies operations['correctFinanceMovement']['requestBody']['content']['application/json']
      : { direction: direction === 'out' ? 'out' : 'in', amount: value('amount'), effectiveOn: value('effectiveOn'), description: value('description'), categoryId: direction === 'out' ? value('categoryId') : '', receiptCategory: direction === 'in' ? value('receiptCategory') : '', counterparty: value('counterparty'), reference: value('reference'), paymentMethod: value('paymentMethod'), operationKey: value('operationKey'), expectedBalanceMinor: value('expectedBalanceMinor'), expectedRevision: value('expectedRevision') } satisfies operations['createFinanceMovement']['requestBody']['content']['application/json']
    try {
      const response = await fetchAuthed(requestContext, { path: `${api}/movements${correction ? `/${encodeURIComponent(value('movementId'))}/corrections` : ''}`, method: 'POST', csrf, body: JSON.stringify(body) })
      if (response.ok) {
        const result: operations['createFinanceMovement']['responses'][201]['content']['application/json'] = await response.json()
        if (!result.id || !result.transactionId) return errorPage('The result is unknown. Check the same request before starting another.', 502, true)
        returnQuery.set('movementSaved', '1')
        return new Response(null, { status: 303, headers: { ...headers, Location: `${accountPath}?${returnQuery}#movements` } })
      }
      if (response.status >= 500) return errorPage('The result is unknown. Check the same request before starting another.', response.status, true)
      return errorPage(response.status === 409 ? 'The account changed or this request conflicts with an earlier one. Review current values and your draft.' : response.status === 422 ? 'Check the amount, date and details. Money out requires sufficient funds.' : 'You cannot record this movement. Your draft is retained.', response.status)
    } catch { return errorPage('The result is unknown. Check the same request before starting another.', 502, true) }
  }
  let detail: FinanceDetail
  let methods: WorkspacePaymentMethodsContext['methods'] = []
  let categories: ExpenseCategoriesContext['categories'] = []
  try {
    const accountResponse = await fetchAuthed(requestContext, { path: api, method: 'GET' })
    if (!accountResponse.ok) return errorPage('Current account details are unavailable. Your draft is retained.', 403)
    detail = await accountResponse.json() as FinanceDetail
    if (!correction) {
      const methodsResponse = await fetchAuthed(requestContext, { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/payment-methods`, method: 'GET' })
      if (!methodsResponse.ok) return errorPage('Payment methods are unavailable. Your draft is retained.', 403)
      const methodContext: WorkspacePaymentMethodsContext = await methodsResponse.json()
      methods = methodContext.methods
      if (value('direction') === 'out') {
        const categoriesResponse = await fetchAuthed(requestContext, { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`, method: 'GET' })
        if (!categoriesResponse.ok) return errorPage('Expense categories are unavailable. Your draft is retained.', 403)
        const categoryContext: ExpenseCategoriesContext = await categoriesResponse.json()
        categories = categoryContext.categories
      }
    }
  } catch { return errorPage('Current account details are unavailable. Your draft is retained.', 502) }
  if (correction ? !detail.canCorrect : !detail.canRecord) return errorPage('You cannot record this movement. Your draft is retained.', 403)
  const movement = correction ? detail.movements.find(item => item.id === value('movementId')) : undefined
  if (correction && (!movement || movement.corrected)) return errorPage('This movement cannot be corrected. Your draft is retained.', 409)
  const input = (name: string, label: string, type = 'text', required = false) => `<p><label>${label} <input name="${name}" type="${type}" value="${escapeHTML(value(name))}"${required ? ' required' : ''}></label></p>`
  const options = (name: string, label: string, entries: { id: string; name: string }[], required = false) => `<p><label>${label} <select name="${name}"${required ? ' required' : ''}><option value="">${required ? 'Select an option' : 'None'}</option>${entries.map(item => `<option value="${escapeHTML(item.id)}"${item.id === value(name) ? ' selected' : ''}>${escapeHTML(item.name)}</option>`).join('')}</select></label></p>`
  if (action !== 'review') {
    const fields = correction ? input('effectiveOn', 'Correction date', 'date', true) + input('reason', 'Reason', 'text', true) : `<p>Direction: ${value('direction') === 'out' ? 'Money out' : 'Money in'}</p>${hiddenField('direction', value('direction'))}` + input('amount', `Amount (${escapeHTML(detail.account.currency)})`, 'text', true) + input('effectiveOn', 'Date', 'date', true) + input('description', 'Concept', 'text', true) + (value('direction') === 'out' ? options('categoryId', 'Expense category', categories.filter(item => !item.archived), true) : input('receiptCategory', 'Receipt category', 'text', true)) + input('counterparty', 'Counterparty') + input('reference', 'Support reference') + options('paymentMethod', 'Payment method', methods.filter(item => item.enabled), true)
    return page(correction ? 'Correct movement' : 'Record movement', `<p>Account: ${escapeHTML(detail.account.name)}. Current balance: ${escapeHTML(detail.account.balance)}.</p><form method="post" action="${escapeHTML(accountPath)}">${hiddenField('csrf', csrf)}${hiddenField('operationKey', value('operationKey') || crypto.randomUUID())}${hiddenField('movementId', value('movementId'))}${hiddenField('returnArchived', value('returnArchived'))}${hiddenField('returnPage', value('returnPage'))}${fields}<button name="movementAction" value="review">Review</button></form>`)
  }
  if (!value('effectiveOn') || (correction ? !value('reason').trim() : !value('description').trim() || !['in', 'out'].includes(value('direction')) || !/^[\d.,\s]+$/.test(value('amount')) || !/[1-9]/.test(value('amount')) || !methods.some(item => item.id === value('paymentMethod') && item.enabled) || (value('direction') === 'in' ? !value('receiptCategory').trim() : !categories.some(item => item.id === value('categoryId') && !item.archived)))) return errorPage('Enter a positive amount, date, concept, category and payment method, or a correction date and reason.', 422)
  const description = correction ? `Correct ${escapeHTML(movement?.description || '')}: ${escapeHTML(movement?.amount || '')}. Reason: ${escapeHTML(value('reason'))}.` : `${value('direction') === 'in' ? 'Money in' : 'Money out'}: ${escapeHTML(value('amount'))} ${escapeHTML(detail.account.currency)}. ${escapeHTML(value('description'))}.`
  const category = value('direction') === 'in' ? value('receiptCategory') : categories.find(item => item.id === value('categoryId'))?.name || ''
  const method = methods.find(item => item.id === value('paymentMethod'))?.name || ''
  const details = correction ? '' : `<p>Category: ${escapeHTML(category || 'None')}. Counterparty: ${escapeHTML(value('counterparty') || 'None')}. Support reference: ${escapeHTML(value('reference') || 'None')}. Payment method: ${escapeHTML(method || 'None')}.</p>`
  return page('Review movement', `<p>Account: ${escapeHTML(detail.account.name)}. Current balance: ${escapeHTML(detail.account.balance)}.</p><p>${description}</p><p>Date: ${escapeHTML(value('effectiveOn'))}. ${correction ? `The compensating movement reverses the original amount and will ${movement?.direction === 'in' ? 'decrease' : 'increase'} this balance.` : `The balance will ${value('direction') === 'in' ? 'increase' : 'decrease'} by this amount.`}</p>${details}<form method="post" action="${escapeHTML(accountPath)}">${hidden()}${hiddenField('expectedBalanceMinor', detail.account.balanceMinor)}${hiddenField('expectedRevision', detail.account.movementVersion)}<button name="movementAction" value="confirm">Confirm movement</button><button name="movementAction" value="edit">Edit draft</button></form>`)
})

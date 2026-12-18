import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { csrfCookieName, fetchAuthed, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'
import type { FinanceDetail, FinanceList } from './finance-accounts'

export const handleTransferForm = createServerOnlyFn(async (request: Request, workspace: string, accountId: string): Promise<Response> => {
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
  const query = new URLSearchParams()
  if (value('returnArchived') === '1') query.set('archived', '1')
  const returnPage = Number(value('returnPage'))
  if (Number.isInteger(returnPage) && returnPage > 1 && returnPage <= 10000) query.set('page', String(returnPage))
  const accountReturn = `${accountPath}${query.size ? `?${query}` : ''}#movements`
  const page = (title: string, content: string, status = 200) => retryPage({ lang: 'en', title, content, backLink: { href: escapeHTML(accountReturn), label: 'Cancel and return to account' }, viewport: 'width=device-width,initial-scale=1', status, headers })
  const keys = ['csrf', 'operationKey', 'destinationAccountId', 'amount', 'effectiveOn', 'transferId', 'reason', 'returnArchived', 'returnPage']
  const preconditions = ['expectedBalanceMinor', 'expectedRevision', 'expectedDestinationBalanceMinor', 'expectedDestinationRevision']
  const hidden = (names = keys) => names.map(key => hiddenField(key, value(key))).join('')
  const action = value('transferAction')
  const correction = value('transferId') !== ''
  const error = (message: string, status: number, unknown = false) => page('Transfer not confirmed', `<p role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(accountPath)}">${hidden()}${unknown ? hidden(preconditions) : ''}<button name="transferAction" value="${unknown ? 'confirm' : 'edit'}">${unknown ? 'Check the same request again' : 'Edit draft'}</button></form>`, status)
  const base = `/_internal/ui/v1/workspaces/${workspaceId}/finance/accounts`
  const context = { session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }
  if (action === 'confirm') {
    const expected = { expectedBalanceMinor: value('expectedBalanceMinor'), expectedRevision: value('expectedRevision'), expectedDestinationBalanceMinor: value('expectedDestinationBalanceMinor'), expectedDestinationRevision: value('expectedDestinationRevision') }
    const body = correction
      ? { effectiveOn: value('effectiveOn'), reason: value('reason'), operationKey: value('operationKey'), ...expected }
      : { destinationAccountId: value('destinationAccountId'), amount: value('amount'), effectiveOn: value('effectiveOn'), operationKey: value('operationKey'), ...expected }
    try {
      const response = await fetchAuthed(context, { path: `${base}/${encodeURIComponent(accountId)}/transfers${correction ? `/${encodeURIComponent(value('transferId'))}/corrections` : ''}`, method: 'POST', csrf, body: JSON.stringify(body) })
      if (!response.ok) {
        if (response.status >= 500) return error('The result is unknown. Check the same request before starting another.', response.status, true)
        return error(response.status === 409 ? 'An account changed or this request conflicts with an earlier request. Review the current balances and your draft.' : response.status === 422 ? 'Check the accounts, date and amount. Both accounts must use the same currency and have sufficient funds.' : 'You cannot submit this transfer. Your draft is retained.', response.status)
      }
      const result: { id?: string; sourceMovementId?: string; destinationMovementId?: string } = await response.json()
      if (!result.id || !result.sourceMovementId || !result.destinationMovementId) return error('The result is unknown. Check the same request before starting another.', 502, true)
      const destinationPath = `/workspaces/${encodeURIComponent(workspace)}/finance/accounts/${encodeURIComponent(value('destinationAccountId'))}`
      return page(correction ? 'Transfer corrected' : 'Transfer recorded', `<p role="status">${correction ? 'The compensating transfer was recorded.' : 'The transfer was recorded.'}</p><p>Transfer: ${escapeHTML(result.id)}</p><ul><li><a href="${escapeHTML(accountPath)}?movementSaved=1#movement-${encodeURIComponent(result.sourceMovementId)}">View source movement</a></li><li><a href="${escapeHTML(destinationPath)}#movement-${encodeURIComponent(result.destinationMovementId)}">View destination movement</a></li></ul>`)
    } catch { return error('The result is unknown. Check the same request before starting another.', 502, true) }
  }
  try {
    const sourceResponse = await fetchAuthed(context, { path: `${base}/${encodeURIComponent(accountId)}`, method: 'GET' })
    if (!sourceResponse.ok) return error('Source account is unavailable. Your draft is retained.', sourceResponse.status)
    const source: FinanceDetail = await sourceResponse.json()
    if (correction ? !source.canCorrectTransfer : !source.canTransfer) return error('You cannot submit this transfer. Your draft is retained.', 403)
    const movement = correction ? source.movements.find(item => item.transferId === value('transferId') && !item.corrected) : undefined
    if (correction && (!movement || movement.counterpartAccountId !== value('destinationAccountId'))) return error('This transfer cannot be corrected. Your draft is retained.', 409)
    const accounts: FinanceList['accounts'] = []
    if (!correction) {
      let currentPage = 1
      let hasNext = true
      while (hasNext) {
        const response = await fetchAuthed(context, { path: `${base}?page=${currentPage}`, method: 'GET' })
        if (!response.ok) return error('Destination accounts are unavailable. Your draft is retained.', response.status)
        const list: FinanceList = await response.json()
        accounts.push(...list.accounts.filter(account => !account.archived && account.id !== accountId && account.currency === source.account.currency))
        hasNext = list.hasNext
        currentPage++
      }
    }
    const input = (name: string, label: string, type = 'text') => `<p><label>${label} <input name="${name}" type="${type}" value="${escapeHTML(value(name))}" required></label></p>`
    if (action !== 'review') {
      const fields = correction
        ? hiddenField('transferId', value('transferId')) + hiddenField('destinationAccountId', value('destinationAccountId')) + input('effectiveOn', 'Correction date', 'date') + input('reason', 'Reason')
        : `<p><label>Destination account <select name="destinationAccountId" required><option value="">Select an account</option>${accounts.map(account => `<option value="${escapeHTML(account.id)}"${account.id === value('destinationAccountId') ? ' selected' : ''}>${escapeHTML(account.name)}</option>`).join('')}</select></label></p>${accounts.length ? '' : '<p>No other active account with the same currency is available.</p>'}${input('amount', `Amount (${escapeHTML(source.account.currency)})`)}${input('effectiveOn', 'Date', 'date')}`
      return page(correction ? 'Correct transfer' : 'Transfer funds', `<p>Source account: ${escapeHTML(source.account.name)}. Current balance: ${escapeHTML(source.account.balance)}.</p><form method="post" action="${escapeHTML(accountPath)}">${hiddenField('csrf', csrf)}${hiddenField('operationKey', value('operationKey') || crypto.randomUUID())}${hiddenField('returnArchived', value('returnArchived'))}${hiddenField('returnPage', value('returnPage'))}${fields}<button name="transferAction" value="review">Review transfer</button></form>`)
    }
    if (!value('effectiveOn') || (correction ? !value('reason').trim() : !/^[\d.,\s]+$/.test(value('amount')) || !/[1-9]/.test(value('amount')) || !accounts.some(account => account.id === value('destinationAccountId')))) return error('Select a different account with the same currency and enter a positive amount and date, or enter a correction date and reason.', 422)
    const destinationResponse = await fetchAuthed(context, { path: `${base}/${encodeURIComponent(value('destinationAccountId'))}`, method: 'GET' })
    if (!destinationResponse.ok) return error('Destination account is unavailable. Your draft is retained.', destinationResponse.status)
    const destination: FinanceDetail = await destinationResponse.json()
    if (destination.account.id === source.account.id || destination.account.currency !== source.account.currency || (!correction && destination.account.archived)) return error('Select a different active account with the same currency.', 422)
    const amount = correction ? movement?.amount || '' : `${value('amount')} ${source.account.currency}`
    const effects = correction
      ? `Original source movement: ${escapeHTML(amount)}. The correction reverses both effects: ${escapeHTML(source.account.name)} will ${movement?.direction === 'out' ? 'increase' : 'decrease'} and ${escapeHTML(destination.account.name)} will ${movement?.direction === 'out' ? 'decrease' : 'increase'} by the same amount. Reason: ${escapeHTML(value('reason'))}.`
      : `${escapeHTML(source.account.name)} will decrease by ${escapeHTML(amount)}. ${escapeHTML(destination.account.name)} will increase by ${escapeHTML(amount)}.`
    return page('Review transfer', `<p>Source: ${escapeHTML(source.account.name)}. Current balance: ${escapeHTML(source.account.balance)}.</p><p>Destination: ${escapeHTML(destination.account.name)}. Current balance: ${escapeHTML(destination.account.balance)}.</p><p>${effects}</p><p>Date: ${escapeHTML(value('effectiveOn'))}.</p><form method="post" action="${escapeHTML(accountPath)}">${hidden()}${hiddenField('expectedBalanceMinor', source.account.balanceMinor)}${hiddenField('expectedRevision', source.account.movementVersion)}${hiddenField('expectedDestinationBalanceMinor', destination.account.balanceMinor)}${hiddenField('expectedDestinationRevision', destination.account.movementVersion)}<button name="transferAction" value="confirm">Confirm transfer</button><button name="transferAction" value="edit">Edit draft</button></form>`)
  } catch { return error('Account details are unavailable. Your draft is retained.', 502) }
})

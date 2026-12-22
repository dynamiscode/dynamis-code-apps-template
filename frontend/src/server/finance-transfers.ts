import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import type { Problem } from './private-ui-types'
import type { FinanceDetail, FinanceList } from './finance-accounts'

export type TransferAccount = Pick<FinanceDetail['account'], 'id' | 'name' | 'currency' | 'balance' | 'balanceMinor' | 'movementVersion' | 'archived'>
export type TransferMovement = FinanceDetail['movements'][number]

export type TransferFormContext = {
  correction: boolean
  source: TransferAccount
  destinationAccounts: { id: string; name: string; currency: string; archived: boolean }[]
  transferId: string
  destinationAccountId: string
  movement: TransferMovement | null
  canTransfer: boolean
  canCorrectTransfer: boolean
  operationKey: string
}

export type TransferLoadErrorCode =
  | 'source-unavailable'
  | 'cannot-submit'
  | 'cannot-correct'
  | 'destinations-unavailable'

export type TransferLoadResult =
  | { status: 'ok'; context: TransferFormContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'error'; httpStatus: number; code: TransferLoadErrorCode; message: string }

export type TransferReview = {
  correction: boolean
  source: { id: string; name: string; currency: string; balance: string }
  destination: { id: string; name: string; currency: string; balance: string }
  amount: string
  effectiveOn: string
  reason: string
  movement: { id: string; amount: string; direction: 'in' | 'out'; counterpartAccountId: string } | null
  transferId: string
  destinationAccountId: string
  expectedBalanceMinor: string
  expectedRevision: string
  expectedDestinationBalanceMinor: string
  expectedDestinationRevision: string
}

export type TransferPreviewResult =
  | { status: 200; review: TransferReview; problem: null; message: null }
  | { status: number; review: null; problem: Problem | null; message: string }

export type TransferSaveResult = {
  status: number
  result: { id: string; sourceMovementId: string; destinationMovementId: string } | null
  problem: Problem | null
  uncertain: boolean
  message?: string
}

const accountsBase = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/accounts`
const accountPath = (workspace: number, accountId: string) => `${accountsBase(workspace)}/${encodeURIComponent(accountId)}`

function checkCsrf(context: { session: string | undefined; csrfCookie: string | null }, csrf: string): { status: number; review: null; problem: null; message: string } | null {
  if (!context.session) return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' }
  if (!context.csrfCookie || csrf !== context.csrfCookie) return { status: 403, review: null, problem: null, message: 'Request denied.' }
  return null
}

type AccountLoad =
  | { status: 'ok'; accounts: FinanceList['accounts'] }
  | { status: 'signed-out' }
  | { status: 'error'; httpStatus: number; message: string }

async function loadDestinationAccounts(context: PrivateUIContext, workspaceId: number, accountId: string, source: FinanceDetail): Promise<AccountLoad> {
  const accounts: FinanceList['accounts'] = []
  let currentPage = 1
  let hasNext = true
  while (hasNext) {
    const response = await fetchAuthed(context, { path: `${accountsBase(workspaceId)}?page=${currentPage}`, method: 'GET' })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (!response.ok) return { status: 'error', httpStatus: response.status, message: 'Destination accounts are unavailable. Your draft is retained.' }
    const list: FinanceList = await response.json()
    accounts.push(...list.accounts.filter(account => !account.archived && account.id !== accountId && account.currency === source.account.currency))
    hasNext = list.hasNext
    currentPage++
  }
  return { status: 'ok', accounts }
}

async function loadSource(context: PrivateUIContext, workspaceId: number, accountId: string): Promise<{ status: 'ok'; source: FinanceDetail } | { status: 'signed-out' } | { status: 'error'; httpStatus: number; message: string }> {
  const response = await fetchAuthed(context, { path: accountPath(workspaceId, accountId), method: 'GET' })
  if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
  if (!response.ok) return { status: 'error', httpStatus: response.status, message: 'Source account is unavailable. Your draft is retained.' }
  return { status: 'ok', source: await response.json() }
}

export const loadTransferForm = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string; transferId?: string }) => input)
  .handler(async ({ data, context }): Promise<TransferLoadResult> => {
    const correction = Boolean(data.transferId)
    try {
      const loaded = await loadSource(context, data.workspaceId, data.accountId)
      if (loaded.status === 'signed-out') return { status: 'signed-out' }
      if (loaded.status === 'error') return { status: 'error', httpStatus: loaded.httpStatus, code: 'source-unavailable', message: loaded.message }
      const source = loaded.source
      if (correction ? !source.canCorrectTransfer : !source.canTransfer) return { status: 'error', httpStatus: 403, code: 'cannot-submit', message: 'You cannot submit this transfer. Your draft is retained.' }
      const movement = correction ? source.movements.find(item => item.transferId === data.transferId && !item.corrected) : undefined
      if (correction && (!movement || !movement.counterpartAccountId)) return { status: 'error', httpStatus: 409, code: 'cannot-correct', message: 'This transfer cannot be corrected. Your draft is retained.' }
      let destinationAccounts: TransferFormContext['destinationAccounts'] = []
      if (!correction) {
        const destinations = await loadDestinationAccounts(context, data.workspaceId, data.accountId, source)
        if (destinations.status === 'signed-out') return { status: 'signed-out' }
        if (destinations.status === 'error') return { status: 'error', httpStatus: destinations.httpStatus, code: 'destinations-unavailable', message: destinations.message }
        destinationAccounts = destinations.accounts.map(account => ({ id: account.id, name: account.name, currency: account.currency, archived: account.archived }))
      }
      return {
        status: 'ok',
        csrf: context.csrfCookie ?? null,
        context: {
          correction,
          source: source.account,
          destinationAccounts,
          transferId: correction ? data.transferId ?? '' : '',
          destinationAccountId: correction ? movement?.counterpartAccountId ?? '' : '',
          movement: movement ?? null,
          canTransfer: source.canTransfer,
          canCorrectTransfer: source.canCorrectTransfer,
          operationKey: crypto.randomUUID(),
        },
      }
    } catch {
      if (!context.session) return { status: 'signed-out' }
      return { status: 'error', httpStatus: 502, code: 'source-unavailable', message: 'Account details are unavailable. Your draft is retained.' }
    }
  })

export const previewTransfer = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string; csrf: string; transferId: string; destinationAccountId: string; amount: string; effectiveOn: string; reason: string; operationKey: string }) => input)
  .handler(async ({ data, context }): Promise<TransferPreviewResult> => {
    const denied = checkCsrf(context, data.csrf)
    if (denied) return denied
    const correction = data.transferId !== ''
    try {
      const loaded = await loadSource(context, data.workspaceId, data.accountId)
      if (loaded.status === 'signed-out') return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' }
      if (loaded.status === 'error') return { status: loaded.httpStatus, review: null, problem: null, message: loaded.message }
      const source = loaded.source
      if (correction ? !source.canCorrectTransfer : !source.canTransfer) return { status: 403, review: null, problem: null, message: 'You cannot submit this transfer. Your draft is retained.' }
      const movement = correction ? source.movements.find(item => item.transferId === data.transferId && !item.corrected) : undefined
      if (correction && (!movement || movement.counterpartAccountId !== data.destinationAccountId)) return { status: 409, review: null, problem: null, message: 'This transfer cannot be corrected. Your draft is retained.' }
      let accounts: FinanceList['accounts'] = []
      if (!correction) {
        const destinations = await loadDestinationAccounts(context, data.workspaceId, data.accountId, source)
        if (destinations.status === 'signed-out') return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' }
        if (destinations.status === 'error') return { status: destinations.httpStatus, review: null, problem: null, message: destinations.message }
        accounts = destinations.accounts
      }
      if (!data.effectiveOn || (correction ? !data.reason.trim() : !/^[\d.,\s]+$/.test(data.amount) || !/[1-9]/.test(data.amount) || !accounts.some(account => account.id === data.destinationAccountId))) {
        return { status: 422, review: null, problem: null, message: 'Select a different account with the same currency and enter a positive amount and date, or enter a correction date and reason.' }
      }
      const destinationResponse = await fetchAuthed(context, { path: accountPath(data.workspaceId, data.destinationAccountId), method: 'GET' })
      if (destinationResponse.status === 401) { clearSessionCookies(); return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' } }
      if (!destinationResponse.ok) return { status: destinationResponse.status, review: null, problem: null, message: 'Destination account is unavailable. Your draft is retained.' }
      const destination: FinanceDetail = await destinationResponse.json()
      if (destination.account.id === source.account.id || destination.account.currency !== source.account.currency || (!correction && destination.account.archived)) {
        return { status: 422, review: null, problem: null, message: 'Select a different active account with the same currency.' }
      }
      return {
        status: 200,
        problem: null,
        message: null,
        review: {
          correction,
          source: { id: source.account.id, name: source.account.name, currency: source.account.currency, balance: source.account.balance },
          destination: { id: destination.account.id, name: destination.account.name, currency: destination.account.currency, balance: destination.account.balance },
          amount: correction ? movement?.amount || '' : `${data.amount} ${source.account.currency}`,
          effectiveOn: data.effectiveOn,
          reason: correction ? data.reason : '',
          movement: movement ? { id: movement.id, amount: movement.amount, direction: movement.direction, counterpartAccountId: movement.counterpartAccountId } : null,
          transferId: correction ? data.transferId : '',
          destinationAccountId: data.destinationAccountId,
          expectedBalanceMinor: source.account.balanceMinor,
          expectedRevision: source.account.movementVersion,
          expectedDestinationBalanceMinor: destination.account.balanceMinor,
          expectedDestinationRevision: destination.account.movementVersion,
        },
      }
    } catch {
      return { status: 502, review: null, problem: null, message: 'Account details are unavailable. Your draft is retained.' }
    }
  })

export const saveTransfer = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: {
    workspaceId: number; accountId: string; csrf: string
    transferId: string; destinationAccountId: string; amount: string; effectiveOn: string; reason: string; operationKey: string
    expectedBalanceMinor: string; expectedRevision: string; expectedDestinationBalanceMinor: string; expectedDestinationRevision: string
  }) => input)
  .handler(async ({ data, context }): Promise<TransferSaveResult> => {
    const correction = data.transferId !== ''
    const expected = {
      expectedBalanceMinor: data.expectedBalanceMinor,
      expectedRevision: data.expectedRevision,
      expectedDestinationBalanceMinor: data.expectedDestinationBalanceMinor,
      expectedDestinationRevision: data.expectedDestinationRevision,
    }
    const body = correction
      ? { effectiveOn: data.effectiveOn, reason: data.reason, operationKey: data.operationKey, ...expected }
      : { destinationAccountId: data.destinationAccountId, amount: data.amount, effectiveOn: data.effectiveOn, operationKey: data.operationKey, ...expected }
    try {
      const path = `${accountPath(data.workspaceId, data.accountId)}/transfers${correction ? `/${encodeURIComponent(data.transferId)}/corrections` : ''}`
      const outcome = await mutateAuthed<{ id?: string; sourceMovementId?: string; destinationMovementId?: string }>(context, { path, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
      if (outcome.status >= 200 && outcome.status < 300) {
        if (!outcome.result?.id || !outcome.result.sourceMovementId || !outcome.result.destinationMovementId) return { status: 502, result: null, problem: null, uncertain: true, message: 'The result is unknown. Check the same request before starting another.' }
        return { status: outcome.status, result: { id: outcome.result.id, sourceMovementId: outcome.result.sourceMovementId, destinationMovementId: outcome.result.destinationMovementId }, problem: null, uncertain: false }
      }
      if (outcome.status >= 500) return { status: outcome.status, result: null, problem: outcome.problem, uncertain: true, message: 'The result is unknown. Check the same request before starting another.' }
      return {
        status: outcome.status,
        result: null,
        problem: outcome.problem,
        uncertain: false,
        message: outcome.status === 409 ? 'An account changed or this request conflicts with an earlier request. Review the current balances and your draft.'
          : outcome.status === 422 ? 'Check the accounts, date and amount. Both accounts must use the same currency and have sufficient funds.'
          : 'You cannot submit this transfer. Your draft is retained.',
      }
    } catch {
      return { status: 502, result: null, problem: null, uncertain: true, message: 'The result is unknown. Check the same request before starting another.' }
    }
  })

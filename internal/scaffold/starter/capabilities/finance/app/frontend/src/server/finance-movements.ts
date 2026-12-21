import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import type { Problem } from './private-ui-types'
import type { FinanceDetail } from './finance-accounts'
import type { ExpenseCategoriesContext, WorkspacePaymentMethodsContext } from './private-ui-types'

export type MovementAccount = Pick<FinanceDetail['account'], 'id' | 'name' | 'currency' | 'balance' | 'balanceMinor' | 'movementVersion' | 'archived'>
export type MovementEntry = FinanceDetail['movements'][number]

export type MovementFormContext = {
  account: MovementAccount
  correction: boolean
  direction: 'in' | 'out' | ''
  canRecord: boolean
  canCorrect: boolean
  methods: WorkspacePaymentMethodsContext['methods']
  categories: ExpenseCategoriesContext['categories']
  movement: MovementEntry | null
  operationKey: string
}

export type MovementLoadErrorCode =
  | 'account-unavailable'
  | 'payment-methods-unavailable'
  | 'categories-unavailable'
  | 'cannot-record'
  | 'cannot-correct'

export type MovementLoadResult =
  | { status: 'ok'; context: MovementFormContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'error'; httpStatus: number; code: MovementLoadErrorCode; message: string }

export type MovementDraft = {
  direction: 'in' | 'out' | ''
  amount: string
  effectiveOn: string
  description: string
  categoryId: string
  receiptCategory: string
  counterparty: string
  reference: string
  paymentMethod: string
  operationKey: string
  movementId: string
  reason: string
}

export type MovementReview = {
  correction: boolean
  account: { name: string; currency: string; balance: string }
  direction: 'in' | 'out'
  amount: string
  effectiveOn: string
  description: string
  category: string
  counterparty: string
  reference: string
  paymentMethod: string
  reason: string
  movement: { id: string; description: string; amount: string; direction: 'in' | 'out' } | null
  expectedBalanceMinor: string
  expectedRevision: string
  movementId: string
}

export type MovementPreviewResult =
  | { status: 200; review: MovementReview; problem: null; message: null }
  | { status: number; review: null; problem: Problem | null; message: string }

export type MovementSaveResult = {
  status: number
  result: { id: string; transactionId: string } | null
  problem: Problem | null
  uncertain: boolean
  message?: string
}

const apiBase = (workspace: number, accountId: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/accounts/${encodeURIComponent(accountId)}`

function checkCsrf(context: { session: string | undefined; csrfCookie: string | null }, csrf: string): { status: number; review: null; problem: null; message: string } | null {
  if (!context.session) return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' }
  if (!context.csrfCookie || csrf !== context.csrfCookie) return { status: 403, review: null, problem: null, message: 'Request denied.' }
  return null
}

async function loadAccountContext(context: PrivateUIContext, workspaceId: number, accountId: string, correction: boolean, direction: 'in' | 'out' | '') {
  const accountResponse = await fetchAuthed(context, { path: apiBase(workspaceId, accountId), method: 'GET' })
  if (accountResponse.status === 401) { clearSessionCookies(); return { status: 'signed-out' as const } }
  if (!accountResponse.ok) return { status: 'error' as const, httpStatus: 403, code: 'account-unavailable' as const, message: 'Current account details are unavailable. Your draft is retained.' }
  const detail: FinanceDetail = await accountResponse.json()
  let methods: WorkspacePaymentMethodsContext['methods'] = []
  let categories: ExpenseCategoriesContext['categories'] = []
  if (!correction) {
    const methodsResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/payment-methods`, method: 'GET' })
    if (methodsResponse.status === 401) { clearSessionCookies(); return { status: 'signed-out' as const } }
    if (!methodsResponse.ok) return { status: 'error' as const, httpStatus: 403, code: 'payment-methods-unavailable' as const, message: 'Payment methods are unavailable. Your draft is retained.' }
    const methodContext: WorkspacePaymentMethodsContext = await methodsResponse.json()
    methods = methodContext.methods
    if (direction === 'out') {
      const categoriesResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`, method: 'GET' })
      if (categoriesResponse.status === 401) { clearSessionCookies(); return { status: 'signed-out' as const } }
      if (!categoriesResponse.ok) return { status: 'error' as const, httpStatus: 403, code: 'categories-unavailable' as const, message: 'Expense categories are unavailable. Your draft is retained.' }
      const categoryContext: ExpenseCategoriesContext = await categoriesResponse.json()
      categories = categoryContext.categories
    }
  }
  return { status: 'ok' as const, detail, methods, categories }
}

export const loadMovementForm = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string; direction?: 'in' | 'out'; movementId?: string }) => input)
  .handler(async ({ data, context }): Promise<MovementLoadResult> => {
    const correction = Boolean(data.movementId)
    const direction: 'in' | 'out' | '' = correction ? '' : data.direction ?? 'in'
    try {
      const loaded = await loadAccountContext(context, data.workspaceId, data.accountId, correction, direction)
      if (loaded.status === 'signed-out') return { status: 'signed-out' }
      if (loaded.status === 'error') return loaded
      const { detail, methods, categories } = loaded
      if (correction ? !detail.canCorrect : !detail.canRecord) return { status: 'error', httpStatus: 403, code: correction ? 'cannot-correct' : 'cannot-record', message: 'You cannot record this movement. Your draft is retained.' }
      const movement = correction ? detail.movements.find(item => item.id === data.movementId) : undefined
      if (correction && (!movement || movement.corrected)) return { status: 'error', httpStatus: 409, code: 'cannot-correct', message: 'This movement cannot be corrected. Your draft is retained.' }
      return {
        status: 'ok',
        csrf: context.csrfCookie ?? null,
        context: {
          account: detail.account,
          correction,
          direction,
          canRecord: detail.canRecord,
          canCorrect: detail.canCorrect,
          methods,
          categories,
          movement: movement ?? null,
          operationKey: crypto.randomUUID(),
        },
      }
    } catch {
      if (!context.session) return { status: 'signed-out' }
      return { status: 'error', httpStatus: 502, code: 'account-unavailable', message: 'Current account details are unavailable. Your draft is retained.' }
    }
  })

export const previewMovement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string; csrf: string } & MovementDraft) => input)
  .handler(async ({ data, context }): Promise<MovementPreviewResult> => {
    const denied = checkCsrf(context, data.csrf)
    if (denied) return denied
    const correction = data.movementId !== ''
    try {
      const loaded = await loadAccountContext(context, data.workspaceId, data.accountId, correction, data.direction)
      if (loaded.status === 'signed-out') return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' }
      if (loaded.status === 'error') return { status: loaded.httpStatus, review: null, problem: null, message: loaded.message }
      const { detail, methods, categories } = loaded
      if (correction ? !detail.canCorrect : !detail.canRecord) return { status: 403, review: null, problem: null, message: 'You cannot record this movement. Your draft is retained.' }
      const movement = correction ? detail.movements.find(item => item.id === data.movementId) : undefined
      if (correction && (!movement || movement.corrected)) return { status: 409, review: null, problem: null, message: 'This movement cannot be corrected. Your draft is retained.' }
      if (!data.effectiveOn || (correction ? !data.reason.trim() : !data.description.trim() || !['in', 'out'].includes(data.direction) || !/^[\d.,\s]+$/.test(data.amount) || !/[1-9]/.test(data.amount) || !methods.some(item => item.id === data.paymentMethod && item.enabled) || (data.direction === 'in' ? !data.receiptCategory.trim() : !categories.some(item => item.id === data.categoryId && !item.archived)))) {
        return { status: 422, review: null, problem: null, message: 'Enter a positive amount, date, concept, category and payment method, or a correction date and reason.' }
      }
      const direction: 'in' | 'out' = correction ? (movement?.direction === 'in' ? 'in' : 'out') : (data.direction === 'out' ? 'out' : 'in')
      const category = correction ? '' : data.direction === 'in' ? data.receiptCategory : categories.find(item => item.id === data.categoryId)?.name || ''
      const method = methods.find(item => item.id === data.paymentMethod)?.name || ''
      return {
        status: 200,
        problem: null,
        message: null,
        review: {
          correction,
          account: { name: detail.account.name, currency: detail.account.currency, balance: detail.account.balance },
          direction,
          amount: correction ? movement?.amount || '' : data.amount,
          effectiveOn: data.effectiveOn,
          description: correction ? movement?.description || '' : data.description,
          category,
          counterparty: correction ? '' : data.counterparty,
          reference: correction ? '' : data.reference,
          paymentMethod: method,
          reason: correction ? data.reason : '',
          movement: movement ? { id: movement.id, description: movement.description, amount: movement.amount, direction: movement.direction } : null,
          expectedBalanceMinor: detail.account.balanceMinor,
          expectedRevision: detail.account.movementVersion,
          movementId: correction ? movement?.id || '' : '',
        },
      }
    } catch {
      return { status: 502, review: null, problem: null, message: 'Current account details are unavailable. Your draft is retained.' }
    }
  })

export const saveMovement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string; csrf: string; expectedBalanceMinor: string; expectedRevision: string } & MovementDraft) => input)
  .handler(async ({ data, context }): Promise<MovementSaveResult> => {
    const correction = data.movementId !== ''
    if (!correction && data.direction !== 'in' && data.direction !== 'out') return { status: 400, result: null, problem: null, uncertain: false, message: 'Review the movement direction.' }
    const body = correction
      ? { effectiveOn: data.effectiveOn, reason: data.reason, operationKey: data.operationKey, expectedBalanceMinor: data.expectedBalanceMinor, expectedRevision: data.expectedRevision }
      : {
          direction: data.direction === 'out' ? 'out' : 'in', amount: data.amount, effectiveOn: data.effectiveOn, description: data.description,
          categoryId: data.direction === 'out' ? data.categoryId : '', receiptCategory: data.direction === 'in' ? data.receiptCategory : '',
          counterparty: data.counterparty, reference: data.reference, paymentMethod: data.paymentMethod, operationKey: data.operationKey,
          expectedBalanceMinor: data.expectedBalanceMinor, expectedRevision: data.expectedRevision,
        }
    try {
      const path = `${apiBase(data.workspaceId, data.accountId)}/movements${correction ? `/${encodeURIComponent(data.movementId)}/corrections` : ''}`
      const outcome = await mutateAuthed<{ id?: string; transactionId?: string }>(context, { path, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
      if (outcome.status >= 200 && outcome.status < 300) {
        if (!outcome.result?.id || !outcome.result.transactionId) return { status: 502, result: null, problem: null, uncertain: true, message: 'The result is unknown. Check the same request before starting another.' }
        return { status: outcome.status, result: { id: outcome.result.id, transactionId: outcome.result.transactionId }, problem: null, uncertain: false }
      }
      if (outcome.status >= 500) return { status: outcome.status, result: null, problem: outcome.problem, uncertain: true, message: 'The result is unknown. Check the same request before starting another.' }
      return {
        status: outcome.status,
        result: null,
        problem: outcome.problem,
        uncertain: false,
        message: outcome.status === 409 ? 'The account changed or this request conflicts with an earlier one. Review current values and your draft.'
          : outcome.status === 422 ? 'Check the amount, date and details. Money out requires sufficient funds.'
          : 'You cannot record this movement. Your draft is retained.',
      }
    } catch {
      return { status: 502, result: null, problem: null, uncertain: true, message: 'The result is unknown. Check the same request before starting another.' }
    }
  })

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import type { Problem } from './private-ui-types'
import type { components } from './private-ui-schema'

export type Debt = components['schemas']['FinanceDebt']
export type PrincipalMovement = components['schemas']['FinancePrincipalMovement']
export type DebtList = components['schemas']['FinanceDebtList']
export type DebtDetail = components['schemas']['FinanceDebtDetail']
export type DebtRepaymentPreview = components['schemas']['FinanceDebtRepaymentPreview']
type DebtRepaymentRequest = components['schemas']['FinanceDebtRepaymentRequest']
type DebtAllocationInput = components['schemas']['FinanceDebtAllocationInput']
type DebtID = components['schemas']['FinanceDebtID']

const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/debts`
const debtPath = (workspace: number, id: string) => `${base(workspace)}/${encodeURIComponent(id)}`

export type DebtsLoadResult =
  | { status: 'ok'; data: DebtList; csrf: string | null; operationKey: string }
  | { status: 'signed-out' }
  | { status: 'denied' }
export type DebtLoadResult =
  | { status: 'ok'; data: DebtDetail; csrf: string | null; operationKey: string }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadDebts = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; movements?: boolean }) => input).handler(async ({ data, context }): Promise<DebtsLoadResult> => {
  const result = await loadAuthedGet<DebtList>(context, { path: `${base(data.workspaceId)}${data.movements ? '?movements=1' : ''}`, deniedStatuses: [403], errorMessage: 'Unable to load debts' }, { onUnauthorized: () => clearSessionCookies() })
  return result.status === 'ok' ? { status: 'ok', data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
export const loadDebt = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; id: string }) => input).handler(async ({ data, context }): Promise<DebtLoadResult> => {
  const result = await loadAuthedGet<DebtDetail>(context, { path: debtPath(data.workspaceId, data.id), deniedStatuses: [403, 404], errorMessage: 'Unable to load debt' }, { onUnauthorized: () => clearSessionCookies() })
  return result.status === 'ok' ? { status: 'ok', data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})

export function debtsOptions(query: { workspaceId: number; movements?: boolean }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['finance-debts', query] as const,
    queryFn: () => loadDebts({ data: query }),
  })
}
export function debtOptions(query: { workspaceId: number; id: string }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['finance-debt', query] as const,
    queryFn: () => loadDebt({ data: query }),
  })
}

export type CreateDebtBody = {
  counterparty: string
  clientId: string
  supplierId: string
  direction: string
  principal: string
  currency: string
  startOn: string
  reason: string
  movementId: string
  operationKey: string
}

export const createDebt = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; body: CreateDebtBody }) => input)
  .handler(async ({ data, context }) =>
    mutateAuthed<DebtID>(context, { path: base(data.workspaceId), csrf: data.csrf, body: data.body }, { onUnauthorized: () => clearSessionCookies() }),
  )

export type DebtCurrent = { revision: number; outstanding: string }
export type DebtErrorCode =
  | 'session-required'
  | 'csrf-denied'
  | 'debt-unavailable'
  | 'debt-changed'
  | 'invalid-installment'
  | 'invalid-allocation'
  | 'invalid-repayment'
  | 'denied'
  | 'unknown-result'
  | 'review-unavailable'

export type DebtPreviewResult<T> = {
  status: number
  review: T | null
  problem: Problem | null
  code: DebtErrorCode | null
  message: string
  current?: DebtCurrent
}

export type DebtMutationResult<T> = {
  status: number
  result: T | null
  problem: Problem | null
  current?: DebtCurrent
}

export type InstallmentDraft = {
  installmentId?: number
  dueOn: string
  principal: string
  revision: number
  operationKey: string
}
export type AllocationCorrectionDraft = {
  repaymentId: number
  reason: string
  revision: number
  operationKey: string
  allocations: DebtAllocationInput[]
}

export type InstallmentReview = { kind: 'installment'; installmentId?: number; dueOn: string; principal: string; currency: string }
export type AllocationReview = { kind: 'allocation'; allocations: DebtAllocationInput[]; reason: string }
export type DebtReview = InstallmentReview | AllocationReview

function normalizeAllocations(input: DebtAllocationInput[] | undefined): DebtAllocationInput[] {
  return (input ?? []).filter((entry) => Number.isInteger(entry.installmentId) && entry.installmentId > 0 && typeof entry.amount === 'string' && entry.amount.trim() !== '')
    .map((entry) => ({ installmentId: entry.installmentId, amount: entry.amount }))
}

function validDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || Number.isNaN(Date.parse(`${value}T00:00:00Z`))) return false
  return new Date(`${value}T00:00:00Z`).toISOString().slice(0, 10) === value
}

function previewDenied(context: { session: string | undefined; csrfCookie: string | null }, csrf: string): { status: number; review: null; problem: null; code: DebtErrorCode; message: string } | null {
  if (!context.session) return { status: 401, review: null, problem: null, code: 'session-required', message: 'Your session ended. Sign in again before retrying.' }
  if (!context.csrfCookie || csrf !== context.csrfCookie) return { status: 403, review: null, problem: null, code: 'csrf-denied', message: 'Request denied.' }
  return null
}

async function loadDebtDetailResponse(context: PrivateUIContext, workspaceId: number, id: string): Promise<Response> {
  const response = await fetchAuthed(context, { path: debtPath(workspaceId, id), method: 'GET' })
  if (response.status === 401) clearSessionCookies()
  return response
}

async function currentDebt(context: PrivateUIContext, workspaceId: number, id: string): Promise<DebtCurrent | undefined> {
  try {
    const latest = await fetchAuthed(context, { path: debtPath(workspaceId, id), method: 'GET' })
    if (!latest.ok) return undefined
    const data: DebtDetail = await latest.json()
    return { revision: data.debt.revision, outstanding: data.debt.outstanding }
  } catch {
    return undefined
  }
}

export const previewInstallmentChange = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; debtId: string; csrf: string } & InstallmentDraft) => input)
  .handler(async ({ data, context }): Promise<DebtPreviewResult<InstallmentReview>> => {
    const denied = previewDenied(context, data.csrf)
    if (denied) return denied
    try {
      const response = await loadDebtDetailResponse(context, data.workspaceId, data.debtId)
      if (!response.ok) return { status: response.status, review: null, problem: null, code: 'debt-unavailable', message: 'The debt is unavailable.' }
      const detail: DebtDetail = await response.json()
      if (detail.debt.revision !== Number(data.revision)) return { status: 409, review: null, problem: null, code: 'debt-changed', message: 'The debt changed. Return to the debt and review the current schedule before retrying.' }
      if (!data.principal.trim() || !validDate(data.dueOn) || data.dueOn < detail.debt.startOn) return { status: 422, review: null, problem: null, code: 'invalid-installment', message: 'Enter a principal amount and a due date on or after the debt start.' }
      return { status: 200, review: { kind: 'installment', installmentId: data.installmentId, dueOn: data.dueOn, principal: data.principal, currency: detail.debt.currency }, problem: null, code: null, message: '' }
    } catch {
      return { status: 502, review: null, problem: null, code: 'review-unavailable', message: 'The review is unavailable. Keep your draft and try again.' }
    }
  })

export const previewAllocationCorrection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; debtId: string; csrf: string } & AllocationCorrectionDraft) => input)
  .handler(async ({ data, context }): Promise<DebtPreviewResult<AllocationReview>> => {
    const denied = previewDenied(context, data.csrf)
    if (denied) return denied
    try {
      const response = await loadDebtDetailResponse(context, data.workspaceId, data.debtId)
      if (!response.ok) return { status: response.status, review: null, problem: null, code: 'debt-unavailable', message: 'The debt is unavailable.' }
      const detail: DebtDetail = await response.json()
      if (detail.debt.revision !== Number(data.revision)) return { status: 409, review: null, problem: null, code: 'debt-changed', message: 'The debt changed. Return to the debt and review the current schedule before retrying.' }
      if (!data.reason.trim()) return { status: 422, review: null, problem: null, code: 'invalid-allocation', message: 'Enter a reason for the correction.' }
      return { status: 200, review: { kind: 'allocation', allocations: normalizeAllocations(data.allocations), reason: data.reason }, problem: null, code: null, message: '' }
    } catch {
      return { status: 502, review: null, problem: null, code: 'review-unavailable', message: 'The review is unavailable. Keep your draft and try again.' }
    }
  })

export const saveDebtInstallment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; debtId: string; csrf: string } & InstallmentDraft) => input)
  .handler(async ({ data, context }): Promise<DebtMutationResult<DebtID>> => {
    const path = `${debtPath(data.workspaceId, data.debtId)}/installments${data.installmentId ? `/${encodeURIComponent(String(data.installmentId))}` : ''}`
    const outcome = await mutateAuthed<DebtID>(context, { path, csrf: data.csrf, body: { dueOn: data.dueOn, principal: data.principal, revision: Number(data.revision), operationKey: data.operationKey } }, { onUnauthorized: () => clearSessionCookies() })
    return { status: outcome.status, result: outcome.result, problem: outcome.problem }
  })

export const saveAllocationCorrection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; debtId: string; csrf: string } & AllocationCorrectionDraft) => input)
  .handler(async ({ data, context }): Promise<DebtMutationResult<DebtID>> => {
    const path = `${debtPath(data.workspaceId, data.debtId)}/repayments/${encodeURIComponent(String(data.repaymentId))}/allocations`
    const outcome = await mutateAuthed<DebtID>(context, { path, csrf: data.csrf, body: { allocations: normalizeAllocations(data.allocations), reason: data.reason, revision: Number(data.revision), operationKey: data.operationKey } }, { onUnauthorized: () => clearSessionCookies() })
    return { status: outcome.status, result: outcome.result, problem: outcome.problem }
  })

export type DebtRepaymentDraft = {
  movementId: string
  amount: string
  revision: number
  operationKey: string
  allocations: DebtAllocationInput[]
}

export const previewDebtRepayment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; debtId: string; csrf: string; body: DebtRepaymentDraft }) => input)
  .handler(async ({ data, context }): Promise<DebtPreviewResult<DebtRepaymentPreview>> => {
    const body: DebtRepaymentRequest = { movementId: data.body.movementId, amount: data.body.amount, revision: Number(data.body.revision), operationKey: data.body.operationKey, allocations: normalizeAllocations(data.body.allocations) }
    const outcome = await mutateAuthed<DebtRepaymentPreview>(context, { path: `${debtPath(data.workspaceId, data.debtId)}/review`, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
    const current = outcome.status === 409 ? await currentDebt(context, data.workspaceId, data.debtId) : undefined
    if (outcome.status >= 200 && outcome.status < 300) return { status: outcome.status, review: outcome.result, problem: null, code: null, message: '', current }
    return {
      status: outcome.status,
      review: null,
      problem: outcome.problem,
      code: outcome.status === 409 ? 'debt-changed' : outcome.status === 403 ? 'denied' : outcome.status === 422 ? 'invalid-repayment' : outcome.status >= 500 ? 'unknown-result' : null,
      message: '',
      current,
    }
  })

export const recordDebtRepayment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; debtId: string; csrf: string; body: DebtRepaymentDraft }) => input)
  .handler(async ({ data, context }): Promise<DebtMutationResult<DebtID>> => {
    const body: DebtRepaymentRequest = { movementId: data.body.movementId, amount: data.body.amount, revision: Number(data.body.revision), operationKey: data.body.operationKey, allocations: normalizeAllocations(data.body.allocations) }
    const outcome = await mutateAuthed<DebtID>(context, { path: `${debtPath(data.workspaceId, data.debtId)}/repayments`, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
    const current = outcome.status === 409 ? await currentDebt(context, data.workspaceId, data.debtId) : undefined
    return { status: outcome.status, result: outcome.result, problem: outcome.problem, current }
  })

import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, mutateAuthed } from './private-ui'
import type { Problem } from './private-ui-types'

export type PrincipalMovementReview = {
  account: { name: string; currency: string; balance: string; balanceMinor: string; movementVersion: string }
  direction: string
  amount: string
  effectiveOn: string
  reference: string
  reason: string
}

export type PrincipalPreviewResult =
  | { status: 200; review: PrincipalMovementReview; problem: null; message: null }
  | { status: number; review: null; problem: Problem | null; message: string }

export type PrincipalSaveResult = {
  status: number
  result: { id: string } | null
  problem: Problem | null
  uncertain: boolean
  message?: string
}

function checkCsrf(context: { session: string | undefined; csrfCookie: string | null }, csrf: string): { status: number; review: null; problem: null; message: string } | null {
  if (!context.session) return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' }
  if (!context.csrfCookie || csrf !== context.csrfCookie) return { status: 403, review: null, problem: null, message: 'Request denied.' }
  return null
}

export const previewPrincipalMovement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; accountId: string; direction: string; amount: string; effectiveOn: string; reference: string; reason: string; operationKey: string }) => input)
  .handler(async ({ data, context }): Promise<PrincipalPreviewResult> => {
    const denied = checkCsrf(context, data.csrf)
    if (denied) return denied
    try {
      const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts/${encodeURIComponent(data.accountId)}`, method: 'GET' })
      if (response.status === 401) { clearSessionCookies(); return { status: 401, review: null, problem: null, message: 'Your session ended. Sign in again before retrying.' } }
      if (!response.ok) return { status: response.status, review: null, problem: null, message: 'The account is unavailable. Keep your draft and choose an authorized account.' }
      const detail: { account: { name: string; currency: string; balance: string; balanceMinor: string; movementVersion: string } } = await response.json()
      return {
        status: 200,
        problem: null,
        message: null,
        review: {
          account: { name: detail.account.name, currency: detail.account.currency, balance: detail.account.balance, balanceMinor: detail.account.balanceMinor, movementVersion: detail.account.movementVersion },
          direction: data.direction,
          amount: data.amount,
          effectiveOn: data.effectiveOn,
          reference: data.reference,
          reason: data.reason,
        },
      }
    } catch {
      return { status: 502, review: null, problem: null, message: 'The review is unavailable. Keep your draft and try again.' }
    }
  })

export const savePrincipalMovement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; accountId: string; direction: string; amount: string; effectiveOn: string; reference: string; reason: string; operationKey: string; expectedBalanceMinor: string; expectedRevision: string }) => input)
  .handler(async ({ data, context }): Promise<PrincipalSaveResult> => {
    const body = { accountId: data.accountId, direction: data.direction, amount: data.amount, effectiveOn: data.effectiveOn, reference: data.reference, reason: data.reason, operationKey: data.operationKey, expectedBalanceMinor: data.expectedBalanceMinor, expectedRevision: data.expectedRevision }
    try {
      const outcome = await mutateAuthed<{ id: string }>(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/debts/movements`, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
      if (outcome.status >= 200 && outcome.status < 300) return { status: outcome.status, result: outcome.result, problem: null, uncertain: false }
      if (outcome.status >= 500) return { status: outcome.status, result: null, problem: outcome.problem, uncertain: true, message: 'The movement result is unknown. Retry the same operation.' }
      return {
        status: outcome.status,
        result: null,
        problem: outcome.problem,
        uncertain: false,
        message: outcome.status === 409 ? 'The account changed. Review its current balance before trying again.'
          : outcome.status === 403 ? 'You cannot record this movement or access its related records.'
          : outcome.status === 422 ? 'Check the account, amount, date and reference.'
          : 'The movement result is unknown. Retry the same operation.',
      }
    } catch {
      return { status: 502, result: null, problem: null, uncertain: true, message: 'The movement result is unknown. Retry the same operation.' }
    }
  })

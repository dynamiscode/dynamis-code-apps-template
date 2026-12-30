import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import type { MutationOutcome } from './private-ui-types'

export type ReviewCase = { id: string; clientId: string; clientName?: string; assigneeId: string; sourceId: string | null; reason: string; nextAction: string; createdAt: string; resolution: string; resolvedAt: string }
export type ReviewQueue = { cases: ReviewCase[]; page: number; members: { id: string; email: string }[]; eligibleAssignees: { id: string; email: string }[]; currentUserId: string; canCreate: boolean }
export type ReviewDetail = { case: ReviewCase; canResolve: boolean; sourcePage: number; assigneeName: string; currentUserId: string }

type Query = { workspaceId: number; status: string; assigneeId: string; clientId: string; page: number }
const base = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/review-cases`

export const loadReviewQueue = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: Query) => input)
  .handler(async ({ data, context }) => {
    const query = new URLSearchParams({ status: data.status, page: String(data.page) })
    if (data.assigneeId) query.set('assigneeId', data.assigneeId)
    if (data.clientId) query.set('clientId', data.clientId)
    const result = await loadAuthedGet<ReviewQueue>(context, { path: `${base(data.workspaceId)}?${query}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load review cases' }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    return { status: 'ok' as const, queue: result.data, csrf: context.csrfCookie, requestKey: crypto.randomUUID() }
  })

export const loadReviewDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; caseId: string }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<ReviewDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.caseId)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load review case' }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    return { status: 'ok' as const, detail: result.data, csrf: context.csrfCookie, requestKey: crypto.randomUUID() }
  })

export function reviewQueueOptions(input: Query) {
  return queryOptions({ queryKey: ['review-cases', input] as const, queryFn: () => loadReviewQueue({ data: input }), staleTime: 0 })
}
export function reviewDetailOptions(input: { workspaceId: number; caseId: string }) {
  return queryOptions({ queryKey: ['review-case', input] as const, queryFn: () => loadReviewDetail({ data: input }), staleTime: 0 })
}

export type CreateReviewCaseRequest = { clientId: string; assigneeId: string; sourceId: string; reason: string; nextAction: string; requestKey: string }
export type ResolveReviewCaseRequest = { note: string; requestKey: string }

export const createReviewCase = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; body: CreateReviewCaseRequest }) => input)
  .handler(({ data, context }): Promise<MutationOutcome<ReviewCase>> =>
    mutateAuthed<ReviewCase>(context, { path: base(data.workspaceId), csrf: data.csrf, body: data.body }, { onUnauthorized: () => clearSessionCookies() }),
  )

export const resolveReviewCase = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; caseId: string; csrf: string; body: ResolveReviewCaseRequest }) => input)
  .handler(({ data, context }): Promise<MutationOutcome<ReviewCase>> =>
    mutateAuthed<ReviewCase>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.caseId)}/resolve`, csrf: data.csrf, body: data.body }, { onUnauthorized: () => clearSessionCookies() }),
  )

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { DueActionMutationResult, DueActionsContext, Problem } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type DueActionsLoadResult =
  | { status: 'ok'; queue: DueActionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type DueActionsFilter = '' | 'overdue' | 'today' | 'upcoming' | 'undated' | 'completed'

export type DueActionOperation = 'complete' | 'reschedule' | 'reopen'

const actionsBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/actions`

export const loadDueActions = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; filter: DueActionsFilter; owner: string; page: number }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<DueActionsLoadResult> => {
    const query = new URLSearchParams()
    if (data.filter) query.set('filter', data.filter)
    if (data.owner) query.set('owner', data.owner)
    if (data.page > 1) query.set('page', String(data.page))
    const suffix = query.toString() ? `?${query}` : ''
    const response = await privateUIFetch({
      path: `${actionsBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    // 403 (member without engagements:read) and 404 (non-member concealed by
    // Go) are the one denied state; no queue data accompanies either.
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the action queue')
    }
    return {
      status: 'ok',
      queue: (await response.json()) as DueActionsContext,
      csrf: context.csrfCookie,
    }
  })

export type WorkspaceDueActionsQuery = {
  workspaceId: number
  filter: DueActionsFilter
  owner: string
  page: number
}

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no DueActionsContext exists
// for them, so none is fabricated.
export type WorkspaceDueActionsView =
  | { status: 'ok'; queue: DueActionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated filter/owner/page identity only; the
// query input holds no session/CSRF/token values (those stay server-side).
export function workspaceDueActionsOptions(query: WorkspaceDueActionsQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'workspace-due-actions',
      {
        workspaceId: query.workspaceId,
        filter: query.filter,
        owner: query.owner,
        page: query.page,
      },
    ] as const,
    queryFn: () => loadDueActions({ data: query }),
    select: (result): WorkspaceDueActionsView =>
      result.status === 'ok'
        ? { status: 'ok', queue: result.queue, csrf: result.csrf }
        : result,
  })
}

export type DueActionOutcome =
  | { status: number; result: DueActionMutationResult | null; problem: Problem | null }

export const mutateDueAction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: {
      workspaceId: number
      operation: DueActionOperation
      engagementId: string
      version: number
      dueDate?: string
      historyId?: number
      csrf: string
    }) => input,
  )
  .handler(async ({ data, context }): Promise<DueActionOutcome> => {
    const response = await privateUIFetch({
      path: `${actionsBase(data.workspaceId)}/${data.operation}`,
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify({
        engagementId: data.engagementId,
        version: data.version,
        dueDate: data.dueDate,
        historyId: data.historyId,
      }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) {
      return {
        status: response.status,
        result: null,
        problem: ((await readProblem(response)) ?? null) as Problem | null,
      }
    }
    return {
      status: response.status,
      result: (await response.json()) as DueActionMutationResult,
      problem: null,
    }
  })

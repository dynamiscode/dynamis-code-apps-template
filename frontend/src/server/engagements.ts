import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  BulkMoveEngagementsRequest,
  BulkMoveEngagementsResult,
  EngagementsContext,
  EngagementItem,
  Problem,
} from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceEngagementsLoadResult =
  | { status: 'ok'; engagements: EngagementsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type WorkspaceEngagementsQuery = {
  workspaceId: number
  q?: string
  stage?: string
  assignee?: string
  sort?: string
  direction?: string
  page?: number
}

const engagementsBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements`

export const loadWorkspaceEngagements = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: WorkspaceEngagementsQuery) => input)
  .handler(async ({ data, context }): Promise<WorkspaceEngagementsLoadResult> => {
    const params = new URLSearchParams()
    for (const key of ['q', 'stage', 'assignee', 'sort', 'direction'] as const) {
      if (data[key]) params.set(key, data[key] as string)
    }
    if (data.page) params.set('page', String(data.page))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const response = await privateUIFetch({
      path: `${engagementsBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    // 403 (member without engagements:read) and 404 (non-member concealed
    // by Go) are the one denied state; no engagement data accompanies either.
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load engagements')
    }
    return {
      status: 'ok',
      engagements: (await response.json()) as EngagementsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no EngagementsContext exists
// for them, so none is fabricated; guards above each use stay as they were.
export type WorkspaceEngagementsView =
  | {
      status: 'ok'
      context: EngagementsContext
      csrf: string | null
      rows: EngagementItem[]
      total: number
      page: number
      limit: number
    }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated list identity only; the query
// input holds no session/CSRF/token values (those stay server-side in the fn).
export function workspaceEngagementsOptions(query: WorkspaceEngagementsQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'workspace-engagements',
      {
        workspaceId: query.workspaceId,
        q: query.q,
        stage: query.stage,
        assignee: query.assignee,
        sort: query.sort,
        direction: query.direction,
        page: query.page,
      },
    ] as const,
    queryFn: () => loadWorkspaceEngagements({ data: query }),
    select: (result): WorkspaceEngagementsView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.engagements,
            csrf: result.csrf,
            rows: result.engagements.engagements,
            total: result.engagements.total,
            page: result.engagements.page,
            limit: result.engagements.limit,
          }
        : result,
  })
}

export type BulkMoveEngagementsOutcome = {
  status: number
  result: BulkMoveEngagementsResult | null
  problem: Problem | null
}

export const bulkMoveWorkspaceEngagements = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: BulkMoveEngagementsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<BulkMoveEngagementsOutcome> => {
    const { workspaceId, csrf, ...body } = data
    const response = await privateUIFetch({
      path: `${engagementsBase(workspaceId)}/bulk-move`,
      method: 'POST',
      session: context.session,
      csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return {
      status: response.status,
      result: (await response.json()) as BulkMoveEngagementsResult,
      problem: null,
    }
  })

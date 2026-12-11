import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { EngagementBoardContext, EngagementBoardMoveResult, Problem } from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type EngagementBoardLoadResult =
  | { status: 'ok'; board: EngagementBoardContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type EngagementBoardKind = 'open' | 'won' | 'lost'

const boardBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/board`

export const loadEngagementBoard = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; kind: EngagementBoardKind }) => input)
  .handler(async ({ data, context }): Promise<EngagementBoardLoadResult> => {
    // 403 (member without engagements:read) and 404 (non-member concealed by
    // Go) are the one denied state; no board data accompanies either.
    const result = await loadPrivateGet<EngagementBoardContext>(
      () =>
        privateUIFetch({
          path: `${boardBase(data.workspaceId)}?kind=${encodeURIComponent(data.kind)}`,
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load the engagement board',
      },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      board: result.data,
      csrf: context.csrfCookie,
    }
  })

export type EngagementBoardQuery = {
  workspaceId: number
  kind: EngagementBoardKind
}

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result (the board's optimistic move snapshots/rolls back
// EngagementBoardLoadResult values directly); select derives this view on
// every read (loader query() and useSuspenseQuery alike), so server and
// client render the same view. signed-out/denied stay bare discriminants:
// no EngagementBoardContext exists for them, so none is fabricated.
export type EngagementBoardView =
  | { status: 'ok'; board: EngagementBoardContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated kind only; the query input holds no
// session/CSRF/token values (those stay server-side in the fn).
export function engagementBoardOptions(query: EngagementBoardQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'engagement-board',
      {
        workspaceId: query.workspaceId,
        kind: query.kind,
      },
    ] as const,
    queryFn: () => loadEngagementBoard({ data: query }),
    select: (result): EngagementBoardView =>
      result.status === 'ok'
        ? { status: 'ok', board: result.board, csrf: result.csrf }
        : result,
  })
}

export type EngagementBoardMoveOutcome =
  | { status: number; result: EngagementBoardMoveResult | null; problem: Problem | null }

export const moveEngagementBoardItem = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: {
      workspaceId: number
      engagementId: string
      stageId: string
      expectedStageId: string
      csrf: string
    }) => input,
  )
  .handler(async ({ data, context }): Promise<EngagementBoardMoveOutcome> =>
    privateMutation<EngagementBoardMoveResult>(
      () =>
        privateUIFetch({
          path: `${boardBase(data.workspaceId)}/move`,
          method: 'POST',
          session: context.session,
          csrf: data.csrf,
          origin: context.origin,
          requestId: context.requestId,
          body: JSON.stringify({
            engagementId: data.engagementId,
            stageId: data.stageId,
            expectedStageId: data.expectedStageId,
          }),
        }),
      { onUnauthorized: () => clearSessionCookies() },
    ),
  )

import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { EngagementBoardContext, EngagementBoardMoveResult, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type EngagementBoardLoadResult =
  | { status: 'ok'; board: EngagementBoardContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type EngagementBoardKind = 'open' | 'won' | 'lost'

const boardBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/board`

export const loadEngagementBoard = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; kind: EngagementBoardKind }) => input)
  .handler(async ({ data }): Promise<EngagementBoardLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `${boardBase(data.workspaceId)}?kind=${encodeURIComponent(data.kind)}`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    // 403 (member without engagements:read) and 404 (non-member concealed by
    // Go) are the one denied state; no board data accompanies either.
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the engagement board')
    }
    return {
      status: 'ok',
      board: (await response.json()) as EngagementBoardContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type EngagementBoardMoveOutcome =
  | { status: number; result: EngagementBoardMoveResult | null; problem: Problem | null }

export const moveEngagementBoardItem = createServerFn({ method: 'POST' })
  .validator(
    (input: {
      workspaceId: number
      engagementId: string
      stageId: string
      expectedStageId: string
      csrf: string
    }) => input,
  )
  .handler(async ({ data }): Promise<EngagementBoardMoveOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${boardBase(data.workspaceId)}/move`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({
        engagementId: data.engagementId,
        stageId: data.stageId,
        expectedStageId: data.expectedStageId,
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
      result: (await response.json()) as EngagementBoardMoveResult,
      problem: null,
    }
  })

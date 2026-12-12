import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  BulkMoveEngagementsRequest,
  BulkMoveEngagementsResult,
  EngagementsContext,
  Problem,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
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

export const loadWorkspaceEngagements = createServerFn({ method: 'GET' })
  .validator((input: WorkspaceEngagementsQuery) => input)
  .handler(async ({ data }): Promise<WorkspaceEngagementsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const params = new URLSearchParams()
    for (const key of ['q', 'stage', 'assignee', 'sort', 'direction'] as const) {
      if (data[key]) params.set(key, data[key] as string)
    }
    if (data.page) params.set('page', String(data.page))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const response = await privateUIFetch({
      path: `${engagementsBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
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
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type BulkMoveEngagementsOutcome = {
  status: number
  result: BulkMoveEngagementsResult | null
  problem: Problem | null
}

export const bulkMoveWorkspaceEngagements = createServerFn({ method: 'POST' })
  .validator((input: BulkMoveEngagementsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<BulkMoveEngagementsOutcome> => {
    const { workspaceId, csrf, ...body } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${engagementsBase(workspaceId)}/bulk-move`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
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

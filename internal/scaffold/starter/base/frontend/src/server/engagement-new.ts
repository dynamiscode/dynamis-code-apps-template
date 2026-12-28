import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateNewEngagementRequest,
  CreateNewEngagementResult,
  NewEngagementContext,
  NewEngagementValidationProblem,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'
import { applyWorkspaceTerms } from '../lib/workspace-terms'

export type NewEngagementLoadResult =
  | { status: 'ok'; context: NewEngagementContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type NewEngagementQuery = { workspaceId: number; client?: string; q?: string; page?: number }

const newEngagementPath = (workspaceId: number, query?: NewEngagementQuery) => {
  const params = new URLSearchParams()
  if (query?.client) params.set('client', query.client)
  if (query?.q) params.set('q', query.q)
  if (query?.page) params.set('page', String(query.page))
  const suffix = params.toString()
  return `/_internal/ui/v1/workspaces/${workspaceId}/engagements/new${suffix ? `?${suffix}` : ''}`
}

export const loadNewEngagement = createServerFn({ method: 'GET' })
  .validator((input: NewEngagementQuery) => input)
  .handler(async ({ data }): Promise<NewEngagementLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: newEngagementPath(data.workspaceId, data),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load new engagement')
    }
    return {
      status: 'ok',
      context: (await response.json()) as NewEngagementContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type NewEngagementOutcome =
  | { status: number; result: CreateNewEngagementResult | null; problem: NewEngagementValidationProblem | null }

export const createNewEngagement = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateNewEngagementRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<NewEngagementOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const session = getCookies()[sessionCookieName]
    if (!session) return { status: 401, result: null, problem: null }
    const response = await privateUIFetch({
      path: newEngagementPath(data.workspaceId),
      method: 'POST',
      session,
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return {
        status: response.status,
        result: null,
        problem: ((await readProblem(response)) ?? null) as NewEngagementValidationProblem | null,
      }
    return {
      status: response.status,
      result: (await response.json()) as CreateNewEngagementResult,
      problem: null,
    }
  })

import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { DueActionMutationResult, DueActionsContext, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type DueActionsLoadResult =
  | { status: 'ok'; queue: DueActionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type DueActionsFilter = '' | 'overdue' | 'today' | 'upcoming' | 'undated' | 'completed'

export type DueActionOperation = 'complete' | 'reschedule' | 'reopen'

const actionsBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/actions`

export const loadDueActions = createServerFn({ method: 'GET' })
  .validator(
    (input: { workspaceId: number; filter: DueActionsFilter; owner: string; page: number }) =>
      input,
  )
  .handler(async ({ data }): Promise<DueActionsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const query = new URLSearchParams()
    if (data.filter) query.set('filter', data.filter)
    if (data.owner) query.set('owner', data.owner)
    if (data.page > 1) query.set('page', String(data.page))
    const suffix = query.toString() ? `?${query}` : ''
    const response = await privateUIFetch({
      path: `${actionsBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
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
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type DueActionOutcome =
  | { status: number; result: DueActionMutationResult | null; problem: Problem | null }

export const mutateDueAction = createServerFn({ method: 'POST' })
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
  .handler(async ({ data }): Promise<DueActionOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${actionsBase(data.workspaceId)}/${data.operation}`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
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

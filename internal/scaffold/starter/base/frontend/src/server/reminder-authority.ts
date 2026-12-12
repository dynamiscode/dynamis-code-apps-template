import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Problem, ReminderAuthorityContext, UpdateReminderAuthorityRequest } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ReminderAuthorityLoadResult =
  | { status: 'ok'; context: ReminderAuthorityContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

const reminderPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/reminder-authority`

export const loadWorkspaceReminderAuthority = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<ReminderAuthorityLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: reminderPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'unavailable' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load reminder delivery settings')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ReminderAuthorityContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type UpdateReminderAuthorityResult = { status: number; context: ReminderAuthorityContext | null; problem: Problem | null }

export const updateWorkspaceReminderAuthority = createServerFn({ method: 'POST' })
  .validator((input: UpdateReminderAuthorityRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateReminderAuthorityResult> => {
    const { workspaceId, csrf, ...body } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: reminderPath(workspaceId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, context: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, context: (await response.json()) as ReminderAuthorityContext, problem: null }
  })

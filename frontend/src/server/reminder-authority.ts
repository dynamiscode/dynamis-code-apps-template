import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { Problem, ReminderAuthorityContext, UpdateReminderAuthorityRequest } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ReminderAuthorityLoadResult =
  | { status: 'ok'; context: ReminderAuthorityContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

const reminderPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/reminder-authority`

export const loadWorkspaceReminderAuthority = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<ReminderAuthorityLoadResult> => {
    const response = await privateUIFetch({
      path: reminderPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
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
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceReminderAuthorityView =
  | { status: 'ok'; context: ReminderAuthorityContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspaceReminderAuthorityOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-reminder-authority', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceReminderAuthority({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceReminderAuthorityView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type UpdateReminderAuthorityResult = { status: number; context: ReminderAuthorityContext | null; problem: Problem | null }

export const updateWorkspaceReminderAuthority = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateReminderAuthorityRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateReminderAuthorityResult> => {
    const { workspaceId, csrf, ...body } = data
    const response = await privateUIFetch({
      path: reminderPath(workspaceId),
      method: 'POST',
      session: context.session,
      csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, context: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, context: (await response.json()) as ReminderAuthorityContext, problem: null }
  })

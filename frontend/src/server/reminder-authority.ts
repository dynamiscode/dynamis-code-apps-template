import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { Problem, ReminderAuthorityContext, UpdateReminderAuthorityRequest } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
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
    const result = await loadAuthedGet<ReminderAuthorityContext, false, { status: 'unavailable' }>(
      context,
      {
        path: reminderPath(data.workspaceId),
        deniedStatuses: [403],
        mapStatus: (status) => (status === 404 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load reminder delivery settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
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
    const outcome = await mutateAuthed<ReminderAuthorityContext>(
      context,
      { path: reminderPath(workspaceId), csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, context: outcome.result, problem: outcome.problem }
  })

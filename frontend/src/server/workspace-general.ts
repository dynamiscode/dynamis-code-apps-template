import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type { Problem, UpdateWorkspaceGeneralSettingsRequest, UpdateWorkspaceNotificationPreferenceRequest, WorkspaceGeneralSettings } from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceGeneralLoadResult =
  | { status: 'ok'; general: WorkspaceGeneralSettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceGeneralSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceGeneralLoadResult> => {
    const result = await loadPrivateGet<WorkspaceGeneralSettings>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/general`,
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace general settings',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', general: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceGeneralSettingsView =
  | { status: 'ok'; general: WorkspaceGeneralSettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only; key/input hold no session/CSRF/token values.
export function workspaceGeneralSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-general-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceGeneralSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceGeneralSettingsView =>
      result.status === 'ok'
        ? { status: 'ok', general: result.general, csrf: result.csrf }
        : result,
  })
}

export type UpdateWorkspaceGeneralResult = { status: number; general: WorkspaceGeneralSettings | null; problem: Problem | null }

async function patchGeneral(path: string, body: UpdateWorkspaceGeneralSettingsRequest | UpdateWorkspaceNotificationPreferenceRequest, csrf: string): Promise<UpdateWorkspaceGeneralResult> {
  const outcome = await privateMutation<WorkspaceGeneralSettings>(
    () =>
      privateUIFetch({
        path,
        method: 'PATCH',
        session: getCookies()[sessionCookieName],
        csrf,
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify(body),
      }),
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { status: outcome.status, general: outcome.result, problem: outcome.problem }
}

export const updateWorkspaceGeneralSettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceGeneralSettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(`/_internal/ui/v1/workspaces/${workspaceId}/settings/general`, body, csrf)
  })

export const updateWorkspaceGeneralNotificationPreference = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceNotificationPreferenceRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(`/_internal/ui/v1/workspaces/${workspaceId}/settings/general/notification-preferences`, body, csrf)
  })

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { PostSelectView, Problem, UpdateWorkspaceGeneralSettingsRequest, UpdateWorkspaceNotificationPreferenceRequest, UpdateWorkspaceTerminologyRequest, WorkspaceGeneralSettings } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceGeneralLoadResult = PostSelectView<{ general: WorkspaceGeneralSettings; csrf: string | null }>

export const loadWorkspaceGeneralSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceGeneralLoadResult> => {
    const result = await loadAuthedGet<WorkspaceGeneralSettings>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/general`,
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace general settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', general: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceGeneralSettingsView = PostSelectView<{ general: WorkspaceGeneralSettings; csrf: string | null }>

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

async function patchGeneral(context: PrivateUIContext, path: string, body: UpdateWorkspaceGeneralSettingsRequest | UpdateWorkspaceNotificationPreferenceRequest | UpdateWorkspaceTerminologyRequest, csrf: string): Promise<UpdateWorkspaceGeneralResult> {
  const outcome = await mutateAuthed<WorkspaceGeneralSettings>(
    context,
    { path, method: 'PATCH', csrf, body },
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { status: outcome.status, general: outcome.result, problem: outcome.problem }
}

export const updateWorkspaceGeneralSettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceGeneralSettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(context, `/_internal/ui/v1/workspaces/${workspaceId}/settings/general`, body, csrf)
  })

export const updateWorkspaceGeneralNotificationPreference = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceNotificationPreferenceRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(context, `/_internal/ui/v1/workspaces/${workspaceId}/settings/general/notification-preferences`, body, csrf)
  })

export const updateWorkspaceGeneralTerminology = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceTerminologyRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateWorkspaceGeneralResult> => {
    const { workspaceId, csrf, ...body } = data
    return patchGeneral(context, `/_internal/ui/v1/workspaces/${workspaceId}/settings/general/terminology`, body, csrf)
  })

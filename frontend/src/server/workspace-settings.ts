import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { WorkspaceSettingsLanding } from './private-ui-types'
import { loadPrivateGet, privateUIFetch } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceSettingsLoadResult =
  | { status: 'ok'; landing: WorkspaceSettingsLanding }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceSettingsLoadResult> => {
    const result = await loadPrivateGet<WorkspaceSettingsLanding>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings`,
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace settings',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', landing: result.data }
  })

// QUERY-11: component-facing shape after select. Cache stores raw load
// result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceSettingsView =
  | { status: 'ok'; workspaceId: number; workspaceName: string; role: string; features: WorkspaceSettingsLanding['features']; permissions: string[] }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only; key/input hold no session/CSRF/token values.
export function workspaceSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceSettingsView =>
      result.status === 'ok' ? { status: 'ok', ...result.landing } : result,
  })
}

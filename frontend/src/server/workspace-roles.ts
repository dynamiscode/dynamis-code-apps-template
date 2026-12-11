import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { WorkspaceRolesContext, WorkspaceRoleSummary } from './private-ui-types'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceRolesLoadResult =
  | { status: 'ok'; roles: WorkspaceRolesContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export const loadWorkspaceRoles = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceRolesLoadResult> => {
    const result = await loadAuthedGet<WorkspaceRolesContext, false, { status: 'unavailable' }>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/roles`,
        deniedStatuses: [403],
        mapStatus: (status) => (status === 404 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load the roles list',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', roles: result.data }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/unavailable stay bare discriminants: no
// WorkspaceRolesContext exists for them, so none is fabricated.
export type WorkspaceRolesView =
  | {
      status: 'ok'
      context: WorkspaceRolesContext
      roles: WorkspaceRoleSummary[]
      canCreate: boolean
      workspaceId: number
    }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspaceRolesOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-roles', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceRoles({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceRolesView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.roles,
            roles: result.roles.roles,
            canCreate: result.roles.canCreate,
            workspaceId: result.roles.workspaceId,
          }
        : result,
  })
}

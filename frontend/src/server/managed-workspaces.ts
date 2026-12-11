import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { ManagedWorkspacesOverview } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ManagedWorkspacesLoadResult =
  | { status: 'ok'; overview: ManagedWorkspacesOverview }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadManagedWorkspaces = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<ManagedWorkspacesLoadResult> => {
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/managed-workspaces`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load managed workspaces')
    }
    return { status: 'ok', overview: (await response.json()) as ManagedWorkspacesOverview }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no overview exists for them.
export type ManagedWorkspacesView =
  | { status: 'ok'; overview: ManagedWorkspacesOverview; invitations: ManagedWorkspacesOverview['invitations'] }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId only; the query input holds no
// session/CSRF/token values (those stay server-side in the fn).
export function managedWorkspacesOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['managed-workspaces', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadManagedWorkspaces({ data: { workspaceId: query.workspaceId } }),
    select: (result): ManagedWorkspacesView =>
      result.status === 'ok'
        ? { status: 'ok', overview: result.overview, invitations: result.overview.invitations }
        : result,
  })
}

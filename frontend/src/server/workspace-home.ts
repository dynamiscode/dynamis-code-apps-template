import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { WorkspaceHome } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceHomeLoadResult =
  | { status: 'ok'; home: WorkspaceHome }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceHome = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceHomeLoadResult> => {
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/home`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace home')
    }
    return { status: 'ok', home: (await response.json()) as WorkspaceHome }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no WorkspaceHome exists.
export type WorkspaceHomeView =
  | { status: 'ok'; home: WorkspaceHome }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/10/14/17: shared key+fn for loader prefetch and component
// suspense read. Server identity is workspaceId only (loader input has no
// filters/page); key holds no session/CSRF/token values.
export function workspaceHomeOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-home', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceHome({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceHomeView =>
      result.status === 'ok' ? { status: 'ok', home: result.home } : result,
  })
}

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { WorkspaceSettingsLanding } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceSettingsLoadResult =
  | { status: 'ok'; landing: WorkspaceSettingsLanding }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceSettingsLoadResult> => {
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace settings')
    }
    return { status: 'ok', landing: (await response.json()) as WorkspaceSettingsLanding }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Server identity is workspaceId only; key/input hold no session/CSRF/token values.
export function workspaceSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the router-wide cache across navigations.
    staleTime: 0,
    queryKey: ['workspace-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceSettings({ data: { workspaceId: query.workspaceId } }),
  })
}

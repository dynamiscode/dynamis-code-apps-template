import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { ManagementPresetsContext } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ManagementPresetsLoadResult =
  | { status: 'ok'; presets: ManagementPresetsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadManagementPresets = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; preset?: string }) => input)
  .handler(async ({ data, context }): Promise<ManagementPresetsLoadResult> => {
    const ref = data.preset ? `?preset=${encodeURIComponent(data.preset)}` : ''
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/managed-workspaces/presets${ref}`,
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
      throw new Error(problem?.detail ?? 'Unable to load management presets')
    }
    return { status: 'ok', presets: (await response.json()) as ManagementPresetsContext }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type ManagementPresetsView =
  | { status: 'ok'; presets: ManagementPresetsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated preset identity only; no
// session/CSRF/token values.
export function managementPresetsOptions(query: { workspaceId: number; preset?: string }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['management-presets', { workspaceId: query.workspaceId, preset: query.preset }] as const,
    queryFn: () => loadManagementPresets({ data: { workspaceId: query.workspaceId, preset: query.preset } }),
    select: (result): ManagementPresetsView =>
      result.status === 'ok' ? { status: 'ok', presets: result.presets } : result,
  })
}

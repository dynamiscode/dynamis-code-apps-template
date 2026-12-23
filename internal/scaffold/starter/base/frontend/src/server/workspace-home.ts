import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  PostSelectView,
  WorkspaceHome,
  WorkspaceHomeExtras,
  WorkspaceNextBooking,
} from './private-ui-types'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

// Additive dashboard extras (null = unknown/unavailable): the home payload
// itself carries no client/engagement totals, file count, money totals, or
// upcoming booking. The deferred extras endpoint reads each section with a
// bounded query and degrades denied/unavailable sections to null; null never
// reads as zero and never a fabricated number.
//  - fileCount: FilesListContext.total at limit=1.
//  - moneyMonth: server-aggregated summary for the current UTC month.
//  - nextBooking: the next authorized booked appointment.
export type WorkspaceHomeMoneyMonth = NonNullable<WorkspaceHomeExtras['moneyMonth']>

export type WorkspaceHomeNextBooking = WorkspaceNextBooking

export type { WorkspaceHomeExtras }

export type WorkspaceHomeExtrasResult =
  | { status: 'ok'; data: WorkspaceHomeExtras }
  | { status: 'signed-out' }
  | { status: 'denied' }

// Core home: only the critical dashboard payload is awaited by the loader.
export type WorkspaceHomeLoadResult = PostSelectView<{
  home: WorkspaceHome
}>

export const loadWorkspaceHome = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceHomeLoadResult> => {
    const result = await loadAuthedGet<WorkspaceHome>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/home`,
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace home',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', home: result.data }
  })

// Deferred dashboard extras: one bounded request for counts, money summary,
// and next booking. Signed-out/denied stay discriminants for the caller to
// redirect or degrade locally without affecting the core home render.
export const loadWorkspaceHomeExtras = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceHomeExtrasResult> => {
    return loadAuthedGet<WorkspaceHomeExtras>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/home/extras`,
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load workspace home extras',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no WorkspaceHome exists.
export type WorkspaceHomeView = PostSelectView<{
  home: WorkspaceHome
}>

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
      result.status === 'ok'
        ? { status: 'ok', home: result.home }
        : result,
  })
}

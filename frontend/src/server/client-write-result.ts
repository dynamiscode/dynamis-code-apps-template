import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { ClientWriteResultContext } from './private-ui-types'
import { loadPrivateGet, privateUIFetch } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ClientWriteResultLoadResult =
  | { status: 'ok'; context: ClientWriteResultContext }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadClientWriteResult = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<ClientWriteResultLoadResult> => {
    // Go conceals a non-member workspace as 404 and refuses an
    // MFA-incomplete session as 403; both are the denied state here.
    const result = await loadPrivateGet<ClientWriteResultContext>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/result`,
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load the client result',
      },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no ClientWriteResultContext
// exists for them, so none is fabricated.
export type ClientWriteResultView =
  | { status: 'ok'; workspaceId: number }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. The Go endpoint is a pure membership gate (no result token, nothing
// consumed), so repeat reads are safe. Key/input: workspaceId only.
export function clientWriteResultOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['client-write-result', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadClientWriteResult({ data: query }),
    select: (result): ClientWriteResultView =>
      result.status === 'ok' ? { status: 'ok', workspaceId: result.context.workspaceId } : result,
  })
}

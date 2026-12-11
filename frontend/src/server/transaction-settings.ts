import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { TransactionSettingsContext } from './private-ui-types'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type TransactionSettingsLoadResult =
  | { status: 'ok'; settings: TransactionSettingsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export const loadTransactionSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<TransactionSettingsLoadResult> => {
    const result = await loadAuthedGet<TransactionSettingsContext, false, { status: 'unavailable' }>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions`,
        deniedStatuses: [403],
        mapStatus: (status) => (status === 404 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load transaction settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', settings: result.data }
  })

// QUERY-11: component-facing shape after select. Cache stores raw load
// result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type TransactionSettingsView =
  | ({ status: 'ok' } & TransactionSettingsContext)
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function transactionSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['transaction-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadTransactionSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): TransactionSettingsView =>
      result.status === 'ok' ? { status: 'ok', ...result.settings } : result,
  })
}

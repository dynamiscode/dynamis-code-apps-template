import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { TransactionSettingsContext } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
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
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'unavailable' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load transaction settings')
    }
    return { status: 'ok', settings: (await response.json()) as TransactionSettingsContext }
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

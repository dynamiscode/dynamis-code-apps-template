import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { AccountSessionsContext, Problem, RevokeSessionResult } from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type SessionsLoadResult =
  | { status: 'ok'; sessions: AccountSessionsContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadSessions = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }): Promise<SessionsLoadResult> => {
  const result = await loadPrivateGet<AccountSessionsContext>(
    () =>
      privateUIFetch({
        path: '/_internal/ui/v1/account/sessions',
        method: 'GET',
        session: context.session,
        requestId: context.requestId,
      }),
    { onUnauthorized: () => clearSessionCookies(), errorMessage: 'Unable to load sessions' },
  )
  if (result.status === 'signed-out') return result
  if (result.status === 'denied') throw new Error('Unable to load sessions')
  return { status: 'ok', sessions: result.data, csrf: context.csrfCookie }
})

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out stays a bare discriminant: no sessions context exists for it.
export type SessionsView =
  | { status: 'ok'; sessions: AccountSessionsContext; csrf: string | null }
  | { status: 'signed-out' }

// QUERY-07/08/10/14/17: shared key+fn for loader prefetch and component
// suspense read. loadSessions takes no input (session comes from
// server-side middleware, no workspaceId), so the account-scoped resource
// name alone is the complete key. Key holds no session/CSRF/token values.
// GET read; the 401 cookie clear is idempotent, so a staleTime:0 refetch
// is safe.
export function sessionsOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['account-sessions'] as const,
    queryFn: () => loadSessions(),
    select: (result): SessionsView =>
      result.status === 'ok'
        ? { status: 'ok', sessions: result.sessions, csrf: result.csrf }
        : result,
  })
}

export type RevokeSessionOutcome =
  | { status: number; result: RevokeSessionResult | null; problem: Problem | null }

export const revokeSession = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { sessionId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<RevokeSessionOutcome> => {
    const outcome = await privateMutation<RevokeSessionResult>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/account/sessions/${encodeURIComponent(data.sessionId)}/revoke`,
          method: 'POST',
          session: context.session,
          csrf: data.csrf,
          origin: context.origin,
          requestId: context.requestId,
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
    // Revoking the current session ends this local session too.
    if (outcome.result?.currentSessionRevoked) clearSessionCookies()
    return outcome
  })

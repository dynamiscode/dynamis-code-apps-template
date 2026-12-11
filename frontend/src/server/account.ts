import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type { AccountContext, AccountUser, Problem, SetAccountLocaleRequest, UpdateAccountRequest, UpdateNotificationPreferenceRequest } from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, mutateAuthed, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type AccountLoadResult =
  | { status: 'ok'; account: AccountContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadAccount = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }): Promise<AccountLoadResult> => {
  const result = await loadAuthedGet<AccountContext>(
    context,
    { path: '/_internal/ui/v1/account', errorMessage: 'Unable to load account' },
    { onUnauthorized: () => clearSessionCookies() },
  )
  if (result.status !== 'ok') return { status: 'signed-out' }
  return {
    status: 'ok',
    account: result.data,
    csrf: context.csrfCookie,
  }
})

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out stays a bare discriminant: no AccountContext exists for it.
export type AccountView =
  | { status: 'ok'; account: AccountContext; csrf: string | null }
  | { status: 'signed-out' }

// QUERY-07/08/10/14/17: shared key+fn for loader prefetch and component
// suspense read. loadAccount takes no input (session comes from
// server-side middleware), so resource identity alone is the complete
// key — shared by /account and /account/language. Key holds no
// session/CSRF/token values. GET read; the 401 cookie clear is
// idempotent, so a staleTime:0 refetch is safe (no one-time consumption).
export function accountOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['account'] as const,
    queryFn: () => loadAccount(),
    select: (result): AccountView =>
      result.status === 'ok'
        ? { status: 'ok', account: result.account, csrf: result.csrf }
        : result,
  })
}

export type UpdateAccountResult = { status: number; user: AccountUser | null; problem: Problem | null }

export const updateAccountProfile = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateAccountRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateAccountResult> => {
    const { csrf, ...body } = data
    const outcome = await mutateAuthed<AccountUser>(
      context,
      { path: '/_internal/ui/v1/account', method: 'PATCH', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, user: outcome.result, problem: outcome.problem }
  })

export type UpdateNotificationPreferenceResult = { status: number; problem: Problem | null }

export const updateNotificationPreference = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateNotificationPreferenceRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateNotificationPreferenceResult> => {
    const { csrf, ...body } = data
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/account/notification-preferences',
      method: 'PATCH',
      csrf,
      body,
    })
    clearSessionOn401(response, clearSessionCookies)
    return { status: response.status, problem: response.ok ? null : ((await readProblem(response)) ?? null) }
  })

export type UpdateAccountLocaleResult = { status: number; problem: Problem | null }

export const updateAccountLocale = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SetAccountLocaleRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<UpdateAccountLocaleResult> => {
    const { csrf, ...body } = data
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/account/locale',
      method: 'PATCH',
      csrf,
      body,
    })
    clearSessionOn401(response, clearSessionCookies)
    return { status: response.status, problem: response.ok ? null : ((await readProblem(response)) ?? null) }
  })

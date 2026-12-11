import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  PasskeyCompleteRequest,
  PasskeyEnrollmentChallenge,
  PasskeyRemoveRequest,
  Problem,
  RecoveryCodesResult,
  SecurityContext,
  SecurityPasswordRequest,
  SecurityRemoveRequest,
  TOTPCompleteRequest,
  TOTPEnrollment,
} from './private-ui-types'
import { fetchAuthed, loadAuthedGet, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import type { PrivateUIContext } from './private-ui'
import { clearSessionCookies } from './session'

export type SecurityLoadResult =
  | { status: 'ok'; security: SecurityContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadSecurity = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }): Promise<SecurityLoadResult> => {
  const result = await loadAuthedGet<SecurityContext>(
    context,
    { path: '/_internal/ui/v1/account/security', errorMessage: 'Unable to load security settings' },
    { onUnauthorized: () => clearSessionCookies() },
  )
  if (result.status === 'signed-out') return result
  if (result.status === 'denied') throw new Error('Unable to load security settings')
  return { status: 'ok', security: result.data, csrf: context.csrfCookie }
})

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out stays a bare discriminant: no SecurityContext exists for it.
export type SecurityView =
  | { status: 'ok'; security: SecurityContext; csrf: string | null }
  | { status: 'signed-out' }

// QUERY-07/08/10/14/17: shared key+fn for loader prefetch and component
// suspense read. loadSecurity takes no input (reads session/CSRF cookies
// server-side, no workspaceId), so the account-scoped resource name alone
// is the complete key. Key holds no session/CSRF/token values. GET read;
// the 401 cookie clear is idempotent, so a staleTime:0 refetch is safe
// (no one-time consumption; enrollment challenges stay in mutations).
export function securityOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['account-security'] as const,
    queryFn: () => loadSecurity(),
    select: (result): SecurityView =>
      result.status === 'ok'
        ? { status: 'ok', security: result.security, csrf: result.csrf }
        : result,
  })
}

type MutationResult<T> = { status: number; problem: Problem | null; data: T | null }

// A 401 from Go here is usually a failed reauthentication or enrollment
// code, not a lost session: only session-* codes clear the cookies.
function clearIfSessionLost(problem: Problem | null | undefined) {
  if (problem?.code?.startsWith('session-')) clearSessionCookies()
}

async function mutation<T>(context: PrivateUIContext, path: string, body: unknown, csrf: string): Promise<MutationResult<T>> {
  const response = await fetchAuthed(context, { path, method: 'POST', csrf, body: JSON.stringify(body) })
  if (!response.ok) {
    const problem = (await readProblem(response)) ?? null
    clearIfSessionLost(problem)
    return { status: response.status, problem, data: null }
  }
  // Removal endpoints answer 204: Go revokes every session on factor
  // removal, so success has no body to read.
  if (response.status === 204) return { status: response.status, problem: null, data: null }
  return { status: response.status, problem: null, data: (await response.json()) as T }
}

export type StartEnrollmentResult = MutationResult<TOTPEnrollment>
export const startTOTPEnrollment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SecurityPasswordRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<StartEnrollmentResult> => {
    const { csrf, ...body } = data
    return mutation<TOTPEnrollment>(context, '/_internal/ui/v1/account/security/totp/start', body, csrf)
  })

export type CompleteTOTPResult = MutationResult<RecoveryCodesResult>
export const completeTOTPEnrollment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: TOTPCompleteRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<CompleteTOTPResult> => {
    const { csrf, ...body } = data
    return mutation<RecoveryCodesResult>(context, '/_internal/ui/v1/account/security/totp/complete', body, csrf)
  })

export type RemoveTOTPResult = MutationResult<never>
export const removeTOTP = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SecurityRemoveRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<RemoveTOTPResult> => {
    const { csrf, ...body } = data
    return mutation<never>(context, '/_internal/ui/v1/account/security/totp/remove', body, csrf)
  })

export type StartPasskeyResult = MutationResult<PasskeyEnrollmentChallenge>
export const startPasskeyEnrollment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SecurityPasswordRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<StartPasskeyResult> => {
    const { csrf, ...body } = data
    const result = await mutation<PasskeyEnrollmentChallenge>(context, '/_internal/ui/v1/account/security/passkey/start', body, csrf)
    if (result.data) result.data = { ...result.data, options: JSON.stringify(result.data.options) }
    return result
  })

export type CompletePasskeyResult = MutationResult<RecoveryCodesResult>
export const completePasskeyEnrollment = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: PasskeyCompleteRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<CompletePasskeyResult> => {
    const { csrf, ...body } = data
    return mutation<RecoveryCodesResult>(context, '/_internal/ui/v1/account/security/passkey/complete', body, csrf)
  })

export type RemovePasskeyResult = MutationResult<never>
export const removePasskey = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: PasskeyRemoveRequest & { csrf: string }) => input)
  .handler(async ({ data, context }): Promise<RemovePasskeyResult> => {
    const { csrf, ...body } = data
    return mutation<never>(context, '/_internal/ui/v1/account/security/passkey/remove', body, csrf)
  })

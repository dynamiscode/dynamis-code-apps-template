import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { CompleteManagedInvitationProofRequest, CompleteManagedInvitationProofResponse, ManagedInvitationProofStatus } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, managedInvitationBindingCookieName, managedInvitationHandoffCookieName, secureCookies, sessionCookieName } from './private-ui'

// The proof token is a credential: it travels only in the JSON body between
// this server and Go, never in a URL query, log line, or page data. The
// route reads it from its own path params in the component. Both functions
// are POST so client-side navigation also keeps the token out of the URL.
export const loadManagedInvitationProof = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<ManagedInvitationProofStatus> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    setResponseHeader('Referrer-Policy', 'strict-origin')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated peek carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/managed-invitations/proof/check',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin') ?? publicOrigin,
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to check the invitation link')
    }
    return (await response.json()) as ManagedInvitationProofStatus
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek (Go managedInvitationProofCheck: "without consuming it";
// ManagedInvitationForEmailVerification is a read-only tx), so hydration
// refetch is safe. Key excludes the token: the route renders exactly one
// token (its path param, already in SSR/client params), staleTime 0 forces
// a refetch per navigation, and a raw/hash key would serialize
// credential-derived bytes into the dehydrated payload for no identity
// benefit (QPublic precedent).
export function managedInvitationProofOptions(token: string) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['managed-invitation-proof-check'] as const,
    queryFn: () => loadManagedInvitationProof({ data: { token } }),
  })
}

export type CompleteManagedInvitationProofOutcome =
  | { outcome: 'created'; signedIn: boolean }
  | { outcome: 'token_invalid' }
  | { outcome: 'password_invalid'; detail: string }
  | { outcome: 'error'; detail: string | undefined }

// Handoff and session secrets from Go stop here: this function sets the
// __Host cookies and returns only whether a session was opened, so no
// secret ever reaches browser-visible data.
export const completeManagedInvitationProof = createServerFn({ method: 'POST' })
  .validator((input: CompleteManagedInvitationProofRequest) => input)
  .handler(async ({ data }): Promise<CompleteManagedInvitationProofOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated completion opens the session.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/managed-invitations/proof/complete',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({
        token: data.token,
        password: data.password,
      }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      switch (problem?.code) {
        case 'managed-invitation-token-invalid':
          return { outcome: 'token_invalid' }
        case 'managed-invitation-password-invalid':
          return { outcome: 'password_invalid', detail: problem.detail }
        default:
          return { outcome: 'error', detail: problem?.detail }
      }
    }
    const result = (await response.json()) as CompleteManagedInvitationProofResponse
    if (!result.handoffToken || !result.binding || !result.handoffExpiresAt) {
      throw new Error('Managed invitation completion handoff is incomplete')
    }
    const handoffOptions = {
      path: '/',
      secure: secureCookies,
      httpOnly: true,
      sameSite: 'lax' as const,
      expires: new Date(result.handoffExpiresAt),
    }
    setCookie(managedInvitationHandoffCookieName, result.handoffToken, handoffOptions)
    setCookie(managedInvitationBindingCookieName, result.binding, handoffOptions)
    if (!result.sessionSecret || !result.csrfSecret || !result.sessionExpiresAt) {
      return { outcome: 'created', signedIn: false }
    }
    const sessionOptions = {
      path: '/',
      secure: secureCookies,
      httpOnly: true,
      sameSite: 'lax' as const,
      expires: new Date(result.sessionExpiresAt),
    }
    setCookie(sessionCookieName, result.sessionSecret, sessionOptions)
    setCookie(csrfCookieName, result.csrfSecret, sessionOptions)
    return { outcome: 'created', signedIn: true }
  })

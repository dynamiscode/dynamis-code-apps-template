import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { CompleteInvitationProofRequest, CompleteInvitationProofResponse, InvitationProofStatus } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, secureCookies, sessionCookieName } from './private-ui'

// The proof token is a credential: it travels only in the JSON body between
// this server and Go, never in a URL query, log line, or page data. The
// route reads it from its own path params in the component. Both functions
// are POST so client-side navigation also keeps the token out of the URL.
export const loadInvitationProof = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<InvitationProofStatus> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    setResponseHeader('Referrer-Policy', 'strict-origin')
    // Checking never mutates and the caller is this server (the document
    // request that runs the loader may carry no Origin); fall back to the
    // configured public origin the Go middleware expects.
    // Direct privateUIFetch (not fetchAuthed): unauthenticated peek carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/invitations/proof/check',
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
    return (await response.json()) as InvitationProofStatus
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek (Go invitationProofCheck: "without consuming it";
// InvitationForEmailVerification is a read-only tx), so hydration refetch
// is safe. Key excludes the token: the route renders exactly one token
// (its path param, already in SSR/client params), staleTime 0 forces a
// refetch per navigation, and a raw/hash key would serialize
// credential-derived bytes into the dehydrated payload for no identity
// benefit (QPublic precedent).
export function invitationProofOptions(token: string) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['invitation-proof-check'] as const,
    queryFn: () => loadInvitationProof({ data: { token } }),
  })
}

export type CompleteInvitationProofOutcome =
  | { outcome: 'created'; workspaceId: string; notificationFailed: boolean }
  | { outcome: 'token_invalid' }
  | { outcome: 'password_invalid'; detail: string }
  | { outcome: 'error'; detail: string | undefined }

// Session and CSRF secrets from Go stop here: this function sets the
// __Host cookies and returns only the safe continuation identifiers, so no
// secret ever reaches browser-visible data.
export const completeInvitationProof = createServerFn({ method: 'POST' })
  .validator((input: CompleteInvitationProofRequest) => input)
  .handler(async ({ data }): Promise<CompleteInvitationProofOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated completion carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/invitations/proof/complete',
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
        case 'invitation-token-invalid':
          return { outcome: 'token_invalid' }
        case 'invitation-password-invalid':
          return { outcome: 'password_invalid', detail: problem.detail }
        default:
          return { outcome: 'error', detail: problem?.detail }
      }
    }
    const result = (await response.json()) as CompleteInvitationProofResponse
    if (!result.sessionSecret || !result.csrfSecret || !result.expiresAt || !result.workspaceId) {
      throw new Error('Invitation completion handoff is incomplete')
    }
    const options = {
      path: '/',
      secure: secureCookies,
      httpOnly: true,
      sameSite: 'lax' as const,
      expires: new Date(result.expiresAt),
    }
    setCookie(sessionCookieName, result.sessionSecret, options)
    setCookie(csrfCookieName, result.csrfSecret, options)
    return { outcome: 'created', workspaceId: result.workspaceId, notificationFailed: result.notificationFailed }
  })

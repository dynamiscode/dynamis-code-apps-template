import { queryOptions } from '@tanstack/react-query'
import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { EmailVerificationTokenCheckRequest, EmailVerificationTokenStatus } from './private-ui-types'
import { loadTokenPeek, privateUIFetch, readProblem } from './private-ui'

// The verification token is a credential: it travels only in the JSON body
// between this server and Go, never in a URL query, log line, or page data.
// The route reads it from its own path params in the component. Both
// functions are POST so client-side navigation also keeps the token out of
// the URL.
export const loadEmailVerificationToken = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<EmailVerificationTokenStatus> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    return loadTokenPeek<EmailVerificationTokenStatus>({
      path: '/_internal/ui/v1/account/verify-email/check',
      token: data.token,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      errorMessage: 'Unable to check the verification link',
    })
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek (Go EmailVerificationTokenValid is a SELECT; no consume/write/
// audit), so hydration refetch is safe. Key excludes the token: the route
// renders exactly one token (its path param, already in SSR/client params),
// staleTime 0 forces a refetch per navigation, and a raw/hash key would
// serialize credential-derived bytes into the dehydrated payload for no
// identity benefit.
export function emailVerificationTokenOptions(token: string) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['email-verification-token-check'] as const,
    queryFn: () => loadEmailVerificationToken({ data: { token } }),
  })
}

export type CompleteEmailVerificationOutcome =
  | { outcome: 'verified' }
  | { outcome: 'token_invalid' }
  | { outcome: 'error'; detail: string | undefined }

export const completeEmailVerification = createServerFn({ method: 'POST' })
  .validator((input: EmailVerificationTokenCheckRequest) => input)
  .handler(async ({ data }): Promise<CompleteEmailVerificationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated completion carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account/verify-email/complete',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (response.ok) {
      return { outcome: 'verified' }
    }
    const problem = await readProblem(response)
    switch (problem?.code) {
      case 'email-verification-token-invalid':
        return { outcome: 'token_invalid' }
      default:
        return { outcome: 'error', detail: problem?.detail }
    }
  })

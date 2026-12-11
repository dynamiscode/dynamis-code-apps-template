import { queryOptions } from '@tanstack/react-query'
import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { CompletePasswordResetRequest, PasswordResetTokenStatus } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem } from './private-ui'

// The reset token is a credential: it travels only in the JSON body between
// this server and Go, never in a URL query, log line, or page data. The
// route reads it from its own path params in the component. Both functions
// are POST so client-side navigation also keeps the token out of the URL.
export const loadPasswordResetToken = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<PasswordResetTokenStatus> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Checking never mutates and the caller is this server (the document
    // request that runs the loader may carry no Origin); fall back to the
    // configured public origin the Go middleware expects.
    // Direct privateUIFetch (not fetchAuthed): unauthenticated peek carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/auth/password-reset-token/check',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin') ?? publicOrigin,
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to check the reset link')
    }
    return (await response.json()) as PasswordResetTokenStatus
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek (Go PasswordResetTokenValid is a SELECT; no consume/write/
// audit), so hydration refetch is safe. Key excludes the token: the route
// renders exactly one token (its path param, already in SSR/client params),
// staleTime 0 forces a refetch per navigation, and a raw/hash key would
// serialize credential-derived bytes into the dehydrated payload for no
// identity benefit.
export function passwordResetTokenOptions(token: string) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['password-reset-token-check'] as const,
    queryFn: () => loadPasswordResetToken({ data: { token } }),
  })
}

export type CompletePasswordResetOutcome =
  | { outcome: 'reset' }
  | { outcome: 'token_invalid' }
  | { outcome: 'password_mismatch' }
  | { outcome: 'password_invalid'; detail: string }
  | { outcome: 'error'; detail: string | undefined }

export const completePasswordReset = createServerFn({ method: 'POST' })
  .validator((input: CompletePasswordResetRequest) => input)
  .handler(async ({ data }): Promise<CompletePasswordResetOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated completion carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/auth/password-reset-token/complete',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({
        token: data.token,
        password: data.password,
        passwordConfirmation: data.passwordConfirmation,
      }),
    })
    if (response.ok) {
      return { outcome: 'reset' }
    }
    const problem = await readProblem(response)
    switch (problem?.code) {
      case 'password-reset-token-invalid':
        return { outcome: 'token_invalid' }
      case 'password-mismatch':
        return { outcome: 'password_mismatch' }
      case 'password-invalid':
        return { outcome: 'password_invalid', detail: problem.detail }
      default:
        return { outcome: 'error', detail: problem?.detail }
    }
  })

export const handlePasswordResetTokenForm = createServerOnlyFn(async (request: Request, token: string): Promise<Response> => {
  let state = 'error'
  try {
    const form = await request.formData()
    const password = form.get('password')
    const passwordConfirmation = form.get('passwordConfirmation')
    if (typeof password !== 'string' || typeof passwordConfirmation !== 'string') {
      state = 'invalid'
    } else {
      // Direct privateUIFetch (not fetchAuthed): unauthenticated completion carries no session/CSRF pair.
      const response = await privateUIFetch({
        path: '/_internal/ui/v1/auth/password-reset-token/complete',
        method: 'POST',
        unauthenticated: true,
        origin: request.headers.get('origin') ?? undefined,
        requestId: request.headers.get('x-request-id') ?? undefined,
        body: JSON.stringify({ token, password, passwordConfirmation }),
      })
      if (response.ok) {
        return new Response(null, {
          status: 303,
          headers: { Location: '/login', 'Cache-Control': 'private, no-store' },
        })
      }
      switch ((await readProblem(response))?.code) {
        case 'password-reset-token-invalid': state = 'unavailable'; break
        case 'password-mismatch': state = 'mismatch'; break
        case 'password-invalid': state = 'invalid'; break
      }
    }
  } catch {
    state = 'error'
  }
  return new Response(null, {
    status: 303,
    headers: {
      Location: `/password-reset/${encodeURIComponent(token)}?state=${state}`,
      'Cache-Control': 'private, no-store',
      'Referrer-Policy': 'no-referrer',
    },
  })
})

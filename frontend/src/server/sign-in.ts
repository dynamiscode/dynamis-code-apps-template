import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { SignInContext, SignInResult } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, mfaChallengeCookieName, secureCookies, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type SignInOutcome =
  | { outcome: 'signed_in'; returnTo: string }
  | { outcome: 'mfa_required'; returnTo: string }
  | { outcome: 'error'; status: number; code: string | undefined; detail: string | undefined }

export const loadSignInContext = createServerFn({ method: 'GET' })
  .validator((input: { returnTo?: string }) => input)
  .handler(async ({ data }): Promise<SignInContext> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const query = data.returnTo ? `?returnTo=${encodeURIComponent(data.returnTo)}` : ''
    // Direct privateUIFetch (not fetchAuthed): pre-auth sign-in context read carries no session.
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/auth/sign-in-context${query}`,
      method: 'GET',
      requestId: getRequestHeader('x-request-id'),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load sign-in options')
    }
    return (await response.json()) as SignInContext
  })

// Secrets from Go stop here: this function sets the __Host cookies and
// returns only the outcome, so no session, CSRF, or challenge value ever
// reaches browser-visible data.
export const signIn = createServerFn({ method: 'POST' })
  .validator((input: { email: string; password: string; returnTo?: string }) => input)
  .handler(async ({ data }): Promise<SignInOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated sign-in carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/auth/sign-in',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ email: data.email, password: data.password, returnTo: data.returnTo }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      // Credential failures must not clear an existing session (private API contract).
      return { outcome: 'error', status: response.status, code: problem?.code, detail: problem?.detail }
    }
    const result = (await response.json()) as SignInResult
    if (result.outcome === 'mfa_required') {
      if (!result.challengeToken || !result.challengeExpiresAt) {
        throw new Error('Sign-in handoff is incomplete')
      }
      clearSessionCookies()
      setCookie(mfaChallengeCookieName, result.challengeToken, {
        path: '/',
        secure: secureCookies,
        httpOnly: true,
        sameSite: 'lax',
        expires: new Date(result.challengeExpiresAt),
      })
      return { outcome: 'mfa_required', returnTo: result.returnTo }
    }
    if (!result.sessionSecret || !result.csrfSecret || !result.expiresAt) {
      throw new Error('Sign-in response is incomplete')
    }
    const expires = new Date(result.expiresAt)
    const options = { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' as const, expires }
    setCookie(sessionCookieName, result.sessionSecret, options)
    setCookie(csrfCookieName, result.csrfSecret, options)
    return { outcome: 'signed_in', returnTo: result.returnTo }
  })

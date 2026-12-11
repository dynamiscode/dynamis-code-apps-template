import { createServerFn } from '@tanstack/react-start'
import { deleteCookie, getCookies, getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { OIDCCallbackRequest, OIDCOwnershipCallbackResult, SignInResult } from './private-ui-types'
import { privateUIFetch, publicOrigin, csrfCookieName, mfaChallengeCookieName, oidcBrowserCookieName, oidcFlowCookieName, oidcFlowCookieNames, oidcNonceCookieName, oidcReturnCookieName, oidcStateCookieName, oidcVerifierCookieName, ownershipReauthCookieName, secureCookies, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type OIDCCallbackOutcome =
  | { outcome: 'signed_in'; returnTo: string }
  | { outcome: 'mfa_required'; returnTo: string }
  | { outcome: 'ownership_reauthenticated'; returnTo: string }
  | { outcome: 'error'; returnTo?: string }

const flowCookieOptions = { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' as const }

function clearOIDCCookies() {
  for (const name of oidcFlowCookieNames) {
    deleteCookie(name, flowCookieOptions)
  }
}

// Secrets from Go stop here: this function sets the __Host cookies (or the
// MFA challenge cookie) and returns only the outcome, so no session, CSRF,
// code, or state value ever reaches browser-visible data. The provider
// code/state travel in the private JSON body only — never a URL or log line —
// and the return target is read from the state-bound initiation cookie, never
// from the callback query. The provider redirect is a cross-site GET with no
// Origin of its own, so the BFF asserts its configured public origin; Go's
// state-cookie comparison is the callback's CSRF defense.
export const completeOIDCCallback = createServerFn({ method: 'POST' })
  .validator((input: { providerId: string; code?: string; state?: string; error?: string }) => input)
  .handler(async ({ data }): Promise<OIDCCallbackOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    if (cookies[oidcFlowCookieName] === 'ownership') {
      const returnTo = cookies[oidcReturnCookieName]
      // Direct privateUIFetch (not fetchAuthed): sessionCookieOnly + OIDC flow cookies have no fetchAuthed fields.
      const ownershipResponse = await privateUIFetch({
        path: '/_internal/ui/v1/auth/oidc-ownership-callback',
        method: 'POST',
        session: cookies[sessionCookieName],
        sessionCookieOnly: true,
        oidcFlow: cookies[oidcFlowCookieName],
        oidcState: cookies[oidcStateCookieName],
        oidcVerifier: cookies[oidcVerifierCookieName],
        oidcNonce: cookies[oidcNonceCookieName],
        origin: publicOrigin,
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify({ code: data.code ?? '', state: data.state ?? '', error: data.error }),
      })
      clearOIDCCookies()
      if (!ownershipResponse.ok) return { outcome: 'error', returnTo }
      const proof = (await ownershipResponse.json()) as OIDCOwnershipCallbackResult
      if (!proof.proof || !proof.expiresAt) return { outcome: 'error', returnTo }
      setCookie(ownershipReauthCookieName, proof.proof, { ...flowCookieOptions, expires: new Date(proof.expiresAt) })
      return { outcome: 'ownership_reauthenticated', returnTo: returnTo ?? '/' }
    }
    const body: OIDCCallbackRequest = {
      providerId: data.providerId,
      code: data.code,
      state: data.state ?? '',
      error: data.error,
      returnTo: cookies[oidcReturnCookieName],
    }
    // Direct privateUIFetch (not fetchAuthed): unauthenticated callback + OIDC flow cookies have no fetchAuthed fields.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/auth/oidc-callback',
      method: 'POST',
      unauthenticated: true,
      oidcFlow: cookies[oidcFlowCookieName],
      oidcBrowser: cookies[oidcBrowserCookieName],
      oidcState: cookies[oidcStateCookieName],
      oidcVerifier: cookies[oidcVerifierCookieName],
      oidcNonce: cookies[oidcNonceCookieName],
      origin: publicOrigin,
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    clearOIDCCookies()
    if (!response.ok) return { outcome: 'error' }
    const result = (await response.json()) as SignInResult
    if (result.outcome === 'mfa_required') {
      if (!result.challengeToken || !result.challengeExpiresAt) {
        throw new Error('OIDC callback handoff is incomplete')
      }
      clearSessionCookies()
      setCookie(mfaChallengeCookieName, result.challengeToken, {
        ...flowCookieOptions,
        expires: new Date(result.challengeExpiresAt),
      })
      return { outcome: 'mfa_required', returnTo: result.returnTo }
    }
    if (!result.sessionSecret || !result.csrfSecret || !result.expiresAt) {
      throw new Error('OIDC callback response is incomplete')
    }
    const options = { ...flowCookieOptions, expires: new Date(result.expiresAt) }
    setCookie(sessionCookieName, result.sessionSecret, options)
    setCookie(csrfCookieName, result.csrfSecret, options)
    return { outcome: 'signed_in', returnTo: result.returnTo }
  })

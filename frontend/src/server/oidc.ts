import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { OIDCBegin } from './private-ui-types'
import { privateUIFetch, oidcBrowserCookieName, oidcFlowCookieName, oidcNonceCookieName, oidcReturnCookieName, oidcStateCookieName, oidcVerifierCookieName, secureCookies } from './private-ui'

export type OIDCInitiationOutcome =
  | { outcome: 'redirect'; authorizeUrl: string }
  | { outcome: 'unavailable' }

// Cookie names follow the DCS-357 callback contract in
// docs/contracts/private-ui-api.md: oidc_flow/oidc_browser/oidc_state/oidc_verifier/
// oidc_nonce/oidc_return, set beside each other at transaction expiry. The
// callback forwards them to Go and clears them on completion.
const flowCookie = (name: string, value: string, expires: Date) =>
  setCookie(name, value, { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax', expires })

function isHttpRedirect(value: string): boolean {
  try {
    const url = new URL(value)
    return url.protocol === 'http:' || url.protocol === 'https:'
  } catch {
    return false
  }
}

// Go owns provider validation, state/nonce/PKCE generation, and returnTo
// sanitization. This function only holds the existing browser cookie for
// Go, sets the short-lived flow cookies, and hands back Go's authorize URL;
// the route turns that into the browser redirect. Flow secrets stop here
// and never reach browser-visible data.
export const beginOIDCInitiation = createServerFn({ method: 'GET' })
  .validator((input: { providerId: string; returnTo?: string }) => input)
  .handler(async ({ data }): Promise<OIDCInitiationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const query = new URLSearchParams()
    if (data.returnTo) query.set('returnTo', data.returnTo)
    // Direct privateUIFetch (not fetchAuthed): oidcBrowser cookie has no fetchAuthed field.
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/auth/oidc/${encodeURIComponent(data.providerId)}${query.size ? `?${query}` : ''}`,
      method: 'GET',
      oidcBrowser: getCookies()[oidcBrowserCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (!response.ok) return { outcome: 'unavailable' }
    const begin = (await response.json()) as OIDCBegin
    if (
      !begin.authorizeUrl ||
      !begin.browserSession ||
      !begin.state ||
      !begin.pkceVerifier ||
      !begin.nonce ||
      !begin.expiresAt ||
      !isHttpRedirect(begin.authorizeUrl)
    ) {
      return { outcome: 'unavailable' }
    }
    const expires = new Date(begin.expiresAt)
    flowCookie(oidcBrowserCookieName, begin.browserSession, expires)
    flowCookie(oidcFlowCookieName, 'login', expires)
    flowCookie(oidcStateCookieName, begin.state, expires)
    flowCookie(oidcVerifierCookieName, begin.pkceVerifier, expires)
    flowCookie(oidcNonceCookieName, begin.nonce, expires)
    flowCookie(oidcReturnCookieName, begin.returnTo, expires)
    return { outcome: 'redirect', authorizeUrl: begin.authorizeUrl }
  })

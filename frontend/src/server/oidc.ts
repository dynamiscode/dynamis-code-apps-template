import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { OIDCBegin } from './private-ui-types'
import { privateUIFetch } from './private-ui'

export type OIDCInitiationOutcome =
  | { outcome: 'redirect'; authorizeUrl: string }
  | { outcome: 'unavailable' }

// Cookie names mirror the legacy Go oidc_* flow cookies under the BFF
// __Host- prefix. The callback handoff (DCS-357) forwards these values to
// Go as oidc_browser/oidc_state/oidc_verifier/oidc_nonce/oidc_return_to.
const flowCookie = (name: string, value: string, expires: Date) =>
  setCookie(name, value, { path: '/', secure: true, httpOnly: true, sameSite: 'lax', expires })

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
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/auth/oidc/${encodeURIComponent(data.providerId)}${query.size ? `?${query}` : ''}`,
      method: 'GET',
      oidcBrowser: getCookies()['__Host-oidc-browser'],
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
    flowCookie('__Host-oidc-browser', begin.browserSession, expires)
    flowCookie('__Host-oidc-flow', 'login', expires)
    flowCookie('__Host-oidc-state', begin.state, expires)
    flowCookie('__Host-oidc-verifier', begin.pkceVerifier, expires)
    flowCookie('__Host-oidc-nonce', begin.nonce, expires)
    flowCookie('__Host-oidc-return-to', begin.returnTo, expires)
    return { outcome: 'redirect', authorizeUrl: begin.authorizeUrl }
  })

import type { Problem } from './private-ui-types'

const env = (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env
const baseURL = env?.GO_UI_API_URL
const serviceCredential = env?.GO_UI_SERVICE_TOKEN
export const publicOrigin = env?.PUBLIC_ORIGIN
// Explicit local HTTP mode (http PUBLIC_ORIGIN) cannot use Secure or
// __Host- cookies: browsers reject them over http, so fall back to plain
// names. Unset origin keeps the secure default.
// Deployment contract: PUBLIC_ORIGIN's scheme must be the scheme browsers
// use. Cookie flags derive from it, not the request scheme (TLS may be
// terminated upstream, so request scheme is unreliable). host-guard.ts
// rejects malformed/non-origin PUBLIC_ORIGIN values at startup; a scheme
// mismatch with the real public scheme is a deployment config error.
function isHttpsOrigin(origin: string | undefined): boolean {
  if (!origin) return true
  try {
    return new URL(origin).protocol === 'https:'
  } catch {
    return true
  }
}
export const secureCookies = isHttpsOrigin(publicOrigin)
const hostCookiePrefix = secureCookies ? '__Host-' : ''
export const sessionCookieName = `${hostCookiePrefix}session`
export const csrfCookieName = `${hostCookiePrefix}csrf`
export const setupCsrfCookieName = `${hostCookiePrefix}setup-csrf`
export const mfaChallengeCookieName = `${hostCookiePrefix}mfa-challenge`
export const mfaCsrfCookieName = `${hostCookiePrefix}mfa-csrf`
export const invitationHandoffCookieName = `${hostCookiePrefix}invitation-handoff`
export const invitationHandoffBindingCookieName = `${hostCookiePrefix}invitation-handoff-binding`
export const managedInvitationHandoffCookieName = `${hostCookiePrefix}managed_invitation_handoff`
export const managedInvitationBindingCookieName = `${hostCookiePrefix}managed_invitation_binding`
// OIDC flow and ownership-reauth names are the documented cookie contract in
// docs/private-ui-api.md and stay plain on every scheme, so https behavior is
// byte-identical; only the Secure flag follows secureCookies (set by callers).
export const oidcFlowCookieName = 'oidc_flow'
export const oidcBrowserCookieName = 'oidc_browser'
export const oidcStateCookieName = 'oidc_state'
export const oidcVerifierCookieName = 'oidc_verifier'
export const oidcNonceCookieName = 'oidc_nonce'
export const oidcReturnCookieName = 'oidc_return'
export const ownershipReauthCookieName = 'ownership_reauth'
export const oidcFlowCookieNames = [
  oidcFlowCookieName,
  oidcBrowserCookieName,
  oidcStateCookieName,
  oidcVerifierCookieName,
  oidcNonceCookieName,
  oidcReturnCookieName,
] as const

export type PrivateUIRequest = {
  path: string
  method: 'GET' | 'PATCH' | 'POST' | 'PUT' | 'DELETE'
  session?: string
  // Forwarded as the session cookie without CSRF so an unauthenticated read
  // can report whether the visitor holds a valid session (invitation landing).
  optionalSession?: string
  csrf?: string
  setupCsrfCookie?: string
  unauthenticated?: boolean
  mfaChallenge?: string
  oidcBrowser?: string
  mfaCsrfCookie?: string
  oidcFlow?: string
  oidcState?: string
  oidcVerifier?: string
  oidcNonce?: string
  ownershipReauth?: string
  sessionCookieOnly?: boolean
  origin?: string
  requestId?: string
  lastEventId?: string
  signal?: AbortSignal
  // Multipart/streamed bodies (file version upload): fetch derives the
  // Content-Type (with boundary) instead of forcing application/json.
  rawBody?: boolean
  nativeMultipart?: string
  body?: BodyInit
}

export async function privateUIFetch(input: PrivateUIRequest): Promise<Response> {
  if (typeof window !== 'undefined') throw new Error('Private UI API adapter is server-only')
  if (!baseURL || !serviceCredential || !publicOrigin) {
    throw new Error('Private UI API server configuration is missing')
  }
  if (!input.path.startsWith('/') || input.path.startsWith('//')) {
    throw new Error('Private UI API path must be absolute and same-service')
  }

  const headers = new Headers({
    Authorization: `Bearer ${serviceCredential}`,
    Accept: 'application/json, application/problem+json',
  })
  const cookies: string[] = []
  if (input.session) cookies.push(`session=${input.session}`)
  if (input.optionalSession) cookies.push(`session=${input.optionalSession}`)
  if (input.setupCsrfCookie) cookies.push(`setup_csrf=${input.setupCsrfCookie}`)
  if (input.mfaChallenge) cookies.push(`mfa_challenge=${input.mfaChallenge}`)
  if (input.mfaCsrfCookie) cookies.push(`mfa_csrf=${input.mfaCsrfCookie}`)
  if (input.oidcFlow) cookies.push(`oidc_flow=${input.oidcFlow}`)
  if (input.oidcBrowser) cookies.push(`oidc_browser=${input.oidcBrowser}`)
  if (input.oidcState) cookies.push(`oidc_state=${input.oidcState}`)
  if (input.oidcVerifier) cookies.push(`oidc_verifier=${input.oidcVerifier}`)
  if (input.oidcNonce) cookies.push(`oidc_nonce=${input.oidcNonce}`)
  if (input.ownershipReauth) cookies.push(`ownership_reauth=${input.ownershipReauth}`)
  if (cookies.length > 0) headers.set('Cookie', cookies.join('; '))
  if (input.requestId) headers.set('X-Request-ID', input.requestId)
  if (input.lastEventId) headers.set('Last-Event-ID', input.lastEventId)
  if (input.body !== undefined && !input.rawBody) headers.set('Content-Type', 'application/json')
  if (input.nativeMultipart) {
    headers.set('Content-Type', input.nativeMultipart)
    headers.set('X-UI-Native-Form', '1')
  }
  if (input.method !== 'GET') {
    if (input.origin !== publicOrigin) throw new Error('Request origin does not match configured public origin')
    headers.set('Origin', input.origin)
    // Authenticated mutations need session + CSRF. Unauthenticated modes:
    // sign-in (exact origin only, no session/CSRF yet) and first-owner
    // setup (setup CSRF cookie/header pair; cookie never copied to header).
    // MFA uses the same cookie/header pair against the challenge cookie.
    if (input.unauthenticated) {
      if (input.session || input.csrf) throw new Error('Unauthenticated mutation must not carry session or CSRF token')
    } else if (input.sessionCookieOnly) {
      if (!input.session || input.csrf) throw new Error('Session-cookie-only mutation requires a session and no CSRF token')
    } else if (input.session) {
      if (!input.csrf) throw new Error('Authenticated mutation requires CSRF token')
      headers.set('X-CSRF-Token', input.csrf)
    } else if (input.setupCsrfCookie) {
      if (!input.csrf) throw new Error('Unauthenticated mutation requires setup CSRF pair')
      headers.set('X-CSRF-Token', input.csrf)
    } else if (input.mfaCsrfCookie) {
      if (!input.csrf) throw new Error('MFA mutation requires CSRF token')
      headers.set('X-CSRF-Token', input.csrf)
    } else {
      throw new Error('Authenticated mutation requires session and CSRF token')
    }
  }

  const url = new URL(input.path, baseURL)
  if (url.origin !== new URL(baseURL).origin) throw new Error('Private UI API path escaped configured service')
  const options: RequestInit & { duplex?: 'half' } = {
    method: input.method,
    headers,
    body: input.body,
    cache: 'no-store',
    redirect: 'manual',
    signal: input.signal,
  }
  if (input.nativeMultipart) options.duplex = 'half'
  return fetch(url, options)
}

export async function readProblem(response: Response): Promise<Problem | undefined> {
  if (response.headers.get('content-type')?.split(';', 1)[0] !== 'application/problem+json') return undefined
  return (await response.json()) as Problem
}

// Session+CSRF cookie-pair planting (DC-V18): the exact options every
// sign-in completion site used — path '/', secure per PUBLIC_ORIGIN
// scheme, httpOnly, sameSite lax, expiring at the Go-issued expiry.
// ctx is the caller's setCookie (this module is client-imported, so it
// cannot import react-start/server itself) or a Headers target for
// native Response handlers; csrfOnly plants only the CSRF cookie.
export type PlantSessionCookiesInput = {
  sessionSecret?: string
  csrfSecret?: string
  expiresAt: string | Date
  csrfOnly?: boolean
}

export type PlantSessionCookieOptions = {
  path: string
  secure: boolean
  httpOnly: boolean
  sameSite: 'lax'
  expires: Date
}

export type PlantSessionCookieSetter = (name: string, value: string, options: PlantSessionCookieOptions) => void

export function plantSessionCookies(ctx: PlantSessionCookieSetter | Headers, input: PlantSessionCookiesInput): void {
  const options: PlantSessionCookieOptions = {
    path: '/',
    secure: secureCookies,
    httpOnly: true,
    sameSite: 'lax',
    expires: input.expiresAt instanceof Date ? input.expiresAt : new Date(input.expiresAt),
  }
  const plant = (name: string, value: string) => {
    if (typeof ctx === 'function') {
      ctx(name, value, options)
    } else {
      ctx.append('Set-Cookie', `${name}=${encodeURIComponent(value)}; Path=/;${secureCookies ? ' Secure;' : ''} HttpOnly; SameSite=Lax; Expires=${options.expires.toUTCString()}`)
    }
  }
  if (!input.csrfOnly && input.sessionSecret) plant(sessionCookieName, input.sessionSecret)
  if (input.csrfSecret) plant(csrfCookieName, input.csrfSecret)
}

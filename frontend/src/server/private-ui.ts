import type { Problem } from './private-ui-types'

const env = (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env
const baseURL = env?.PRIVATE_UI_API_URL
const serviceCredential = env?.PRIVATE_UI_SERVICE_CREDENTIAL
export const publicOrigin = env?.PUBLIC_ORIGIN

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

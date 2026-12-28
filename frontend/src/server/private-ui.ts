import type { MutationOutcome, Problem } from './private-ui-types'

const env = (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env
const baseURL = env?.PRIVATE_UI_API_URL
const serviceCredential = env?.PRIVATE_UI_SERVICE_CREDENTIAL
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
// docs/contracts/private-ui-api.md and stay plain on every scheme, so https behavior is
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

// Advisory peek (FORM-08): network/parse failures and non-OK responses
// degrade to available so the client never blocks on a peek failure;
// submit-time validation stays authoritative. Config errors (missing
// credential/origin/session setup) rethrow so deployment mistakes surface
// instead of silently degrading. The 401 hook is a callback: importing
// clearSessionCookies here would cycle via session.ts.
export async function peekAvailable(
  fetchResponse: () => Promise<Response>,
  onUnauthorized?: () => void,
): Promise<{ available: boolean }> {
  try {
    const response = await fetchResponse()
    if (response.status === 401) onUnauthorized?.()
    if (!response.ok) return { available: true }
    const result = (await response.json().catch(() => null)) as { available?: boolean } | null
    return { available: result?.available !== false }
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    if (/credential|origin|PRIVATE_UI|session|configuration/i.test(message)) throw error
    return { available: true }
  }
}

// 401-clear (DC-V15): runs the clear callback on a 401 response and
// reports whether it fired, so callers can branch on it. Callback
// (not a direct clearSessionCookies import), as in peekAvailable above.
export function clearSessionOn401(response: { status: number } | null | undefined, clear: () => void): boolean {
  if (response?.status !== 401) return false
  clear()
  return true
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

// GET loader skeleton (DC-V2): 401 clears via callback and reports
// signed-out; per-endpoint denied statuses (and files' 404 -> not-found)
// map to bare discriminants; any other non-OK throws problem detail.
// The opt-in mapStatus covers endpoints whose non-OK mapping diverges
// (404 -> unavailable, 400 -> invalid, 409/code variants): it runs for
// non-OK responses after the 401 branch, receives the parsed problem,
// and returns its discriminant (bare string, or a status object when
// the variant carries extra fields) or null to fall through to the
// default denied/not-found table and then the problem-detail throw.
// parseError (3rd mapper arg) lets a mapper rethrow on malformed
// bodies only for the statuses whose discriminant derives from
// problem.code; status-only statuses still map with
// problem=undefined.
export type PrivateLoadResult<T, M extends boolean = false, X extends { status: string } = never> =
  | { status: 'ok'; data: T }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | (M extends true ? { status: 'not-found' } : never)
  | X

// X is explicit at call sites: TS does not infer it from the callback return.
export type PrivateStatusMapper<X extends { status: string }> = (
  status: number,
  problem: Problem | undefined,
  parseError: unknown,
) => X | X['status'] | null

export async function loadPrivateGet<T, M extends boolean = false, X extends { status: string } = never>(
  fetchResponse: () => Promise<Response>,
  options: {
    onUnauthorized: () => void
    deniedStatuses?: readonly number[]
    mapNotFound?: M
    mapStatus?: PrivateStatusMapper<X>
    errorMessage: string
  },
): Promise<PrivateLoadResult<T, M, X>> {
  const response = await fetchResponse()
  if (response.status === 401) {
    options.onUnauthorized()
    return { status: 'signed-out' }
  }
  if (!response.ok && options.mapStatus) {
    // Guarded so a mapped status still maps when the problem body is
    // malformed (status-only maps never read it before); an unmapped
    // fallthrough rethrows the parse error, as the throw branch did.
    let problem: Problem | undefined
    let parseError: unknown
    try {
      problem = await readProblem(response)
    } catch (error) {
      parseError = error
    }
    const mapped = options.mapStatus(response.status, problem, parseError)
    if (mapped !== null) {
      return (typeof mapped === 'string' ? { status: mapped } : mapped) as PrivateLoadResult<T, M, X>
    }
    if (options.deniedStatuses?.includes(response.status)) return { status: 'denied' }
    if (options.mapNotFound && response.status === 404)
      return { status: 'not-found' } as PrivateLoadResult<T, M, X>
    if (parseError !== undefined) throw parseError
    throw new Error(problem?.detail ?? options.errorMessage)
  }
  if (options.deniedStatuses?.includes(response.status)) return { status: 'denied' }
  if (options.mapNotFound && response.status === 404) return { status: 'not-found' } as PrivateLoadResult<T, M, X>
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? options.errorMessage)
  }
  return { status: 'ok', data: (await response.json()) as T }
}

// POST mutation outcome (DC-V3): 401 clears via callback but still returns
// the outcome; non-OK returns the problem, OK returns the JSON result.
export type PrivateMutationOutcome<T> = MutationOutcome<T>

export async function privateMutation<T>(
  fetchResponse: () => Promise<Response>,
  options: { onUnauthorized: () => void },
): Promise<PrivateMutationOutcome<T>> {
  const response = await fetchResponse()
  if (response.status === 401) options.onUnauthorized()
  if (!response.ok)
    return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

// Token peek (DC-V7): unauthenticated POST check for credential-token
// pages. The token travels only in the JSON body; origin falls back to
// the configured public origin because the document request running the
// loader may carry no Origin. Pure reads only (SELECT in Go): side-
// effecting continuations keep their own fetch. Non-OK throws the
// problem detail; OK returns the raw status JSON unchanged.
export async function loadTokenPeek<T>(input: {
  path: string
  token: string
  origin?: string
  requestId?: string
  optionalSession?: string
  errorMessage: string
}): Promise<T> {
  const response = await privateUIFetch({
    path: input.path,
    method: 'POST',
    unauthenticated: true,
    optionalSession: input.optionalSession,
    origin: input.origin ?? publicOrigin,
    requestId: input.requestId,
    body: JSON.stringify({ token: input.token }),
  })
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? input.errorMessage)
  }
  return (await response.json()) as T
}

// Endpoint adapters (DC-V4): context-carrying wrappers around privateUIFetch
// + loadPrivateGet/privateMutation. The sessionMiddleware context, a
// raw-cookie context, and native-handler locals all share this shape, so
// callers build it once and name only path/method/csrf/body per endpoint.
// Bodies are JSON values (objects/arrays stringified here, strings passed
// through); raw/multipart bodies keep using privateUIFetch directly.
export type PrivateUIContext = {
  session: string | undefined
  origin: string | undefined
  requestId: string | undefined
}

// JSON values: the typed branches exclude null, FormData, URLSearchParams
// and Blob, which would otherwise silently stringify to "{}"/"null".
// The trailing `object` branch exists only for legacy callers typed as
// bare `object`/`Record<string, unknown>`; fetchAuthed rejects those
// class bodies (and null) at runtime. Raw/multipart bodies keep using
// privateUIFetch directly.
export type JsonValue =
  | string
  | number
  | boolean
  | null
  | JsonValue[]
  | { [key: string]: JsonValue | undefined }

export type AuthedFetchInput = {
  path: string
  method: PrivateUIRequest['method']
  csrf?: string
  body?: string | { [key: string]: JsonValue | undefined } | JsonValue[] | Record<string, unknown> | object
  signal?: AbortSignal
}

export function fetchAuthed(context: PrivateUIContext, input: AuthedFetchInput): Promise<Response> {
  if (input.body !== undefined && typeof input.body === 'object') {
    if (
      input.body === null ||
      (typeof FormData !== 'undefined' && input.body instanceof FormData) ||
      (typeof Blob !== 'undefined' && input.body instanceof Blob) ||
      input.body instanceof URLSearchParams
    ) {
      throw new TypeError('fetchAuthed body must be a JSON value, not null/FormData/URLSearchParams/Blob')
    }
  }
  return privateUIFetch({
    path: input.path,
    method: input.method,
    session: context.session,
    origin: context.origin,
    requestId: context.requestId,
    csrf: input.csrf,
    signal: input.signal,
    body:
      input.body === undefined || typeof input.body === 'string'
        ? input.body
        : JSON.stringify(input.body),
  })
}

export async function loadAuthedGet<T, M extends boolean = false, X extends { status: string } = never>(
  context: PrivateUIContext,
  input: {
    path: string
    deniedStatuses?: readonly number[]
    mapNotFound?: M
    mapStatus?: PrivateStatusMapper<X>
    errorMessage: string
  },
  options: { onUnauthorized: () => void },
): Promise<PrivateLoadResult<T, M, X>> {
  return loadPrivateGet<T, M, X>(() => fetchAuthed(context, { path: input.path, method: 'GET' }), {
    onUnauthorized: options.onUnauthorized,
    deniedStatuses: input.deniedStatuses,
    mapNotFound: input.mapNotFound,
    mapStatus: input.mapStatus,
    errorMessage: input.errorMessage,
  })
}

export async function mutateAuthed<T>(
  context: PrivateUIContext,
  input: {
    path: string
    method?: Exclude<PrivateUIRequest['method'], 'GET'>
    csrf: string
    body?: string | { [key: string]: JsonValue | undefined } | JsonValue[] | Record<string, unknown> | object
  },
  options: { onUnauthorized: () => void },
): Promise<PrivateMutationOutcome<T>> {
  return privateMutation<T>(
    () =>
      fetchAuthed(context, {
        path: input.path,
        method: input.method ?? 'POST',
        csrf: input.csrf,
        body: input.body,
      }),
    options,
  )
}

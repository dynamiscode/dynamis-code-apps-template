import { createServerFn } from '@tanstack/react-start'
import { deleteCookie, getCookies, getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { MFAContext, MFAVerifiedResult, Problem } from './private-ui-types'
import { loadPrivateGet, privateUIFetch, publicOrigin, readProblem, csrfCookieName, mfaChallengeCookieName as CHALLENGE_COOKIE, mfaCsrfCookieName as CSRF_COOKIE, secureCookies, sessionCookieName } from './private-ui'
const cookieOptions = { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' as const }

function clearMFAChallengeCookies() {
  deleteCookie(CHALLENGE_COOKIE, cookieOptions)
  deleteCookie(CSRF_COOKIE, cookieOptions)
}

export type MFAContextView = {
  methods: MFAContext['methods']
  expiresAt: string
  csrfToken: string
  passkeyOptions?: string
}

export type MFAContextLoad =
  | { outcome: 'ready'; context: MFAContextView; csrf: string }
  | { outcome: 'challenge_ended' }

export const loadMFAContext = createServerFn({ method: 'GET' }).handler(async (): Promise<MFAContextLoad> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  // MFA challenge-cookie mode (mfaChallenge) has no fetchAuthed/loadAuthedGet equivalent; keep privateUIFetch direct.
  const result = await loadPrivateGet<MFAContext>(
    () =>
      privateUIFetch({
        path: '/_internal/ui/v1/auth/mfa-context',
        method: 'GET',
        mfaChallenge: getCookies()[CHALLENGE_COOKIE],
        requestId: getRequestHeader('x-request-id'),
      }),
    {
      onUnauthorized: () => clearMFAChallengeCookies(),
      errorMessage: 'Unable to load verification options',
    },
  )
  if (result.status !== 'ok') return { outcome: 'challenge_ended' }
  const raw = result.data
  const context: MFAContextView = {
    methods: raw.methods,
    expiresAt: raw.expiresAt,
    csrfToken: raw.csrfToken,
    passkeyOptions: raw.passkeyOptions ? JSON.stringify(raw.passkeyOptions) : undefined,
  }
  if (context.csrfToken) {
    setCookie(CSRF_COOKIE, context.csrfToken, { ...cookieOptions, expires: new Date(context.expiresAt) })
  }
  return { outcome: 'ready', context, csrf: context.csrfToken }
})

export type MFAVerifyOutcome =
  | { outcome: 'signed_in'; returnTo: string }
  | { outcome: 'error'; status: number; problem: Problem | null }
  | { outcome: 'challenge_ended' }

// Secrets from Go stop here: success sets the __Host session cookies and
// clears the challenge cookies, so no session or challenge value reaches
// browser-visible data.
async function completeMFAVerify(
  path: string,
  body: string,
  csrf: string,
  fallbackReturnTo: string,
): Promise<MFAVerifyOutcome> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  if (!publicOrigin || getRequestHeader('origin') !== publicOrigin || !csrf || csrf !== cookies[CSRF_COOKIE]) {
    return { outcome: 'error', status: 403, problem: null }
  }
  // MFA challenge-cookie pair has no fetchAuthed equivalent; keep privateUIFetch direct.
  const response = await privateUIFetch({
    path,
    method: 'POST',
    mfaChallenge: cookies[CHALLENGE_COOKIE],
    mfaCsrfCookie: cookies[CSRF_COOKIE],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body,
  })
  if (!response.ok) {
    const problem = (await readProblem(response)) ?? null
    if (problem?.code === 'mfa-challenge-invalid') {
      clearMFAChallengeCookies()
      return { outcome: 'challenge_ended' }
    }
    return { outcome: 'error', status: response.status, problem }
  }
  const result = (await response.json()) as MFAVerifiedResult
  const options = { ...cookieOptions, expires: new Date(result.expiresAt) }
  setCookie(sessionCookieName, result.sessionSecret, options)
  setCookie(csrfCookieName, result.csrfSecret, options)
  clearMFAChallengeCookies()
  return { outcome: 'signed_in', returnTo: result.returnTo === '/' ? fallbackReturnTo : result.returnTo }
}

export type MFAVerifyCodeInput = { code: string; returnTo?: string; csrf: string }

export const verifyMFATOTP = createServerFn({ method: 'POST' })
  .validator((input: MFAVerifyCodeInput) => input)
  .handler(async ({ data }): Promise<MFAVerifyOutcome> => {
    const { csrf, ...body } = data
    return completeMFAVerify('/_internal/ui/v1/auth/mfa/verify-totp', JSON.stringify(body), csrf, body.returnTo ?? '/')
  })

export const verifyMFARecovery = createServerFn({ method: 'POST' })
  .validator((input: MFAVerifyCodeInput) => input)
  .handler(async ({ data }): Promise<MFAVerifyOutcome> => {
    const { csrf, ...body } = data
    return completeMFAVerify('/_internal/ui/v1/auth/mfa/verify-recovery', JSON.stringify(body), csrf, body.returnTo ?? '/')
  })

export type MFAPasskeyInput = { assertion: Record<string, unknown>; returnTo?: string; csrf: string }

// The assertion crosses verbatim: Go's WebAuthn completion reads it from the
// request body, exactly as the legacy passkey login posted it.
export const verifyMFAPasskey = createServerFn({ method: 'POST' })
  .validator((input: MFAPasskeyInput) => input)
  .handler(async ({ data }): Promise<MFAVerifyOutcome> =>
    completeMFAVerify(
      '/_internal/ui/v1/auth/mfa/verify-passkey',
      JSON.stringify(data.assertion),
      data.csrf,
      data.returnTo ?? '/',
    ),
  )

export type MFACancelOutcome =
  | { outcome: 'canceled' }
  | { outcome: 'error'; status: number; problem: Problem | null }
  | { outcome: 'challenge_ended' }

export const cancelMFAChallenge = createServerFn({ method: 'POST' })
  .validator((input: { csrf: string }) => input)
  .handler(async ({ data }): Promise<MFACancelOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    // MFA challenge-cookie pair has no fetchAuthed equivalent; keep privateUIFetch direct.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/auth/mfa/cancel',
      method: 'POST',
      mfaChallenge: cookies[CHALLENGE_COOKIE],
      mfaCsrfCookie: cookies[CSRF_COOKIE],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: '{}',
    })
    if (!response.ok) {
      const problem = (await readProblem(response)) ?? null
      if (problem?.code === 'mfa-challenge-invalid') {
        clearMFAChallengeCookies()
        return { outcome: 'challenge_ended' }
      }
      return { outcome: 'error', status: response.status, problem }
    }
    clearMFAChallengeCookies()
    return { outcome: 'canceled' }
  })

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { deleteCookie, getCookies, getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type {
  InvitationContinuationAcceptResult,
  InvitationContinuationBeginResult,
  InvitationContinuationOffer,
} from './private-ui-types'
import { fetchAuthed, privateUIFetch, readProblem, csrfCookieName, invitationHandoffBindingCookieName as invitationHandoffBindingCookie, invitationHandoffCookieName as invitationHandoffCookie, secureCookies, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

// The return handoff is a credential pair minted by Go (BeginInvitationReturn)
// and carried only in HttpOnly cookies between the BFF and the browser; it
// travels to Go in POST JSON bodies, never in a URL or query. Both cookies
// stop here: accepted, consumed, or stale handoffs are cleared server-side.
const handoffCookieOptions = {
  path: '/',
  secure: secureCookies,
  httpOnly: true,
  sameSite: 'lax' as const,
}

function readHandoff(): { token: string; binding: string } | null {
  const cookies = getCookies()
  const token = cookies[invitationHandoffCookie]
  const binding = cookies[invitationHandoffBindingCookie]
  if (!token || !binding) return null
  return { token, binding }
}

function clearInvitationHandoffCookies() {
  deleteCookie(invitationHandoffCookie, handoffCookieOptions)
  deleteCookie(invitationHandoffBindingCookie, handoffCookieOptions)
}

export type BeginInvitationContinuationOutcome =
  | { outcome: 'begun'; signedIn: boolean }
  | { outcome: 'token_invalid' }
  | { outcome: 'error'; detail: string | undefined }

// beginInvitationContinuation mirrors the legacy landing sign-in start: mint
// the return handoff for a live invitation secret and store it in cookies.
// A signed-in caller forwards session + CSRF; Go rechecks both.
export const beginInvitationContinuation = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<BeginInvitationContinuationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const session = cookies[sessionCookieName]
    const csrf = cookies[csrfCookieName]
    const signedIn = Boolean(session && csrf)
    // Direct privateUIFetch (not fetchAuthed): signed-in vs unauthenticated mode is conditional on the session/CSRF cookie pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/invitations/continue/begin',
      method: 'POST',
      ...(signedIn ? { session, csrf } : { unauthenticated: true }),
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      if (problem?.code === 'invitation-token-invalid') return { outcome: 'token_invalid' }
      if (response.status === 401) clearSessionCookies()
      return { outcome: 'error', detail: problem?.detail }
    }
    const result = (await response.json()) as InvitationContinuationBeginResult
    if (!result.handoffToken || !result.handoffBinding || !result.expiresAt) {
      throw new Error('Invitation continuation handoff is incomplete')
    }
    const options = { ...handoffCookieOptions, expires: new Date(result.expiresAt) }
    setCookie(invitationHandoffCookie, result.handoffToken, options)
    setCookie(invitationHandoffBindingCookie, result.handoffBinding, options)
    return { outcome: 'begun', signedIn }
  })

export type InvitationContinuationLoadResult =
  | { status: 'ok'; offer: InvitationContinuationOffer; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'unavailable' }

// loadInvitationContinuation peeks at the offer without consuming the
// handoff. A live handoff with no valid session reports signed-out so the
// route can redirect to sign-in with a safe return; a dead handoff reports
// unavailable first, exactly like the legacy continue page.
export const loadInvitationContinuation = createServerFn({ method: 'GET' }).handler(
  async (): Promise<InvitationContinuationLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const handoff = readHandoff()
    if (!handoff) return { status: 'unavailable' }
    const cookies = getCookies()
    const session = cookies[sessionCookieName]
    const csrf = cookies[csrfCookieName]
    if (!session || !csrf) return { status: 'signed-out' }
    const response = await fetchAuthed(
      {
        session,
        origin: getRequestHeader('origin') ?? (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env?.PUBLIC_ORIGIN,
        requestId: getRequestHeader('x-request-id'),
      },
      {
      path: '/_internal/ui/v1/invitations/continue/check',
      method: 'POST',
      csrf,
      body: JSON.stringify({ handoffToken: handoff.token, handoffBinding: handoff.binding }),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 404) {
      clearInvitationHandoffCookies()
      return { status: 'unavailable' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the invitation')
    }
    return {
      status: 'ok',
      offer: (await response.json()) as InvitationContinuationOffer,
      csrf: csrf ?? null,
    }
  },
)

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek: Go invitationContinuationCheck reads the handoff via
// InvitationForReturn (SELECT only; consumed_at rejects reuse, nothing
// writes, consumes, or audits). The only BFF side effects are idempotent
// cookie clears on 401 (session) / 404 (handoff); a refetch after a clear
// short-circuits before any Go call. No input: the handoff pair stays in
// HttpOnly cookies server-side and never enters a key or page data.
export function invitationContinuationOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['invitation-continuation-check'] as const,
    queryFn: () => loadInvitationContinuation(),
  })
}

export type AcceptInvitationContinuationOutcome =
  | { outcome: 'accepted'; workspaceId: number; notificationFailed: boolean }
  | { outcome: 'signed-out' }
  | { outcome: 'unavailable' }
  | { outcome: 'refused'; code: string; detail: string | undefined }

export const acceptInvitationContinuation = createServerFn({ method: 'POST' })
  .validator((input: { csrf: string }) => input)
  .handler(async ({ data }): Promise<AcceptInvitationContinuationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const handoff = readHandoff()
    if (!handoff) return { outcome: 'unavailable' }
    const response = await fetchAuthed(
      { session: getCookies()[sessionCookieName], origin: getRequestHeader('origin'), requestId: getRequestHeader('x-request-id') },
      {
      path: '/_internal/ui/v1/invitations/continue/accept',
      method: 'POST',
      csrf: data.csrf,
      body: JSON.stringify({ handoffToken: handoff.token, handoffBinding: handoff.binding }),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { outcome: 'signed-out' }
    }
    if (response.status === 404) {
      clearInvitationHandoffCookies()
      return { outcome: 'unavailable' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      return { outcome: 'refused', code: problem?.code ?? 'invitation-accept-failed', detail: problem?.detail }
    }
    const result = (await response.json()) as InvitationContinuationAcceptResult
    clearInvitationHandoffCookies()
    return { outcome: 'accepted', workspaceId: result.workspaceId, notificationFailed: result.notificationFailed }
  })

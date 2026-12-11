import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { deleteCookie, getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ManagedContinuationAcceptResult,
  ManagedContinuationOffer,
} from './private-ui-types'
import { clearSessionCookies } from './session'
import { fetchAuthed, readProblem, csrfCookieName, managedInvitationBindingCookieName as managedHandoffBindingCookie, managedInvitationHandoffCookieName as managedHandoffCookie, secureCookies, sessionCookieName } from './private-ui'

// The managed return handoff is a credential pair minted by Go
// (BeginManagedWorkspaceInvitationReturn at managed start) and carried only
// in HttpOnly cookies; it travels to Go in POST JSON bodies, never a URL.
// Accepted, declined, or stale handoffs are cleared server-side.
const handoffCookieOptions = {
  path: '/',
  secure: secureCookies,
  httpOnly: true,
  sameSite: 'lax' as const,
}

function readHandoff(): { token: string; binding: string } | null {
  const cookies = getCookies()
  const token = cookies[managedHandoffCookie]
  const binding = cookies[managedHandoffBindingCookie]
  if (!token || !binding) return null
  return { token, binding }
}

function clearManagedHandoffCookies() {
  deleteCookie(managedHandoffCookie, handoffCookieOptions)
  deleteCookie(managedHandoffBindingCookie, handoffCookieOptions)
}

export type ManagedInvitationContinuationLoadResult =
  | { status: 'ok'; offer: ManagedContinuationOffer; csrf: string | null }
  | { status: 'identity-required'; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'unavailable' }

// loadManagedInvitationContinuation peeks at the offer without consuming the
// handoff. A live handoff with no valid session reports signed-out so the
// route redirects to sign-in with a safe return; a dead handoff reports
// unavailable first, exactly like the legacy continue page.
export const loadManagedInvitationContinuation = createServerFn({ method: 'GET' }).handler(
  async (): Promise<ManagedInvitationContinuationLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const handoff = readHandoff()
    if (!handoff) return { status: 'unavailable' }
    const cookies = getCookies()
    const session = cookies[sessionCookieName]
    const csrf = cookies[csrfCookieName]
    if (!session || !csrf) return { status: 'signed-out' }
    const context = {
      session,
      origin: getRequestHeader('origin') ?? (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env?.PUBLIC_ORIGIN,
      requestId: getRequestHeader('x-request-id'),
    }
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/managed-invitations/continue/check',
      method: 'POST',
      csrf,
      body: { handoffToken: handoff.token, handoffBinding: handoff.binding },
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 404) {
      clearManagedHandoffCookies()
      return { status: 'unavailable' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the invitation')
    }
    const offer = (await response.json()) as ManagedContinuationOffer
    if (!offer.available) return { status: 'identity-required', csrf: csrf ?? null }
    return { status: 'ok', offer, csrf: csrf ?? null }
  },
)

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek: Go managedContinuationCheck peeks via
// ManagedWorkspaceInvitationOffer (SELECT only; nothing writes, consumes,
// or audits). The only BFF side effects are idempotent cookie clears on
// 401 (session) / 404 (handoff); a refetch after a clear short-circuits
// before any Go call. No input: the handoff pair stays in HttpOnly cookies
// server-side and never enters a key or page data.
export function managedInvitationContinuationOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['managed-invitation-continuation-check'] as const,
    queryFn: () => loadManagedInvitationContinuation(),
  })
}

export type AcceptManagedInvitationContinuationOutcome =
  | { outcome: 'accepted'; workspaceId: number }
  | { outcome: 'signed-out' }
  | { outcome: 'unavailable' }
  | { outcome: 'refused'; code: string; detail: string | undefined }

export const acceptManagedInvitationContinuation = createServerFn({ method: 'POST' })
  .validator((input: { csrf: string; name: string; locale: string }) => input)
  .handler(async ({ data }): Promise<AcceptManagedInvitationContinuationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const handoff = readHandoff()
    if (!handoff) return { outcome: 'unavailable' }
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/managed-invitations/continue/accept',
      method: 'POST',
      csrf: data.csrf,
      body: {
        handoffToken: handoff.token,
        handoffBinding: handoff.binding,
        name: data.name,
        locale: data.locale,
      },
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { outcome: 'signed-out' }
    }
    if (response.status === 404) {
      clearManagedHandoffCookies()
      return { outcome: 'unavailable' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      return { outcome: 'refused', code: problem?.code ?? 'managed-accept-failed', detail: problem?.detail }
    }
    const result = (await response.json()) as ManagedContinuationAcceptResult
    clearManagedHandoffCookies()
    return { outcome: 'accepted', workspaceId: result.workspaceId }
  })

export type DeclineManagedInvitationContinuationOutcome =
  | { outcome: 'declined' }
  | { outcome: 'signed-out' }
  | { outcome: 'unavailable' }
  | { outcome: 'refused'; code: string; detail: string | undefined }

export const declineManagedInvitationContinuation = createServerFn({ method: 'POST' })
  .validator((input: { csrf: string }) => input)
  .handler(async ({ data }): Promise<DeclineManagedInvitationContinuationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const handoff = readHandoff()
    if (!handoff) return { outcome: 'unavailable' }
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/managed-invitations/continue/decline',
      method: 'POST',
      csrf: data.csrf,
      body: { handoffToken: handoff.token, handoffBinding: handoff.binding },
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { outcome: 'signed-out' }
    }
    if (response.status === 404) {
      clearManagedHandoffCookies()
      return { outcome: 'unavailable' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      return { outcome: 'refused', code: problem?.code ?? 'managed-action-failed', detail: problem?.detail }
    }
    clearManagedHandoffCookies()
    return { outcome: 'declined' }
  })

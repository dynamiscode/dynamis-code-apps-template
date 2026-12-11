import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { InvitationLandingRegisterResult, InvitationLandingStatus } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, sessionCookieName } from './private-ui'

// The invitation secret is a credential: it travels only in the JSON body
// between this server and Go, never in a URL query, log line, or page data
// beyond the route's own path parameter. Both functions are POST so
// client-side navigation also keeps the secret out of the URL.

export const loadInvitationLanding = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<InvitationLandingStatus> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Peeking never mutates and the caller is this server (the document
    // request that runs the loader may carry no Origin); fall back to the
    // configured public origin the Go middleware expects. The visitor's
    // session cookie, when present, is forwarded so Go can report whether
    // the page is authenticated; it grants nothing on this read.
    // Direct privateUIFetch (not fetchAuthed): unauthenticated peek + optionalSession have no fetchAuthed fields.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/invitations/landing/check',
      method: 'POST',
      unauthenticated: true,
      optionalSession: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin') ?? publicOrigin,
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to check the invitation link')
    }
    return (await response.json()) as InvitationLandingStatus
  })

export type SendInvitationVerificationOutcome =
  | { outcome: 'sent'; email: string }
  | { outcome: 'token_invalid' }
  | { outcome: 'delivery_failed'; detail: string }
  | { outcome: 'error'; detail: string | undefined }

// Sends the new-account verification email. The emailed link carries a fresh
// proof secret for the /invitations/$token/verify page (DCS-382); the
// invitation secret itself never leaves this server-to-Go body.
export const sendInvitationVerification = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<SendInvitationVerificationOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated registration carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/invitations/landing/register',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      switch (problem?.code) {
        case 'invitation-token-invalid':
          return { outcome: 'token_invalid' }
        case 'invitation-delivery-failed':
          return { outcome: 'delivery_failed', detail: problem.detail }
        default:
          return { outcome: 'error', detail: problem?.detail }
      }
    }
    const result = (await response.json()) as InvitationLandingRegisterResult
    return { outcome: 'sent', email: result.email }
  })

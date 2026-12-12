import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { ManagedInvitationStartStatus } from './private-ui-types'
import { privateUIFetch, readProblem, managedInvitationBindingCookieName, managedInvitationHandoffCookieName, secureCookies } from './private-ui'

// The invitation secret is a credential: it travels only in the JSON body
// between this server and Go, never in a URL query, log line, or page data.
// A usable secret opens a return handoff in Go; the handoff token and
// binding stop here as __Host cookies for the continuation page (DCS-390)
// and never reach browser-visible data.
const publicOrigin = (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env?.PUBLIC_ORIGIN
export const startManagedInvitation = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<{ valid: boolean }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/managed-invitations/start',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin') ?? publicOrigin,
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ token: data.token }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to check the invitation link')
    }
    const result = (await response.json()) as ManagedInvitationStartStatus
    if (!result.valid) return { valid: false }
    if (!result.handoffToken || !result.binding || !result.expiresAt) {
      throw new Error('Managed invitation handoff is incomplete')
    }
    const options = {
      path: '/',
      secure: secureCookies,
      httpOnly: true,
      sameSite: 'lax' as const,
      expires: new Date(result.expiresAt),
    }
    setCookie(managedInvitationHandoffCookieName, result.handoffToken, options)
    setCookie(managedInvitationBindingCookieName, result.binding, options)
    return { valid: true }
  })

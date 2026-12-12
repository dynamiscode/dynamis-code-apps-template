import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, managedInvitationBindingCookieName, managedInvitationHandoffCookieName, secureCookies, sessionCookieName } from './private-ui'
import type { CompleteInvitationProofResponse, CompleteManagedInvitationProofResponse } from './private-ui-types'

const escapeHTML = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')

export async function handleNativeInvitationProof(request: Request, token: string, managed: boolean): Promise<Response> {
  const headers = new Headers({
    'Cache-Control': 'private, no-store',
    'Referrer-Policy': 'strict-origin',
    'X-Content-Type-Options': 'nosniff',
    'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'",
  })
  const path = managed ? `/managed-invitations/verify/${encodeURIComponent(token)}` : `/invitations/${encodeURIComponent(token)}/verify`
  const page = (message: string, status: number, retry: boolean) => {
    headers.set('Content-Type', 'text/html; charset=utf-8')
    const form = retry ? `<form method="post" action="${escapeHTML(path)}"><label>Password <input name="password" type="password" required minlength="12" maxlength="1024" autocomplete="new-password"></label><button type="submit">Create account</button></form>` : ''
    return new Response(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Workspace invitation</title></head><body><main><h1>Workspace invitation</h1><p role="alert">${escapeHTML(message)}</p>${form}<p><a href="/">Home</a></p></main></body></html>`, { status, headers })
  }
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return page('This request could not be verified. Return to the invitation and try again.', 403, false)
  let form: FormData
  try { form = await request.formData() } catch { return page('The request could not be read. Try again.', 400, true) }
  const password = form.get('password')
  if (typeof password !== 'string') return page('Enter a password and try again.', 400, true)
  try {
    // Direct privateUIFetch (not fetchAuthed): unauthenticated completion carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: managed ? '/_internal/ui/v1/managed-invitations/proof/complete' : '/_internal/ui/v1/invitations/proof/complete',
      method: 'POST', unauthenticated: true, origin: request.headers.get('origin') ?? undefined,
      requestId: request.headers.get('x-request-id') ?? undefined,
      body: JSON.stringify({ token, password }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      if (problem?.code === 'invitation-token-invalid' || problem?.code === 'managed-invitation-token-invalid') return page('This invitation is unavailable. Ask the sender for a new invitation.', 400, false)
      if (problem?.code === 'invitation-password-invalid' || problem?.code === 'managed-invitation-password-invalid') return page(problem.detail, 400, true)
      return page('The account could not be created. Check the password or ask the sender for a new invitation.', 400, true)
    }
    const cookie = (name: string, value: string, expires: string) => headers.append('Set-Cookie', `${name}=${encodeURIComponent(value)}; Path=/;${secureCookies ? ' Secure;' : ''} HttpOnly; SameSite=Lax; Expires=${new Date(expires).toUTCString()}`)
    if (managed) {
      const result = (await response.json()) as CompleteManagedInvitationProofResponse
      if (!result.handoffToken || !result.binding || !result.handoffExpiresAt) throw new Error('Managed invitation completion handoff is incomplete')
      cookie(managedInvitationHandoffCookieName, result.handoffToken, result.handoffExpiresAt)
      cookie(managedInvitationBindingCookieName, result.binding, result.handoffExpiresAt)
      if (result.sessionSecret && result.csrfSecret && result.sessionExpiresAt) {
        cookie(sessionCookieName, result.sessionSecret, result.sessionExpiresAt)
        cookie(csrfCookieName, result.csrfSecret, result.sessionExpiresAt)
        headers.set('Location', '/managed-invitations/continue')
      } else {
        headers.set('Location', '/login?return_to=%2Fmanaged-invitations%2Fcontinue')
      }
    } else {
      const result = (await response.json()) as CompleteInvitationProofResponse
      if (!result.sessionSecret || !result.csrfSecret || !result.expiresAt || !result.workspaceId) throw new Error('Invitation completion handoff is incomplete')
      cookie(sessionCookieName, result.sessionSecret, result.expiresAt)
      cookie(csrfCookieName, result.csrfSecret, result.expiresAt)
      if (result.notificationFailed) return page('You joined the workspace, but a membership notification could not be delivered. Tell the workspace owner.', 200, false)
      headers.set('Location', '/')
    }
    return new Response(null, { status: 303, headers })
  } catch {
    return page('The account could not be created. Try again or ask the sender for a new invitation.', 502, true)
  }
}

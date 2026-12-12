import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { RecoveryCodesResult, TOTPEnrollment } from './private-ui-types'
import { clearSessionCookies } from './session'

const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
const hidden = (name: string, value: string) => `<input type="hidden" name="${escape(name)}" value="${escape(value)}">`

export const handleSecurityForm = createServerOnlyFn(async (request: Request): Promise<Response> => {
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const redirect = (location: string) => new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
  const page = (body: string, status = 200) => new Response(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Security</title></head><body><main><h1>Security</h1>${body}<p><a href="/account/security">Back to security</a></p></main></body></html>`, { status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" } })
  const fail = (message: string, status: number) => page(`<p role="alert">${escape(message)}</p>`, status)
  if (!session) return redirect('/login?return_to=%2Faccount%2Fsecurity')
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return fail('Request denied.', 403)
  let form: FormData
  try { form = await request.formData() } catch { return fail('Invalid request.', 400) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail('Request denied.', 403)
  const action = value('action')
  const challenge = value('challenge')
  let path: string
  let body: object
  switch (action) {
    case 'totp-start':
      path = 'totp/start'; body = { password: value('password') }; break
    case 'totp-complete':
      path = 'totp/complete'; body = { challenge, code: value('code') }; break
    case 'totp-remove':
      path = 'totp/remove'; body = { password: value('password'), confirm: value('confirm') === 'yes' }; break
    case 'passkey-remove':
      path = 'passkey/remove'; body = { passkeyId: value('passkeyId'), password: value('password'), confirm: value('confirm') === 'yes' }; break
    default:
      return fail('This action requires JavaScript or is invalid.', 400)
  }
  const completeForm = () => `<form method="post" action="/account/security">${hidden('action', 'totp-complete')}${hidden('csrf', csrf)}${hidden('challenge', challenge)}<label>Authenticator code <input name="code" inputmode="numeric" autocomplete="one-time-code" required minlength="6" maxlength="9"></label><button type="submit">Confirm authenticator</button></form>`
  let response: Response
  try {
    response = await privateUIFetch({ path: `/_internal/ui/v1/account/security/${path}`, method: 'POST', session, csrf, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined, body: JSON.stringify(body) })
  } catch {
    return fail('The request could not be completed. Try again.', 502)
  }
  if (!response.ok) {
    const problem = await readProblem(response)
    if (problem?.code?.startsWith('session-')) {
      clearSessionCookies()
      return redirect('/login?return_to=%2Faccount%2Fsecurity')
    }
    const message = problem?.code === 'reauthentication-failed' ? 'Current password is incorrect.' : problem?.code === 'mfa-code-invalid' ? 'Authenticator code is invalid. Try again.' : problem?.code === 'mfa-last-factor' ? 'You cannot remove the last authentication factor.' : problem?.code === 'confirmation-required' ? 'Confirm removal and try again.' : 'The request could not be completed. Try again.'
    return page(`<p role="alert">${escape(message)}</p>${action === 'totp-complete' && problem?.code === 'mfa-code-invalid' ? completeForm() : ''}`, response.status)
  }
  if (action === 'totp-remove' || action === 'passkey-remove') {
    clearSessionCookies()
    return redirect('/login')
  }
  if (action === 'totp-start') {
    const enrollment = (await response.json()) as TOTPEnrollment
    const completion = `<form method="post" action="/account/security">${hidden('action', 'totp-complete')}${hidden('csrf', csrf)}${hidden('challenge', enrollment.challenge)}<label>Authenticator code <input name="code" inputmode="numeric" autocomplete="one-time-code" required minlength="6" maxlength="9"></label><button type="submit">Confirm authenticator</button></form>`
    return page(`<p>Setup key: <code>${escape(enrollment.secret)}</code></p><p>Setup link: <code>${escape(enrollment.otpauthUrl)}</code></p>${completion}`)
  }
  const result = (await response.json()) as RecoveryCodesResult
  return page(`<h2>Recovery codes</h2><p>Store these codes safely. Each code can only be used once.</p><ul>${result.recoveryCodes.map((code) => `<li><code>${escape(code)}</code></li>`).join('')}</ul>`)
})

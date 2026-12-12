import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import type { WorkspaceAPITokensContext } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export const handleWorkspaceTokenForm = createServerOnlyFn(async (request: Request, workspaceId: number, kind: 'tokens' | 'member-tokens'): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'Referrer-Policy': 'same-origin', 'X-Content-Type-Options': 'nosniff' }
  const base = `/workspaces/${workspaceId}/settings/${kind}`
  const redirect = (location: string) => new Response(null, { status: 303, headers: { ...headers, Location: location } })
  const page = (content: string, status = 200) => new Response(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>API tokens</title></head><body><main><h1>API tokens</h1>${content}<p><a href="${base}">Back to tokens</a></p></main></body></html>`, { status, headers })
  const cookies = getCookies()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin || !Number.isSafeInteger(workspaceId) || workspaceId < 1) return page('<p role="alert">Request denied.</p>', 403)
  if (!cookies[sessionCookieName]) return redirect(`/login?return_to=${encodeURIComponent(base)}`)
  let form: FormData
  try { form = await request.formData() } catch { return page('<p role="alert">Invalid form.</p>', 400) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return page('<p role="alert">Request denied.</p>', 403)
  const action = value('action')
  if (action !== 'create' && action !== 'revoke' && !(kind === 'member-tokens' && action === 'update')) return page('<p role="alert">Invalid action.</p>', 400)
  const scopes = form.getAll('scope').filter((entry): entry is string => typeof entry === 'string')
  const body = kind === 'tokens'
    ? action === 'create' ? { name: value('name').trim(), scopes, ...(value('expires_at').trim() ? { expiresAt: value('expires_at').trim() } : {}) } : { tokenId: value('token_id'), confirm: value('confirm') === 'yes' }
    : action === 'create' ? { memberId: Number(value('member_id')), name: value('name'), scopes: value('scopes'), expiresAt: value('expires_at') } : action === 'update' ? { memberId: Number(value('member_id')), tokenId: Number(value('token_id')), scopes: value('scopes') } : { memberId: Number(value('member_id')), tokenId: Number(value('token_id')) }
  let response: Response | null = null
  try {
    response = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/${kind}/${action}`, method: 'POST', session: cookies[sessionCookieName], csrf, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined, body: JSON.stringify(body) })
  } catch {
    // Preserve submitted values when the service is unavailable.
  }
  if (response?.status === 401) return redirect(`/login?return_to=${encodeURIComponent(base)}`)
  if (response?.ok) {
    const result: { secret?: string } = await response.json()
    if (result.secret) return page(`<p role="status">Copy this token now. It will not be shown again.</p><code>${escapeHTML(result.secret)}</code>`)
    return page('<p role="status">Request processed. This does not confirm whether a change was made.</p>')
  }
  const problem = response ? await readProblem(response) : null
  const fieldErrors = problem && 'fields' in problem && typeof problem.fields === 'object' && problem.fields !== null
    ? Object.values(problem.fields).filter((message): message is string => typeof message === 'string')
    : []
  const hidden = (name: string, input: string) => `<input type="hidden" name="${name}" value="${escapeHTML(input)}">`
  const field = (name: string, label: string, type = 'text') => `<label>${label} <input name="${name}" type="${type}" value="${escapeHTML(value(name))}"></label>`
  let availableScopes = scopes
  if (kind === 'tokens' && action === 'create') {
    try {
      const contextResponse = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/tokens`, method: 'GET', session: cookies[sessionCookieName] })
      if (contextResponse.ok) {
        const context: WorkspaceAPITokensContext = await contextResponse.json()
        availableScopes = context.scopes.map((scope) => scope.permission)
      }
    } catch {
      // Keep the submitted scopes available for retry.
    }
  }
  const fields = kind === 'tokens'
    ? action === 'create' ? `${field('name', 'Token name')}${availableScopes.map((scope) => `<label><input type="checkbox" name="scope" value="${escapeHTML(scope)}"${scopes.includes(scope) ? ' checked' : ''}>${escapeHTML(scope)}</label>`).join('')}${field('expires_at', 'Expires on', 'date')}` : `${hidden('token_id', value('token_id'))}<label><input type="checkbox" name="confirm" value="yes" required> Confirm revocation</label>`
    : `${field('member_id', 'Member ID', 'number')}${action === 'create' ? field('name', 'Token name') : field('token_id', 'Token ID', 'number')}${action !== 'revoke' ? field('scopes', 'Scopes') : ''}${action === 'create' ? field('expires_at', 'Expires on', 'date') : ''}`
  return page(`<p role="alert">${escapeHTML(problem?.detail ?? 'The request could not be completed. Review the values and try again.')}</p>${fieldErrors.length ? `<ul>${fieldErrors.map((message) => `<li>${escapeHTML(message)}</li>`).join('')}</ul>` : ''}<form method="post" action="${base}">${hidden('csrf', csrf)}${hidden('action', action)}${fields}<button type="submit">Try again</button></form>`, response?.status ?? 503)
})

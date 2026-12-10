import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin } from './private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export async function submitDueActionForm(request: Request, workspaceId: string): Promise<Response> {
  const id = Number(workspaceId)
  const origin = request.headers.get('origin')
  const cookies = getCookies()
  if (origin !== publicOrigin || !Number.isInteger(id) || id < 1 || !cookies['__Host-session']) {
    return new Response('Request not permitted.', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
  }
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  const operation = field('operation')
  if (!['complete', 'reschedule', 'reopen'].includes(operation) || !field('csrf')) {
    return new Response('Invalid request.', { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
  }
  const base = `/_internal/ui/v1/workspaces/${id}/engagements/actions`
  const queue = `/workspaces/${encodeURIComponent(workspaceId)}/engagements/actions`
  const query = new URLSearchParams()
  if (field('filter')) query.set('filter', field('filter'))
  if (field('owner')) query.set('owner', field('owner'))
  if (field('page')) query.set('page', field('page'))
  const returnTo = queue + (query.size ? `?${query}` : '')
  const response = await privateUIFetch({
    path: `${base}/${operation}`, method: 'POST', session: cookies['__Host-session'], csrf: field('csrf'), origin,
    body: JSON.stringify({ engagementId: field('engagementId'), version: Number(field('version')), dueDate: operation === 'reschedule' ? field('dueDate') : undefined, historyId: operation === 'reopen' ? Number(field('historyId')) : undefined }),
  })
  if (response.ok) {
    query.set('status', operation)
    return new Response(null, { status: 303, headers: { Location: `${queue}?${query}`, 'Cache-Control': 'private, no-store' } })
  }
  if (operation !== 'reschedule' || (response.status !== 409 && response.status !== 422)) {
    return new Response(`Action not saved (${response.status}). <a href="${escapeHTML(returnTo)}">Back to action queue</a>`, { status: response.status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' } })
  }
  const currentResponse = await privateUIFetch({ path: `${base}/${encodeURIComponent(field('engagementId'))}/recovery`, method: 'GET', session: cookies['__Host-session'] })
  if (!currentResponse.ok) return new Response('The action is no longer available. <a href="' + escapeHTML(returnTo) + '">Back to action queue</a>', { status: currentResponse.status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' } })
  const current: { engagementId: string; name: string; actionText: string; dueDate: string; version: number } = await currentResponse.json()
  const hidden = (name: string, value: string) => `<input type="hidden" name="${name}" value="${escapeHTML(value)}">`
  const message = response.status === 409 ? 'This action changed. Review the current action and your submitted date before retrying.' : 'Enter a valid due date.'
  const retry = current.actionText ? `<form method="post" action="${escapeHTML(queue)}">${hidden('csrf', field('csrf'))}${hidden('operation', 'reschedule')}${hidden('engagementId', current.engagementId)}${hidden('version', String(response.status === 409 ? current.version : Number(field('version'))))}${hidden('filter', field('filter'))}${hidden('owner', field('owner'))}${hidden('page', field('page'))}<label for="dueDate">Due date (YYYY-MM-DD, or blank)</label> <input id="dueDate" name="dueDate" value="${escapeHTML(field('dueDate'))}"><button type="submit">Reschedule current action</button></form>` : '<p>This action is no longer available.</p>'
  return new Response(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Reschedule action</title></head><body><main><h1>Reschedule action</h1><p role="alert">${message}</p><p>Engagement: ${escapeHTML(current.name)}</p><p>Current action: ${escapeHTML(current.actionText)}</p><p>Current due date: ${escapeHTML(current.dueDate)}</p><p>Submitted date: ${escapeHTML(field('dueDate'))}</p>${retry}<p><a href="${escapeHTML(returnTo)}">Back to action queue</a></p></main></body></html>`, { status: response.status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' } })
}

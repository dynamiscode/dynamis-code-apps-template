import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { components } from './private-ui-schema'
import { privateUIFetch, publicOrigin, readProblem } from './private-ui'
import { clearSessionCookies } from './session'

type Context = components['schemas']['EngagementDetailContext']
type Problem = components['schemas']['EngagementDetailValidationProblem']
type Result = components['schemas']['EngagementDetailResult']
type Mutation =
  | { kind: 'name'; body: components['schemas']['SetEngagementNameRequest'] }
  | { kind: 'notes'; body: components['schemas']['SetEngagementNotesRequest'] }
  | { kind: 'stage'; body: components['schemas']['MoveEngagementDetailRequest'] }
  | { kind: 'next-action'; body: components['schemas']['SetEngagementNextActionRequest'] }
  | { kind: 'quote'; body: components['schemas']['SetEngagementQuoteRequest'] }
  | { kind: 'agreement'; body: components['schemas']['SetEngagementAgreementRequest'] }
  | { kind: 'assignee'; body: components['schemas']['SetEngagementAssigneeRequest'] }

const path = (workspaceId: number, engagementId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/engagements/${encodeURIComponent(engagementId)}/detail`

export const loadEngagementDetail = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; engagementId: string; activityPage: number; agreementPage: number }) => input)
  .handler(async ({ data }): Promise<{ status: 'ok'; context: Context; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `${path(data.workspaceId, data.engagementId)}?activity_page=${data.activityPage}&agreement_page=${data.agreementPage}`,
      method: 'GET', session: cookies['__Host-session'], requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) throw new Error((await readProblem(response))?.detail ?? 'Unable to load the engagement')
    return { status: 'ok', context: (await response.json()) as Context, csrf: cookies['__Host-csrf'] ?? null }
  })

export const mutateEngagementDetail = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; engagementId: string; csrf: string; mutation: Mutation }) => {
    if (!['name', 'notes', 'stage', 'next-action', 'quote', 'agreement', 'assignee'].includes(input.mutation?.kind)) {
      throw new Error('Invalid engagement action')
    }
    return input
  })
  .handler(async ({ data }): Promise<{ status: number; result: Result | null; problem: Problem | null }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${path(data.workspaceId, data.engagementId)}/${data.mutation.kind}`,
      method: 'POST', session: getCookies()['__Host-session'], csrf: data.csrf,
      origin: getRequestHeader('origin'), requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.mutation.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) as Problem | null }
    return { status: response.status, result: (await response.json()) as Result, problem: null }
  })

// Native form submissions use the same private API and explicit CSRF token as
// hydrated mutations. A rejected draft stays in the response, never in a URL.
export const handleEngagementDetailPost = createServerOnlyFn(async (request: Request, workspace: string, engagementId: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8' }
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) {
    return new Response('Request origin is not allowed.', { status: 403, headers })
  }
  const workspaceId = Number(workspace)
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !engagementId) {
    return new Response('Invalid engagement.', { status: 400, headers })
  }
  const cookies = getCookies()
  if (!cookies['__Host-session']) return new Response(null, { status: 303, headers: { Location: new URL('/login', publicOrigin).href, 'Cache-Control': 'private, no-store' } })
  const form = await request.formData()
  const value = (name: string) => String(form.get(name) ?? '')
  let submitted: unknown
  try { submitted = JSON.parse(value('_context')) } catch { return new Response('Invalid request.', { status: 400, headers }) }
  if (typeof submitted !== 'object' || submitted === null ||
      !('csrf' in submitted) || typeof submitted.csrf !== 'string' || !submitted.csrf ||
      !('revision' in submitted) || typeof submitted.revision !== 'string' ||
      !('version' in submitted) || typeof submitted.version !== 'number' ||
      !('stage' in submitted) || typeof submitted.stage !== 'string') {
    return new Response('Invalid request.', { status: 400, headers })
  }
  let mutation: Mutation
  if (form.has('name')) mutation = { kind: 'name', body: { name: value('name') } }
  else if (form.has('notes')) mutation = { kind: 'notes', body: { notes: value('notes'), revision: submitted.revision } }
  else if (form.has('stageId')) mutation = { kind: 'stage', body: { stageId: value('stageId'), expectedStageId: submitted.stage } }
  else if (form.has('text')) mutation = { kind: 'next-action', body: { text: value('text'), dueDate: value('dueDate'), ownerId: Number(value('ownerId')), version: submitted.version, clear: false } }
  else if (form.has('status')) mutation = { kind: 'quote', body: { status: value('status'), amount: value('amount'), dateSent: value('dateSent') } }
  else if (form.has('fileId')) mutation = { kind: 'agreement', body: { recorded: form.has('recorded'), fileId: value('selectedFile') || value('fileId') } }
  else if (form.has('assigneeId')) mutation = { kind: 'assignee', body: { assigneeId: Number(value('assigneeId')) } }
  else mutation = { kind: 'next-action', body: { text: '', dueDate: '', ownerId: 0, version: submitted.version, clear: true } }
  const response = await privateUIFetch({
    path: `${path(workspaceId, engagementId)}/${mutation.kind}`, method: 'POST',
    session: cookies['__Host-session'], csrf: submitted.csrf, origin: request.headers.get('origin') ?? undefined,
    requestId: request.headers.get('x-request-id') ?? undefined, body: JSON.stringify(mutation.body),
  })
  if (response.status === 401) {
    clearSessionCookies()
    return new Response(null, { status: 303, headers: { Location: new URL('/login', publicOrigin).href, 'Cache-Control': 'private, no-store' } })
  }
  if (response.ok) {
    const url = new URL(request.url)
    const location = new URL(`/workspaces/${encodeURIComponent(workspace)}/engagements/${encodeURIComponent(engagementId)}${url.search}`, publicOrigin)
    return new Response(null, { status: 303, headers: { Location: location.href, 'Cache-Control': 'private, no-store' } })
  }
  const problem = await readProblem(response)
  const escape = (v: string) => v.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
  const fields = [...form.entries()].filter(([key]) => key !== '_context')
  const controls = fields.map(([key, entry]) => {
    const label = escape(key)
    const contents = escape(String(entry))
    return key === 'recorded'
      ? `<label><input type="checkbox" name="recorded" checked> Signed agreement recorded</label>`
      : `<label>${label}<textarea name="${label}">${contents}</textarea></label>`
  }).join('')
  let current = ''
  let retryContext = value('_context')
  let retryLabel = 'Retry'
  if (response.status === 409) {
    const read = await privateUIFetch({ path: path(workspaceId, engagementId), method: 'GET', session: cookies['__Host-session'] })
    if (read.ok) {
      const snapshot: Context = await read.json()
      current = `<h2>Current values</h2><pre>${escape(JSON.stringify(snapshot.engagement, null, 2))}</pre>`
      retryContext = JSON.stringify({ csrf: submitted.csrf, revision: snapshot.engagement.notesRevision, version: snapshot.engagement.actionVersion, stage: snapshot.engagement.stageId })
      retryLabel = 'Retry using these current values'
    }
  }
  const draft = controls || '<p>Clear next action</p>'
  return new Response(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Engagement not saved</title><main><h1>Engagement not saved</h1><p role="alert">${escape(problem?.detail ?? 'Unable to save the engagement.')}</p>${current}<h2>Your draft</h2><form method="post">${draft}<button type="submit" name="_context" value="${escape(retryContext)}">${retryLabel}</button></form><p><a href="${escape(new URL(request.url).pathname)}">Return to the current engagement</a></p></main></html>`, { status: response.status, headers })
})

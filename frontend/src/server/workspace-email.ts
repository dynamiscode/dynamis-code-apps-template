import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Problem, UpdateWorkspaceEmailSettingsRequest, WorkspaceEmailSettings } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceEmailLoadResult =
  | { status: 'ok'; email: WorkspaceEmailSettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadWorkspaceEmailSettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceEmailLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/email`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load workspace email settings')
    }
    return {
      status: 'ok',
      email: (await response.json()) as WorkspaceEmailSettings,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceEmailSettingsView =
  | { status: 'ok'; email: WorkspaceEmailSettings; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only; key/input hold no session/CSRF/token values.
export function workspaceEmailSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the router-wide cache across navigations.
    staleTime: 0,
    queryKey: ['workspace-email-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceEmailSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceEmailSettingsView =>
      result.status === 'ok'
        ? { status: 'ok', email: result.email, csrf: result.csrf }
        : result,
  })
}

export type UpdateWorkspaceEmailResult = { status: number; email: WorkspaceEmailSettings | null; problem: Problem | null }

export const updateWorkspaceEmailSettings = createServerFn({ method: 'POST' })
  .validator((input: UpdateWorkspaceEmailSettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateWorkspaceEmailResult> => {
    const { workspaceId, csrf, ...body } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/email`,
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, email: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, email: (await response.json()) as WorkspaceEmailSettings, problem: null }
  })

export const handleWorkspaceEmailForm = createServerOnlyFn(async (request: Request, workspaceId: number): Promise<Response> => {
  const base = `/workspaces/${workspaceId}/settings/email`
  const cookies = getCookies()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
  if (!cookies[sessionCookieName]) return Response.redirect(new URL(`/login?return_to=${encodeURIComponent(base)}`, request.url), 303)
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers: { 'Cache-Control': 'private, no-store' } }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
  const provider = value('provider')
  const response = await privateUIFetch({
    path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/email`,
    method: 'PATCH',
    session: cookies[sessionCookieName],
    csrf,
    origin: request.headers.get('origin') ?? undefined,
    requestId: request.headers.get('x-request-id') ?? undefined,
    body: JSON.stringify({
      provider, senderName: value('sender_name'), senderAddress: value('sender_address'),
      host: provider === 'smtp' ? value('host') : '', port: provider === 'smtp' ? Number(value('port')) || 0 : 0,
      username: provider === 'smtp' ? value('username') : '',
      password: value(provider === 'smtp' ? 'password' : provider === 'resend' ? 'api_key' : 'server_token'),
      accountToken: provider === 'postmark' ? value('account_token') : '',
    }),
  })
  if (response.status === 401) return Response.redirect(new URL(`/login?return_to=${encodeURIComponent(base)}`, request.url), 303)
  const problem = response.ok ? null : await readProblem(response)
  const code = problem?.code ?? 'failed'
  const query = response.ok ? 'saved=1' : `error=${encodeURIComponent(code)}`
  return new Response(null, { status: 303, headers: { Location: `${base}?${query}`, 'Cache-Control': 'private, no-store' } })
})

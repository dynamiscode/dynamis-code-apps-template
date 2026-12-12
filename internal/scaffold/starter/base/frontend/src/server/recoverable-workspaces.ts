import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Problem, RecoverableWorkspacesContext, RestoreRecoverableWorkspaceResult } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type RecoverableLoadResult =
  | { status: 'ok'; context: RecoverableWorkspacesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'mfa-required' }

export const loadRecoverableWorkspaces = createServerFn({ method: 'GET' }).handler(async (): Promise<RecoverableLoadResult> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/workspaces/recoverable',
    method: 'GET',
    session: cookies[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
  })
  if (response.status === 401) {
    clearSessionCookies()
    return { status: 'signed-out' }
  }
  if (response.status === 403) {
    const problem = await readProblem(response)
    if (problem?.code === 'mfa-required') return { status: 'mfa-required' }
    throw new Error(problem?.detail ?? 'Unable to load recoverable workspaces')
  }
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? 'Unable to load recoverable workspaces')
  }
  return {
    status: 'ok',
    context: (await response.json()) as RecoverableWorkspacesContext,
    csrf: cookies[csrfCookieName] ?? null,
  }
})

export type RestoreWorkspaceOutcome =
  | { status: number; result: RestoreRecoverableWorkspaceResult | null; problem: Problem | null }

export const restoreRecoverableWorkspace = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<RestoreWorkspaceOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/recoverable/${encodeURIComponent(String(data.workspaceId))}/restore`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ confirm: data.confirm }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    const result = (await response.json()) as RestoreRecoverableWorkspaceResult
    return { status: response.status, result, problem: null }
  })

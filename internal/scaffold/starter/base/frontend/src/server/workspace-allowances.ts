import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { AttestWorkspaceCreatorRequest, Problem, SetWorkspaceAllowanceRequest, WorkspaceAllowanceContext, WorkspaceAllowanceResult } from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceAllowancesLoadResult =
  | { status: 'ok'; allowances: WorkspaceAllowanceContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied'; reason: 'mfa-required' | 'forbidden' }

export const loadWorkspaceAllowances = createServerFn({ method: 'GET' }).handler(async (): Promise<WorkspaceAllowancesLoadResult> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/admin/workspace-allowances',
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
    return { status: 'denied', reason: problem?.code === 'mfa-required' ? 'mfa-required' : 'forbidden' }
  }
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? 'Unable to load workspace allowances')
  }
  return {
    status: 'ok',
    allowances: (await response.json()) as WorkspaceAllowanceContext,
    csrf: cookies[csrfCookieName] ?? null,
  }
})

export type SetAllowanceOutcome =
  | { status: number; result: WorkspaceAllowanceResult | null; problem: Problem | null }

export const setWorkspaceAllowance = createServerFn({ method: 'POST' })
  .validator((input: { userId: number; body: SetWorkspaceAllowanceRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<SetAllowanceOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/admin/workspace-allowances/${encodeURIComponent(data.userId)}`,
      method: 'PUT',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, result: (await response.json()) as WorkspaceAllowanceResult, problem: null }
  })

export type AttestCreatorOutcome =
  | { status: number; recorded: boolean; problem: Problem | null }

export const attestWorkspaceCreator = createServerFn({ method: 'POST' })
  .validator((input: { body: AttestWorkspaceCreatorRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<AttestCreatorOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/admin/workspace-allowances/attest',
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, recorded: false, problem: (await readProblem(response)) ?? null }
    return { status: response.status, recorded: true, problem: null }
  })

import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateMemberTokenRequest,
  MemberTokenActionResult,
  Problem,
  RevokeMemberTokenRequest,
  UpdateMemberTokenScopesRequest,
  WorkspaceMemberTokensContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceMemberTokensLoadResult =
  | { status: 'ok'; memberTokens: WorkspaceMemberTokensContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const memberTokensBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/member-tokens`

export const loadWorkspaceMemberTokens = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; memberId?: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceMemberTokensLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const suffix = data.memberId ? `?member_id=${data.memberId}` : ''
    const response = await privateUIFetch({
      path: `${memberTokensBase(data.workspaceId)}${suffix}`,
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
      throw new Error(problem?.detail ?? 'Unable to load member tokens')
    }
    return {
      status: 'ok',
      memberTokens: (await response.json()) as WorkspaceMemberTokensContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceMemberTokenActionOutcome = {
  status: number
  result: MemberTokenActionResult | null
  problem: Problem | null
}

async function postMemberTokenAction(
  path: string,
  body: CreateMemberTokenRequest | UpdateMemberTokenScopesRequest | RevokeMemberTokenRequest,
  csrf: string,
): Promise<WorkspaceMemberTokenActionOutcome> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  return {
    status: response.status,
    result: (await response.json()) as MemberTokenActionResult,
    problem: null,
  }
}

export const createWorkspaceMemberToken = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; body: CreateMemberTokenRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberTokenActionOutcome> =>
    postMemberTokenAction(`${memberTokensBase(data.workspaceId)}/create`, data.body, data.csrf),
  )

export const updateWorkspaceMemberToken = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; body: UpdateMemberTokenScopesRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberTokenActionOutcome> =>
    postMemberTokenAction(`${memberTokensBase(data.workspaceId)}/update`, data.body, data.csrf),
  )

export const revokeWorkspaceMemberToken = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; body: RevokeMemberTokenRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberTokenActionOutcome> =>
    postMemberTokenAction(`${memberTokensBase(data.workspaceId)}/revoke`, data.body, data.csrf),
  )

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type {
  CreateMemberTokenRequest,
  MemberTokenActionResult,
  Problem,
  RevokeMemberTokenRequest,
  UpdateMemberTokenScopesRequest,
  WorkspaceMemberTokensContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceMemberTokensLoadResult =
  | { status: 'ok'; memberTokens: WorkspaceMemberTokensContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const memberTokensBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/member-tokens`

export const loadWorkspaceMemberTokens = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; memberId?: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceMemberTokensLoadResult> => {
    const suffix = data.memberId ? `?member_id=${data.memberId}` : ''
    const response = await privateUIFetch({
      path: `${memberTokensBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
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
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceMemberTokensView =
  | { status: 'ok'; memberTokens: WorkspaceMemberTokensContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated member_id identity only; the
// query input holds no session/CSRF/token values (those stay server-side
// in the fn).
export function workspaceMemberTokensOptions(query: { workspaceId: number; memberId?: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-member-tokens', { workspaceId: query.workspaceId, memberId: query.memberId }] as const,
    queryFn: () => loadWorkspaceMemberTokens({ data: { workspaceId: query.workspaceId, memberId: query.memberId } }),
    select: (result): WorkspaceMemberTokensView =>
      result.status === 'ok'
        ? { status: 'ok', memberTokens: result.memberTokens, csrf: result.csrf }
        : result,
  })
}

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

export const createWorkspaceMemberToken = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; body: CreateMemberTokenRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberTokenActionOutcome> =>
    postMemberTokenAction(`${memberTokensBase(data.workspaceId)}/create`, data.body, data.csrf),
  )

export const updateWorkspaceMemberToken = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; body: UpdateMemberTokenScopesRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberTokenActionOutcome> =>
    postMemberTokenAction(`${memberTokensBase(data.workspaceId)}/update`, data.body, data.csrf),
  )

export const revokeWorkspaceMemberToken = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; body: RevokeMemberTokenRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberTokenActionOutcome> =>
    postMemberTokenAction(`${memberTokensBase(data.workspaceId)}/revoke`, data.body, data.csrf),
  )

import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { queryOptions } from '@tanstack/react-query'

import type {
  MemberActionResult,
  Problem,
  RemoveWorkspaceMemberRequest,
  UpdateWorkspaceMemberRoleRequest,
  WorkspaceMember,
  WorkspaceMembersContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceMembersLoadResult =
  | { status: 'ok'; members: WorkspaceMembersContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type WorkspaceMembersQuery = {
  workspaceId: number
  q?: string
  email?: string
  role?: string
  sort?: string
  page?: number
  limit?: number
}

const membersBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/members`

export const loadWorkspaceMembers = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: WorkspaceMembersQuery) => input)
  .handler(async ({ data, context }): Promise<WorkspaceMembersLoadResult> => {
    const params = new URLSearchParams()
    for (const key of ['q', 'email', 'role', 'sort'] as const) {
      if (data[key]) params.set(key, data[key] as string)
    }
    if (data.page) params.set('page', String(data.page))
    if (data.limit) params.set('limit', String(data.limit))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const response = await privateUIFetch({
      path: `${membersBase(data.workspaceId)}${suffix}`,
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
      throw new Error(problem?.detail ?? 'Unable to load workspace members')
    }
    return {
      status: 'ok',
      members: (await response.json()) as WorkspaceMembersContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no WorkspaceMembersContext
// exists for them, so none is fabricated; guards above each use stay.
export type WorkspaceMembersView =
  | {
      status: 'ok'
      context: WorkspaceMembersContext
      members: WorkspaceMember[]
      csrf: string | null
      total: number
      page: number
      limit: number
    }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated list identity only; the query
// input holds no session/CSRF/token values (those stay server-side in the fn).
export function workspaceMembersOptions(query: WorkspaceMembersQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'workspace-members',
      {
        workspaceId: query.workspaceId,
        q: query.q,
        email: query.email,
        role: query.role,
        sort: query.sort,
        page: query.page,
        limit: query.limit,
      },
    ] as const,
    queryFn: () => loadWorkspaceMembers({ data: query }),
    select: (result): WorkspaceMembersView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.members,
            members: result.members.members,
            csrf: result.csrf,
            total: result.members.total,
            page: result.members.page,
            limit: result.members.limit,
          }
        : result,
  })
}

export type WorkspaceMemberActionOutcome = {
  status: number
  result: MemberActionResult | null
  problem: Problem | null
}

async function postMemberAction(
  path: string,
  body: UpdateWorkspaceMemberRoleRequest | RemoveWorkspaceMemberRequest,
  csrf: string,
): Promise<WorkspaceMemberActionOutcome> {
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
  return { status: response.status, result: (await response.json()) as MemberActionResult, problem: null }
}

export const changeWorkspaceMemberRole = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; body: UpdateWorkspaceMemberRoleRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberActionOutcome> =>
    postMemberAction(`${membersBase(data.workspaceId)}/role`, data.body, data.csrf),
  )

export const removeWorkspaceMember = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; body: RemoveWorkspaceMemberRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberActionOutcome> =>
    postMemberAction(`${membersBase(data.workspaceId)}/remove`, data.body, data.csrf),
  )

import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  MemberActionResult,
  Problem,
  RemoveWorkspaceMemberRequest,
  UpdateWorkspaceMemberRoleRequest,
  WorkspaceMembersContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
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

export const loadWorkspaceMembers = createServerFn({ method: 'GET' })
  .validator((input: WorkspaceMembersQuery) => input)
  .handler(async ({ data }): Promise<WorkspaceMembersLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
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
      throw new Error(problem?.detail ?? 'Unable to load workspace members')
    }
    return {
      status: 'ok',
      members: (await response.json()) as WorkspaceMembersContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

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
  return { status: response.status, result: (await response.json()) as MemberActionResult, problem: null }
}

export const changeWorkspaceMemberRole = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; body: UpdateWorkspaceMemberRoleRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberActionOutcome> =>
    postMemberAction(`${membersBase(data.workspaceId)}/role`, data.body, data.csrf),
  )

export const removeWorkspaceMember = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; body: RemoveWorkspaceMemberRequest; csrf: string }) => input,
  )
  .handler(async ({ data }): Promise<WorkspaceMemberActionOutcome> =>
    postMemberAction(`${membersBase(data.workspaceId)}/remove`, data.body, data.csrf),
  )

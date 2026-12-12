import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Problem, RoleChangeRequest, RoleDetailApplyResult, RoleDetailContext, RoleDetailImpact } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type RoleDetailLoadResult =
  | { status: 'ok'; context: RoleDetailContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

const roleDetailPath = (workspaceId: number, roleId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/roles/${encodeURIComponent(roleId)}/detail`

export const loadRoleDetail = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; roleId: string }) => input)
  .handler(async ({ data }): Promise<RoleDetailLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: roleDetailPath(data.workspaceId, data.roleId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'not-found' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the role')
    }
    return {
      status: 'ok',
      context: (await response.json()) as RoleDetailContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type RoleChangeResult<T> = {
  status: number
  value: T | null
  problem: Problem | null
}

async function postRoleChange<T>(
  workspaceId: number,
  roleId: string,
  csrf: string,
  body: RoleChangeRequest,
  action: 'preview' | 'apply',
): Promise<RoleChangeResult<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path: `${roleDetailPath(workspaceId, roleId)}/${action}`,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, value: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, value: (await response.json()) as T, problem: null }
}

export const previewRoleChange = createServerFn({ method: 'POST' })
  .validator((input: RoleChangeRequest & { workspaceId: number; roleId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<RoleChangeResult<RoleDetailImpact>> => {
    const { workspaceId, roleId, csrf, ...body } = data
    return postRoleChange<RoleDetailImpact>(workspaceId, roleId, csrf, body, 'preview')
  })

export const applyRoleChange = createServerFn({ method: 'POST' })
  .validator((input: RoleChangeRequest & { workspaceId: number; roleId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<RoleChangeResult<RoleDetailApplyResult>> => {
    const { workspaceId, roleId, csrf, ...body } = data
    return postRoleChange<RoleDetailApplyResult>(workspaceId, roleId, csrf, body, 'apply')
  })

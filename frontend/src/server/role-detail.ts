import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { queryOptions } from '@tanstack/react-query'

import type { Problem, RoleChangeRequest, RoleDetailApplyResult, RoleDetailContext, RoleDetailImpact } from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type RoleDetailLoadResult =
  | { status: 'ok'; context: RoleDetailContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

const roleDetailPath = (workspaceId: number, roleId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/roles/${encodeURIComponent(roleId)}/detail`

export const loadRoleDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; roleId: string }) => input)
  .handler(async ({ data, context }): Promise<RoleDetailLoadResult> => {
    const result = await loadPrivateGet<RoleDetailContext, true>(
      () =>
        privateUIFetch({
          path: roleDetailPath(data.workspaceId, data.roleId),
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        mapNotFound: true,
        errorMessage: 'Unable to load the role',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type RoleDetailView =
  | { status: 'ok'; context: RoleDetailContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + roleId (string, may be 'new') only; no
// session/CSRF/token values (those stay server-side in the fn).
export function roleDetailOptions(query: { workspaceId: number; roleId: string }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['role-detail', { workspaceId: query.workspaceId, roleId: query.roleId }] as const,
    queryFn: () => loadRoleDetail({ data: { workspaceId: query.workspaceId, roleId: query.roleId } }),
    select: (result): RoleDetailView =>
      result.status === 'ok' ? { status: 'ok', context: result.context, csrf: result.csrf } : result,
  })
}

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
  const outcome = await privateMutation<T>(
    () =>
      privateUIFetch({
        path: `${roleDetailPath(workspaceId, roleId)}/${action}`,
        method: 'POST',
        session: getCookies()[sessionCookieName],
        csrf,
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify(body),
      }),
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { status: outcome.status, value: outcome.result, problem: outcome.problem }
}

export const previewRoleChange = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: RoleChangeRequest & { workspaceId: number; roleId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<RoleChangeResult<RoleDetailImpact>> => {
    const { workspaceId, roleId, csrf, ...body } = data
    return postRoleChange<RoleDetailImpact>(workspaceId, roleId, csrf, body, 'preview')
  })

export const applyRoleChange = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: RoleChangeRequest & { workspaceId: number; roleId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<RoleChangeResult<RoleDetailApplyResult>> => {
    const { workspaceId, roleId, csrf, ...body } = data
    return postRoleChange<RoleDetailApplyResult>(workspaceId, roleId, csrf, body, 'apply')
  })

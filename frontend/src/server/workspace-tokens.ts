import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type {
  CreateWorkspaceAPITokenRequest,
  WorkspaceAPITokenResult,
  WorkspaceAPITokenValidationProblem,
  WorkspaceAPITokensContext,
} from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceAPITokenProblem = WorkspaceAPITokenValidationProblem

export type WorkspaceAPITokensLoadResult =
  | { status: 'ok'; context: WorkspaceAPITokensContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const tokensPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/tokens`

export const loadWorkspaceAPITokens = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAPITokensLoadResult> => {
    const result = await loadPrivateGet<WorkspaceAPITokensContext>(
      () =>
        privateUIFetch({
          path: tokensPath(data.workspaceId),
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load API tokens',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceAPITokensView =
  | { status: 'ok'; context: WorkspaceAPITokensContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspaceAPITokensOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-api-tokens', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceAPITokens({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceAPITokensView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceAPITokenOutcome =
  | { status: number; result: WorkspaceAPITokenResult | null; problem: WorkspaceAPITokenProblem | null }

async function tokenPost(
  path: string,
  csrf: string,
  body: CreateWorkspaceAPITokenRequest | { tokenId: string; confirm?: boolean },
): Promise<WorkspaceAPITokenOutcome> {
  const outcome = await privateMutation<WorkspaceAPITokenResult>(
    () =>
      privateUIFetch({
        path,
        method: 'POST',
        session: getCookies()[sessionCookieName],
        csrf,
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify(body),
      }),
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { ...outcome, problem: outcome.problem as WorkspaceAPITokenProblem | null }
}

export const createWorkspaceAPIToken = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateWorkspaceAPITokenRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAPITokenOutcome> =>
    tokenPost(`${tokensPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export const revokeWorkspaceAPIToken = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; tokenId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAPITokenOutcome> =>
    tokenPost(`${tokensPath(data.workspaceId)}/revoke`, data.csrf, {
      tokenId: data.tokenId,
      confirm: data.confirm,
    }),
  )

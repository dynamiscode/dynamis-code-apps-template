import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { Problem, RecoverableWorkspacesContext, RestoreRecoverableWorkspaceResult } from './private-ui-types'
import { privateMutation, privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type RecoverableLoadResult =
  | { status: 'ok'; context: RecoverableWorkspacesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'mfa-required' }

export const loadRecoverableWorkspaces = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }): Promise<RecoverableLoadResult> => {
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/workspaces/recoverable',
    method: 'GET',
    session: context.session,
    requestId: context.requestId,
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
    csrf: context.csrfCookie,
  }
})

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek: Go recoverableWorkspaces lists via ListRecoverableWorkspaces
// (read tx, rollback; no write/audit). The only BFF side effect is the
// idempotent session-cookie clear on 401. Session/CSRF come from
// server-side sessionMiddleware, so resource identity alone is the key.
export function recoverableWorkspacesOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['recoverable-workspaces'] as const,
    queryFn: () => loadRecoverableWorkspaces(),
  })
}

export type RestoreWorkspaceOutcome =
  | { status: number; result: RestoreRecoverableWorkspaceResult | null; problem: Problem | null }

export const restoreRecoverableWorkspace = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<RestoreWorkspaceOutcome> => {
    return privateMutation<RestoreRecoverableWorkspaceResult>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/workspaces/recoverable/${encodeURIComponent(String(data.workspaceId))}/restore`,
          method: 'POST',
          session: context.session,
          csrf: data.csrf,
          origin: context.origin,
          requestId: context.requestId,
          body: JSON.stringify({ confirm: data.confirm }),
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

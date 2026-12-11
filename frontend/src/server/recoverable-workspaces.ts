import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { Problem, RecoverableWorkspacesContext, RestoreRecoverableWorkspaceResult } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type RecoverableLoadResult =
  | { status: 'ok'; context: RecoverableWorkspacesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'mfa-required' }

export const loadRecoverableWorkspaces = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }): Promise<RecoverableLoadResult> => {
  const result = await loadAuthedGet<RecoverableWorkspacesContext, false, { status: 'mfa-required' }>(
    context,
    {
      path: '/_internal/ui/v1/workspaces/recoverable',
      mapStatus: (status, problem) =>
        status === 403 && problem?.code === 'mfa-required' ? { status: 'mfa-required' } : null,
      errorMessage: 'Unable to load recoverable workspaces',
    },
    { onUnauthorized: () => clearSessionCookies() },
  )
  // denied is unreachable: 403 maps to mfa-required above or throws in the loader.
  if (result.status === 'denied') throw new Error('Unable to load recoverable workspaces')
  if (result.status !== 'ok') return result
  return { status: 'ok', context: result.data, csrf: context.csrfCookie }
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
    return mutateAuthed<RestoreRecoverableWorkspaceResult>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/recoverable/${encodeURIComponent(String(data.workspaceId))}/restore`,
        csrf: data.csrf,
        body: { confirm: data.confirm },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

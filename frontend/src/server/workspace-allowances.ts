import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type { AttestWorkspaceCreatorRequest, MutationOutcome, Problem, SetWorkspaceAllowanceRequest, WorkspaceAllowanceContext, WorkspaceAllowanceResult } from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, mutateAuthed, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceAllowancesLoadResult =
  | { status: 'ok'; allowances: WorkspaceAllowanceContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied'; reason: 'mfa-required' | 'forbidden' }

export const loadWorkspaceAllowances = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }): Promise<WorkspaceAllowancesLoadResult> => {
  const result = await loadAuthedGet<
    WorkspaceAllowanceContext,
    false,
    { status: 'denied'; reason: 'mfa-required' | 'forbidden' }
  >(
    context,
    {
      path: '/_internal/ui/v1/admin/workspace-allowances',
      mapStatus: (status, problem, parseError) => {
        if (status === 403 && parseError) throw parseError
        return status === 403
          ? { status: 'denied', reason: problem?.code === 'mfa-required' ? 'mfa-required' : 'forbidden' }
          : null
      },
      errorMessage: 'Unable to load workspace allowances',
    },
    { onUnauthorized: () => clearSessionCookies() },
  )
  if (result.status === 'signed-out') return result
  if (result.status === 'denied')
    return { status: 'denied', reason: 'reason' in result ? result.reason : 'forbidden' }
  return { status: 'ok', allowances: result.data, csrf: context.csrfCookie }
})
// QUERY-11: component-facing shape after select. Cache stores raw load
// result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants.
export type WorkspaceAllowancesView =
  | { status: 'ok'; accounts: WorkspaceAllowanceContext['accounts']; incomplete: boolean; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied'; reason: 'mfa-required' | 'forbidden' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Loader takes no input and route has no validateSearch/filters/page,
// so resource identity alone is the complete key. Key holds no
// session/CSRF/token values.
export function workspaceAllowancesOptions() {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-allowances'] as const,
    queryFn: () => loadWorkspaceAllowances(),
    select: (result): WorkspaceAllowancesView =>
      result.status === 'ok'
        ? { status: 'ok', accounts: result.allowances.accounts, incomplete: result.allowances.incomplete, csrf: result.csrf }
        : result,
  })
}

export type SetAllowanceOutcome = MutationOutcome<WorkspaceAllowanceResult>

export const setWorkspaceAllowance = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { userId: number; body: SetWorkspaceAllowanceRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<SetAllowanceOutcome> => {
    return mutateAuthed<WorkspaceAllowanceResult>(
      context,
      {
        path: `/_internal/ui/v1/admin/workspace-allowances/${encodeURIComponent(data.userId)}`,
        method: 'PUT',
        csrf: data.csrf,
        body: data.body,
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

export type AttestCreatorOutcome =
  | { status: number; recorded: boolean; problem: Problem | null }

export const attestWorkspaceCreator = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { body: AttestWorkspaceCreatorRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AttestCreatorOutcome> => {
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/admin/workspace-allowances/attest',
      method: 'POST',
      csrf: data.csrf,
      body: data.body,
    })
    clearSessionOn401(response, clearSessionCookies)
    if (!response.ok) return { status: response.status, recorded: false, problem: (await readProblem(response)) ?? null }
    return { status: response.status, recorded: true, problem: null }
  })

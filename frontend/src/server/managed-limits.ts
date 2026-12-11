import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  ManagedLimitsContext,
  ManagedLimitsSaveRequest,
  ManagedLimitsValidationProblem,
} from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ManagedLimitsProblem = ManagedLimitsValidationProblem

export type ManagedLimitsLoadResult =
  | { status: 'ok'; context: ManagedLimitsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const limitsPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/limits`

export const loadManagedLimits = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data, context }): Promise<ManagedLimitsLoadResult> => {
    const response = await privateUIFetch({
      path: limitsPath(data.workspaceId, data.targetId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 400) return { status: 'invalid-target' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the limits')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ManagedLimitsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/invalid-target stay bare discriminants.
export type ManagedLimitsView =
  | { status: 'ok'; context: ManagedLimitsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + targetId only; no session/CSRF/token values.
export function managedLimitsOptions(query: { workspaceId: number; targetId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['managed-limits', { workspaceId: query.workspaceId, targetId: query.targetId }] as const,
    queryFn: () => loadManagedLimits({ data: { workspaceId: query.workspaceId, targetId: query.targetId } }),
    select: (result): ManagedLimitsView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type ManagedLimitsSaveOutcome =
  | { status: number; result: ManagedLimitsContext | null; problem: ManagedLimitsProblem | null }

export const saveManagedLimits = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; targetId: number; body: ManagedLimitsSaveRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<ManagedLimitsSaveOutcome> => {
    const response = await privateUIFetch({
      path: limitsPath(data.workspaceId, data.targetId),
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, result: null, problem: (await readProblem(response)) as ManagedLimitsProblem | null }
    return { status: response.status, result: (await response.json()) as ManagedLimitsContext, problem: null }
  })

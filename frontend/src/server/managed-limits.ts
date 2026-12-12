import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  ManagedLimitsContext,
  ManagedLimitsPreviewResult,
  ManagedLimitsValidationProblem,
  MutationOutcome,
  PostSelectView,
} from './private-ui-types'
import { clearSessionOn401, fetchAuthed, mutateAuthed, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type { ManagedLimitsPreviewResult } from './private-ui-types'

export type ManagedLimitsProblem = ManagedLimitsValidationProblem

export type ManagedLimitsLoadResult = PostSelectView<{ context: ManagedLimitsContext; csrf: string | null }, 'invalid-target'>

const limitsPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/limits`

export const loadManagedLimits = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data, context }): Promise<ManagedLimitsLoadResult> => {
    const response = await fetchAuthed(context, {
      path: limitsPath(data.workspaceId, data.targetId),
      method: 'GET',
    })
    if (clearSessionOn401(response, clearSessionCookies)) return { status: 'signed-out' }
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
export type ManagedLimitsView = PostSelectView<{ context: ManagedLimitsContext; csrf: string | null }, 'invalid-target'>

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

// DC-S14: two-phase save. Preview resolves the proposed limits and mints a
// review token bound to actor/target/revision/limits; apply requires that
// token and re-verifies it (409 `limits-stale` when anything changed).
// The legacy direct-save endpoint stays in Go for compatibility; the UI
// must not call it.
export type ManagedLimitsDraft = Partial<Record<'descendants' | 'memberships' | 'clients' | 'retainedBytes', string>>

export type ManagedLimitsPreviewOutcome = {
  status: number
  review: ManagedLimitsPreviewResult | null
  problem: ManagedLimitsProblem | null
}

export const previewManagedLimits = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; targetId: number; revision: number; limits: ManagedLimitsDraft; csrf: string }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<ManagedLimitsPreviewOutcome> => {
    const outcome = await mutateAuthed<ManagedLimitsPreviewResult>(
      context,
      {
        path: `${limitsPath(data.workspaceId, data.targetId)}/preview`,
        csrf: data.csrf,
        body: { revision: data.revision, ...data.limits },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, review: outcome.result, problem: outcome.problem as ManagedLimitsProblem | null }
  })

export type ManagedLimitsApplyOutcome = MutationOutcome<ManagedLimitsContext, ManagedLimitsProblem>

export const applyManagedLimits = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: {
      workspaceId: number
      targetId: number
      revision: number
      limits: ManagedLimitsDraft
      reviewToken: string
      csrf: string
    }) => input,
  )
  .handler(async ({ data, context }): Promise<ManagedLimitsApplyOutcome> => {
    const outcome = await mutateAuthed<ManagedLimitsContext>(
      context,
      {
        path: `${limitsPath(data.workspaceId, data.targetId)}/apply`,
        csrf: data.csrf,
        body: { revision: data.revision, ...data.limits, reviewToken: data.reviewToken },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, result: outcome.result, problem: outcome.problem as ManagedLimitsProblem | null }
  })

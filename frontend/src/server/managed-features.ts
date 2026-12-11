import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { ManagedFeaturesContext, Problem } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ManagedFeaturesLoadResult =
  | { status: 'ok'; context: ManagedFeaturesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const featuresPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/features`

export const loadManagedFeatures = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data, context }): Promise<ManagedFeaturesLoadResult> => {
    const response = await privateUIFetch({
      path: featuresPath(data.workspaceId, data.targetId),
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
      throw new Error(problem?.detail ?? 'Unable to load feature restrictions')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ManagedFeaturesContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/invalid-target stay bare discriminants.
export type ManagedFeaturesView =
  | { status: 'ok'; context: ManagedFeaturesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + targetId only; no session/CSRF/token values.
export function managedFeaturesOptions(query: { workspaceId: number; targetId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['managed-features', { workspaceId: query.workspaceId, targetId: query.targetId }] as const,
    queryFn: () => loadManagedFeatures({ data: { workspaceId: query.workspaceId, targetId: query.targetId } }),
    select: (result): ManagedFeaturesView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type SetManagedFeatureOutcome =
  | { status: number; context: ManagedFeaturesContext | null; problem: Problem | null }

export const setManagedFeatureRestriction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; targetId: number; feature: string; restricted: boolean; revision: number; csrf: string }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<SetManagedFeatureOutcome> => {
    const response = await privateUIFetch({
      path: featuresPath(data.workspaceId, data.targetId),
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify({ feature: data.feature, restricted: data.restricted, revision: data.revision }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, context: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, context: (await response.json()) as ManagedFeaturesContext, problem: null }
  })

import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ManagementGrants,
  ManagedGrantsApplyResult,
  ManagedGrantsContext,
  ManagedGrantsPreviewResult,
  Problem,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ManagedGrantsLoadResult =
  | { status: 'ok'; context: ManagedGrantsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const grantsPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/grants`

export const loadManagedGrants = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data }): Promise<ManagedGrantsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: grantsPath(data.workspaceId, data.targetId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 400) return { status: 'invalid-target' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load management grants')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ManagedGrantsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/invalid-target stay bare discriminants.
export type ManagedGrantsView =
  | { status: 'ok'; context: ManagedGrantsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + targetId only; no session/CSRF/token values.
export function managedGrantsOptions(query: { workspaceId: number; targetId: number }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['managed-grants', { workspaceId: query.workspaceId, targetId: query.targetId }] as const,
    queryFn: () => loadManagedGrants({ data: { workspaceId: query.workspaceId, targetId: query.targetId } }),
    select: (result): ManagedGrantsView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type ManagedGrantsPreviewOutcome =
  | { status: number; review: ManagedGrantsPreviewResult | null; problem: Problem | null }

export const previewManagedGrants = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; targetId: number; revision: number; grants: ManagementGrants; csrf: string }) => input)
  .handler(async ({ data }): Promise<ManagedGrantsPreviewOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${grantsPath(data.workspaceId, data.targetId)}/preview`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ revision: data.revision, grants: data.grants }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, review: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, review: (await response.json()) as ManagedGrantsPreviewResult, problem: null }
  })

export type ManagedGrantsApplyOutcome =
  | { status: number; result: ManagedGrantsApplyResult | null; problem: Problem | null }

export const applyManagedGrants = createServerFn({ method: 'POST' })
  .validator(
    (input: {
      workspaceId: number
      targetId: number
      revision: number
      grants: ManagementGrants
      reviewToken: string
      csrf: string
    }) => input,
  )
  .handler(async ({ data }): Promise<ManagedGrantsApplyOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${grantsPath(data.workspaceId, data.targetId)}/apply`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ revision: data.revision, grants: data.grants, reviewToken: data.reviewToken }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, result: (await response.json()) as ManagedGrantsApplyResult, problem: null }
  })

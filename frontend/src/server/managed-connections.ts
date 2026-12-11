import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { queryOptions } from '@tanstack/react-query'

import type {
  ManagedConnectionsContext,
  ManagedConnectionMutationResult,
  Problem,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ManagedConnectionsLoadResult =
  | { status: 'ok'; context: ManagedConnectionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const connectionsPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/connections`

export const loadManagedConnections = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data, context }): Promise<ManagedConnectionsLoadResult> => {
    const response = await privateUIFetch({
      path: connectionsPath(data.workspaceId, data.targetId),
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
      return { status: problem?.code === 'target-invalid' ? 'invalid-target' : 'denied' }
    }
    if (response.status === 400) return { status: 'invalid-target' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the managed connections')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ManagedConnectionsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied/invalid-target stay bare discriminants.
export type ManagedConnectionsView =
  | { status: 'ok'; context: ManagedConnectionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + targetId only; no session/CSRF/token values.
export function managedConnectionsOptions(query: { workspaceId: number; targetId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['managed-connections', { workspaceId: query.workspaceId, targetId: query.targetId }] as const,
    queryFn: () => loadManagedConnections({ data: { workspaceId: query.workspaceId, targetId: query.targetId } }),
    select: (result): ManagedConnectionsView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type ManagedConnectionOutcome =
  | { status: number; result: ManagedConnectionMutationResult | null; problem: Problem | null }

const mutateConnection = async (
  data: { workspaceId: number; targetId: number; reviewToken: string; csrf: string },
  action: 'apply' | 'remove',
): Promise<ManagedConnectionOutcome> => {
  const response = await privateUIFetch({
    path: `${connectionsPath(data.workspaceId, data.targetId)}/${action}`,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf: data.csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify({ reviewToken: data.reviewToken }),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, result: (await response.json()) as ManagedConnectionMutationResult, problem: null }
}

export const applyManagedConnection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; targetId: number; reviewToken: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ManagedConnectionOutcome> => mutateConnection(data, 'apply'))

export const removeManagedConnection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; targetId: number; reviewToken: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ManagedConnectionOutcome> => mutateConnection(data, 'remove'))

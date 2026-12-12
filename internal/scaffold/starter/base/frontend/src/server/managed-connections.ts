import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ManagedConnectionsContext,
  ManagedConnectionMutationResult,
  Problem,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ManagedConnectionsLoadResult =
  | { status: 'ok'; context: ManagedConnectionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const connectionsPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/connections`

export const loadManagedConnections = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data }): Promise<ManagedConnectionsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: connectionsPath(data.workspaceId, data.targetId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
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
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type ManagedConnectionOutcome =
  | { status: number; result: ManagedConnectionMutationResult | null; problem: Problem | null }

const mutateConnection = async (
  data: { workspaceId: number; targetId: number; reviewToken: string; csrf: string },
  action: 'apply' | 'remove',
): Promise<ManagedConnectionOutcome> => {
  setResponseHeader('Cache-Control', 'private, no-store')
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

export const applyManagedConnection = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; targetId: number; reviewToken: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ManagedConnectionOutcome> => mutateConnection(data, 'apply'))

export const removeManagedConnection = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; targetId: number; reviewToken: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ManagedConnectionOutcome> => mutateConnection(data, 'remove'))

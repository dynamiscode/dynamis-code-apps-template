import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { ManagedFeaturesContext, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ManagedFeaturesLoadResult =
  | { status: 'ok'; context: ManagedFeaturesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const featuresPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/features`

export const loadManagedFeatures = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data }): Promise<ManagedFeaturesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: featuresPath(data.workspaceId, data.targetId),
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
      throw new Error(problem?.detail ?? 'Unable to load feature restrictions')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ManagedFeaturesContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type SetManagedFeatureOutcome =
  | { status: number; context: ManagedFeaturesContext | null; problem: Problem | null }

export const setManagedFeatureRestriction = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; targetId: number; feature: string; restricted: boolean; revision: number; csrf: string }) =>
      input,
  )
  .handler(async ({ data }): Promise<SetManagedFeatureOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: featuresPath(data.workspaceId, data.targetId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ feature: data.feature, restricted: data.restricted, revision: data.revision }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, context: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, context: (await response.json()) as ManagedFeaturesContext, problem: null }
  })

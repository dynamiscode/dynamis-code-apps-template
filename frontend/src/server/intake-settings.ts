import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { IntakeSettingsContext, IntakeSettingsRequest, Problem } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type IntakeSettingsLoadResult =
  | { status: 'ok'; context: IntakeSettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export type IntakeSettingsAction = 'create' | 'rotate' | 'disable' | 'consent'

const settingsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/intake`

export const loadIntakeSettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<IntakeSettingsLoadResult> => {
    const response = await privateUIFetch({
      path: settingsPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'unavailable' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load intake settings')
    }
    return {
      status: 'ok',
      context: (await response.json()) as IntakeSettingsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type IntakeSettingsView =
  | { status: 'ok'; context: IntakeSettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only; key/input hold no session/CSRF/token values.
export function intakeSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the router-wide cache across navigations.
    staleTime: 0,
    queryKey: ['intake-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadIntakeSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): IntakeSettingsView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type IntakeSettingsOutcome =
  | { status: number; context: IntakeSettingsContext | null; problem: Problem | null }

export const mutateIntakeSettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; action: IntakeSettingsAction; body: IntakeSettingsRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<IntakeSettingsOutcome> => {
    const response = await privateUIFetch({
      path: `${settingsPath(data.workspaceId)}/${data.action}`,
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, context: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
    return { status: response.status, context: (await response.json()) as IntakeSettingsContext, problem: null }
  })

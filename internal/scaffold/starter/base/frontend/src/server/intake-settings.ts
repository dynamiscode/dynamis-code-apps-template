import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { IntakeSettingsContext, IntakeSettingsRequest, Problem } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type IntakeSettingsLoadResult =
  | { status: 'ok'; context: IntakeSettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export type IntakeSettingsAction = 'create' | 'rotate' | 'disable' | 'consent' | 'offering'

const settingsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/intake`

export const loadIntakeSettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<IntakeSettingsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: settingsPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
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
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type IntakeSettingsOutcome =
  | { status: number; context: IntakeSettingsContext | null; problem: Problem | null }

export const mutateIntakeSettings = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; action: IntakeSettingsAction; body: IntakeSettingsRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeSettingsOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${settingsPath(data.workspaceId)}/${data.action}`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, context: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
    return { status: response.status, context: (await response.json()) as IntakeSettingsContext, problem: null }
  })

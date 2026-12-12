import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ManagedLimitsContext,
  ManagedLimitsSaveRequest,
  ManagedLimitsValidationProblem,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ManagedLimitsProblem = ManagedLimitsValidationProblem

export type ManagedLimitsLoadResult =
  | { status: 'ok'; context: ManagedLimitsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const limitsPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/${targetId}/limits`

export const loadManagedLimits = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data }): Promise<ManagedLimitsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: limitsPath(data.workspaceId, data.targetId),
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
      throw new Error(problem?.detail ?? 'Unable to load the limits')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ManagedLimitsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type ManagedLimitsSaveOutcome =
  | { status: number; result: ManagedLimitsContext | null; problem: ManagedLimitsProblem | null }

export const saveManagedLimits = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; targetId: number; body: ManagedLimitsSaveRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data }): Promise<ManagedLimitsSaveOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: limitsPath(data.workspaceId, data.targetId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, result: null, problem: (await readProblem(response)) as ManagedLimitsProblem | null }
    return { status: response.status, result: (await response.json()) as ManagedLimitsContext, problem: null }
  })

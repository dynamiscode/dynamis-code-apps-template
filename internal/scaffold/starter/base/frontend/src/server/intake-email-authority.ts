import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  IntakeEmailAuthorityContext,
  Problem,
  UpdateIntakeEmailAuthorityRequest,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type IntakeEmailAuthorityLoadResult =
  | { status: 'ok'; context: IntakeEmailAuthorityContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

const authorityPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/authorities/intake-email`

export const loadIntakeEmailAuthority = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: authorityPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load intake email delivery settings')
    }
    return {
      status: 'ok',
      context: (await response.json()) as IntakeEmailAuthorityContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type IntakeEmailAuthorityOutcome =
  | { status: number; context: IntakeEmailAuthorityContext | null; problem: Problem | null }

async function authorityPost(
  path: string,
  csrf: string,
  body: UpdateIntakeEmailAuthorityRequest | Record<string, never>,
): Promise<IntakeEmailAuthorityOutcome> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, context: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
  return { status: response.status, context: (await response.json()) as IntakeEmailAuthorityContext, problem: null }
}

export const saveIntakeEmailAuthority = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: UpdateIntakeEmailAuthorityRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityOutcome> =>
    authorityPost(`${authorityPath(data.workspaceId)}/save`, data.csrf, data.body),
  )

export const clearIntakeEmailAuthority = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityOutcome> =>
    authorityPost(`${authorityPath(data.workspaceId)}/clear`, data.csrf, {}),
  )

export const retryIntakeEmailDeliveries = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityOutcome> =>
    authorityPost(`${authorityPath(data.workspaceId)}/retry`, data.csrf, {}),
  )

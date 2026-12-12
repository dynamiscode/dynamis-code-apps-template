import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { AccountSessionsContext, Problem, RevokeSessionResult } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type SessionsLoadResult =
  | { status: 'ok'; sessions: AccountSessionsContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadSessions = createServerFn({ method: 'GET' }).handler(async (): Promise<SessionsLoadResult> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/account/sessions',
    method: 'GET',
    session: cookies[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
  })
  if (response.status === 401) {
    clearSessionCookies()
    return { status: 'signed-out' }
  }
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? 'Unable to load sessions')
  }
  return {
    status: 'ok',
    sessions: (await response.json()) as AccountSessionsContext,
    csrf: cookies[csrfCookieName] ?? null,
  }
})

export type RevokeSessionOutcome =
  | { status: number; result: RevokeSessionResult | null; problem: Problem | null }

export const revokeSession = createServerFn({ method: 'POST' })
  .validator((input: { sessionId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<RevokeSessionOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/account/sessions/${encodeURIComponent(data.sessionId)}/revoke`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    const result = (await response.json()) as RevokeSessionResult
    // Revoking the current session ends this local session too.
    if (result.currentSessionRevoked) clearSessionCookies()
    return { status: response.status, result, problem: null }
  })

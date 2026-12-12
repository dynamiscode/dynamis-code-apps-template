import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { ClientWriteResultContext } from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ClientWriteResultLoadResult =
  | { status: 'ok'; context: ClientWriteResultContext }
  | { status: 'signed-out' }
  | { status: 'denied' }

export const loadClientWriteResult = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<ClientWriteResultLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/result`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    // Go conceals a non-member workspace as 404 and refuses an
    // MFA-incomplete session as 403; both are the denied state here.
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the client result')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ClientWriteResultContext,
    }
  })

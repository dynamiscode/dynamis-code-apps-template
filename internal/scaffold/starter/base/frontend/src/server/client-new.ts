import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateNewClientRequest,
  CreateNewClientResult,
  NewClientContext,
  NewClientValidationProblem,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type NewClientLoadResult =
  | { status: 'ok'; context: NewClientContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const newClientPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/new`

export const loadNewClient = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<NewClientLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: newClientPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load new client')
    }
    return {
      status: 'ok',
      context: (await response.json()) as NewClientContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type NewClientOutcome =
  | { status: number; result: CreateNewClientResult | null; problem: NewClientValidationProblem | null }

export const createNewClient = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateNewClientRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<NewClientOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const session = getCookies()[sessionCookieName]
    if (!session) return { status: 401, result: null, problem: null }
    const response = await privateUIFetch({
      path: newClientPath(data.workspaceId),
      method: 'POST',
      session,
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return {
        status: response.status,
        result: null,
        problem: ((await readProblem(response)) ?? null) as NewClientValidationProblem | null,
      }
    return {
      status: response.status,
      result: (await response.json()) as CreateNewClientResult,
      problem: null,
    }
  })

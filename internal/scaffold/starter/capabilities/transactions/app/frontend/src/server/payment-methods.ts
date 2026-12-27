import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  Problem,
  SaveWorkspacePaymentMethodRequest,
  SaveWorkspacePaymentMethodResult,
  WorkspacePaymentMethodsContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspacePaymentMethodsLoadResult =
  | { status: 'ok'; context: WorkspacePaymentMethodsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const paymentMethodsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/payment-methods`

export const loadWorkspacePaymentMethods = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspacePaymentMethodsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: paymentMethodsPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load payment methods')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspacePaymentMethodsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspacePaymentMethodOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

export const saveWorkspacePaymentMethod = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: SaveWorkspacePaymentMethodRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspacePaymentMethodOutcome<SaveWorkspacePaymentMethodResult>> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: paymentMethodsPath(data.workspaceId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
    return { status: response.status, result: (await response.json()) as SaveWorkspacePaymentMethodResult, problem: null }
  })

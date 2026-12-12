import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateWorkspaceAPITokenRequest,
  WorkspaceAPITokenResult,
  WorkspaceAPITokenValidationProblem,
  WorkspaceAPITokensContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceAPITokenProblem = WorkspaceAPITokenValidationProblem

export type WorkspaceAPITokensLoadResult =
  | { status: 'ok'; context: WorkspaceAPITokensContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const tokensPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/tokens`

export const loadWorkspaceAPITokens = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceAPITokensLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: tokensPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load API tokens')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspaceAPITokensContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceAPITokenOutcome =
  | { status: number; result: WorkspaceAPITokenResult | null; problem: WorkspaceAPITokenProblem | null }

async function tokenPost(
  path: string,
  csrf: string,
  body: CreateWorkspaceAPITokenRequest | { tokenId: string; confirm?: boolean },
): Promise<WorkspaceAPITokenOutcome> {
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
    return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as WorkspaceAPITokenProblem | null }
  return { status: response.status, result: (await response.json()) as WorkspaceAPITokenResult, problem: null }
}

export const createWorkspaceAPIToken = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateWorkspaceAPITokenRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAPITokenOutcome> =>
    tokenPost(`${tokensPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export const revokeWorkspaceAPIToken = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; tokenId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceAPITokenOutcome> =>
    tokenPost(`${tokensPath(data.workspaceId)}/revoke`, data.csrf, {
      tokenId: data.tokenId,
      confirm: data.confirm,
    }),
  )

import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateWorkspaceWebhookRequest,
  CreateWorkspaceWebhookResult,
  DeleteWorkspaceWebhookResult,
  Problem,
  RotateWorkspaceWebhookSecretResult,
  WorkspaceWebhooksContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceWebhooksLoadResult =
  | { status: 'ok'; context: WorkspaceWebhooksContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const webhooksPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/webhooks`

export const loadWorkspaceWebhooks = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhooksLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: webhooksPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load webhooks')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspaceWebhooksContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceWebhookOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

async function webhookPost<T>(
  path: string,
  csrf: string,
  body: CreateWorkspaceWebhookRequest | { confirm: boolean } | Record<string, never>,
): Promise<WorkspaceWebhookOutcome<T>> {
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
    return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createWorkspaceWebhook = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateWorkspaceWebhookRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhookOutcome<CreateWorkspaceWebhookResult>> =>
    webhookPost<CreateWorkspaceWebhookResult>(`${webhooksPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export const rotateWorkspaceWebhookSecret = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; webhookId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhookOutcome<RotateWorkspaceWebhookSecretResult>> =>
    webhookPost<RotateWorkspaceWebhookSecretResult>(
      `${webhooksPath(data.workspaceId)}/${encodeURIComponent(data.webhookId)}/rotate`,
      data.csrf,
      {},
    ),
  )

export const deleteWorkspaceWebhook = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; webhookId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhookOutcome<DeleteWorkspaceWebhookResult>> =>
    webhookPost<DeleteWorkspaceWebhookResult>(
      `${webhooksPath(data.workspaceId)}/${encodeURIComponent(data.webhookId)}/delete`,
      data.csrf,
      { confirm: data.confirm },
    ),
  )

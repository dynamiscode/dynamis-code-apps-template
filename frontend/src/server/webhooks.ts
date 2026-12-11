import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type {
  CreateWorkspaceWebhookRequest,
  CreateWorkspaceWebhookResult,
  DeleteWorkspaceWebhookResult,
  Problem,
  RotateWorkspaceWebhookSecretResult,
  WorkspaceWebhooksContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceWebhooksLoadResult =
  | { status: 'ok'; context: WorkspaceWebhooksContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const webhooksPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/webhooks`

export const loadWorkspaceWebhooks = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceWebhooksLoadResult> => {
    const response = await privateUIFetch({
      path: webhooksPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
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
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceWebhooksView =
  | { status: 'ok'; context: WorkspaceWebhooksContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: loader input is { workspaceId }
// with no validateSearch/filters/page, so no filter or page identity
// exists to add. Key holds no session/CSRF/token values.
export function workspaceWebhooksOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-webhooks', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceWebhooks({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceWebhooksView =>
      result.status === 'ok' ? { status: 'ok', context: result.context, csrf: result.csrf } : result,
  })
}

export type WorkspaceWebhookOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

async function webhookPost<T>(
  path: string,
  csrf: string,
  body: CreateWorkspaceWebhookRequest | { confirm: boolean } | Record<string, never>,
): Promise<WorkspaceWebhookOutcome<T>> {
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

export const createWorkspaceWebhook = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateWorkspaceWebhookRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhookOutcome<CreateWorkspaceWebhookResult>> =>
    webhookPost<CreateWorkspaceWebhookResult>(`${webhooksPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export const rotateWorkspaceWebhookSecret = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; webhookId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhookOutcome<RotateWorkspaceWebhookSecretResult>> =>
    webhookPost<RotateWorkspaceWebhookSecretResult>(
      `${webhooksPath(data.workspaceId)}/${encodeURIComponent(data.webhookId)}/rotate`,
      data.csrf,
      {},
    ),
  )

export const deleteWorkspaceWebhook = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; webhookId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceWebhookOutcome<DeleteWorkspaceWebhookResult>> =>
    webhookPost<DeleteWorkspaceWebhookResult>(
      `${webhooksPath(data.workspaceId)}/${encodeURIComponent(data.webhookId)}/delete`,
      data.csrf,
      { confirm: data.confirm },
    ),
  )

import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  AssistantApprovalDecisionRequest,
  AssistantContext,
  AssistantConversationList,
  AssistantConversationSummary,
  AssistantConversationView,
  AssistantRunActionRequest,
  AssistantToolDetail,
  CreateAssistantConversationRequest,
  Problem,
  SendAssistantMessageRequest,
} from './private-ui-types'
import { csrfCookieName, privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

const basePath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/assistant`
const conversationPath = (workspaceId: number, conversationId: string) =>
  `${basePath(workspaceId)}/conversations/${encodeURIComponent(conversationId)}`

export type AssistantContextLoadResult = { status: 'ok'; context: AssistantContext; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' }
export type AssistantConversationsLoadResult = { status: 'ok'; conversations: AssistantConversationSummary[]; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' }
export type AssistantConversationLoadResult = { status: 'ok'; view: AssistantConversationView; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' } | { status: 'not-found' }
export type AssistantMutationResult = { status: number; view: AssistantConversationView | null; conversation: AssistantConversationSummary | null; problem: Problem | null }

export const loadAssistantContext = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<AssistantContextLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: basePath(data.workspaceId), method: 'GET',
      session: getCookies()[sessionCookieName], requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) throw new Error((await readProblem(response))?.detail ?? 'Unable to load assistant')
    return { status: 'ok', context: (await response.json()) as AssistantContext, csrf: getCookies()[csrfCookieName] ?? null }
  })

export const listAssistantConversations = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<AssistantConversationsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${basePath(data.workspaceId)}/conversations`, method: 'GET',
      session: getCookies()[sessionCookieName], requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) throw new Error((await readProblem(response))?.detail ?? 'Unable to load conversations')
    const list = (await response.json()) as AssistantConversationList
    return { status: 'ok', conversations: list.conversations, csrf: getCookies()[csrfCookieName] ?? null }
  })

export const loadAssistantConversation = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; conversationId: string }) => input)
  .handler(async ({ data }): Promise<AssistantConversationLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: conversationPath(data.workspaceId, data.conversationId), method: 'GET',
      session: getCookies()[sessionCookieName], requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'not-found' }
    if (!response.ok) throw new Error((await readProblem(response))?.detail ?? 'Unable to load conversation')
    return { status: 'ok', view: (await response.json()) as AssistantConversationView, csrf: getCookies()[csrfCookieName] ?? null }
  })

async function mutate<T>(path: string, method: 'POST' | 'PATCH', csrf: string, body: object): Promise<{ status: number; result: T | null; problem: Problem | null }> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path, method, session: getCookies()[sessionCookieName], csrf,
    origin: getRequestHeader('origin'), requestId: getRequestHeader('x-request-id'), body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createAssistantConversation = createServerFn({ method: 'POST' })
  .validator((input: CreateAssistantConversationRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<AssistantMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutate<AssistantConversationSummary>(`${basePath(workspaceId)}/conversations`, 'POST', csrf, body)
    return { status: outcome.status, view: null, conversation: outcome.result, problem: outcome.problem }
  })

export const sendAssistantMessage = createServerFn({ method: 'POST' })
  .validator((input: SendAssistantMessageRequest & { workspaceId: number; conversationId?: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, csrf, ...body } = data
    const target = conversationId && conversationId !== 'new'
      ? `${conversationPath(workspaceId, conversationId)}/messages`
      : `${basePath(workspaceId)}/conversations/new/messages`
    const outcome = await mutate<AssistantConversationView>(target, 'POST', csrf, body)
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const stopAssistantRun = createServerFn({ method: 'POST' })
  .validator((input: AssistantRunActionRequest & { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<AssistantMutationResult> => {
    const outcome = await mutate<AssistantConversationView>(`${conversationPath(data.workspaceId, data.conversationId)}/stop`, 'POST', data.csrf, { runId: data.runId })
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const resumeAssistantRun = createServerFn({ method: 'POST' })
  .validator((input: AssistantRunActionRequest & { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<AssistantMutationResult> => {
    const outcome = await mutate<AssistantConversationView>(`${conversationPath(data.workspaceId, data.conversationId)}/resume`, 'POST', data.csrf, { runId: data.runId })
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const decideAssistantApproval = createServerFn({ method: 'POST' })
  .validator((input: AssistantApprovalDecisionRequest & { workspaceId: number; conversationId: string; approvalId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<AssistantMutationResult> => {
    const outcome = await mutate<AssistantConversationView>(
      `${conversationPath(data.workspaceId, data.conversationId)}/approvals/${encodeURIComponent(data.approvalId)}/decision`,
      'POST',
      data.csrf,
      { decision: data.decision },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const proxyAssistantStream = createServerOnlyFn(async (request: Request, workspaceId: string, conversationId: string): Promise<Response> => {
  const response = await privateUIFetch({
    path: `/_internal/ui/v1/workspaces/${encodeURIComponent(workspaceId)}/assistant/conversations/${encodeURIComponent(conversationId)}/stream${new URL(request.url).search}`,
    method: 'GET',
    session: getCookies()[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
    lastEventId: request.headers.get('last-event-id') ?? undefined,
    signal: request.signal,
  })
  if (response.status === 401) clearSessionCookies()
  const headers = new Headers({ 'Cache-Control': 'private, no-store' })
  for (const name of ['Content-Type', 'Retry-After', 'X-Accel-Buffering']) {
    const value = response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(response.body, { status: response.status, headers })
})


export type AssistantToolDetailLoadResult =
  | { status: 'ok'; detail: AssistantToolDetail }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

export const loadAssistantToolDetail = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; conversationId: string; callId: string }) => input)
  .handler(async ({ data }): Promise<AssistantToolDetailLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${conversationPath(data.workspaceId, data.conversationId)}/tools/${encodeURIComponent(data.callId)}`,
      method: 'GET',
      session: getCookies()[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) { clearSessionCookies(); return { status: 'signed-out' } }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'not-found' }
    if (!response.ok) throw new Error((await readProblem(response))?.detail ?? 'Unable to load tool details')
    return { status: 'ok', detail: (await response.json()) as AssistantToolDetail }
  })

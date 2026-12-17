import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import type {
  AssistantApprovalDecisionRequest,
  AssistantContext,
  AssistantConversationDeletion,
  AssistantConversationList,
  AssistantConversationModeRequest,
  AssistantConversationModelRequest,
  AssistantConversationSummary,
  AssistantConversationView,
  AssistantPreferences,
  AssistantPreferencesRequest,
  AssistantReferenceResolveResponse,
  AssistantReferenceView,
  AssistantRunActionRequest,
  AssistantToolDetail,
  CreateAssistantConversationRequest,
  Problem,
  ResolveAssistantReferencesRequest,
  SendAssistantMessageRequest,
} from './private-ui-types'
import { clearSessionOn401, loadAuthedGet, mutateAuthed, privateUIFetch, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const basePath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/assistant`
const conversationPath = (workspaceId: number, conversationId: string) =>
  `${basePath(workspaceId)}/conversations/${encodeURIComponent(conversationId)}`

export type AssistantContextLoadResult = { status: 'ok'; context: AssistantContext; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' }
export type AssistantConversationsLoadResult =
  | { status: 'ok'; conversations: AssistantConversationSummary[]; total: number; page: number; limit: number; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }
export type AssistantConversationLoadResult = { status: 'ok'; view: AssistantConversationView; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' } | { status: 'not-found' } | { status: 'unavailable' }
export type AssistantMutationResult = { status: number; view: AssistantConversationView | null; conversation: AssistantConversationSummary | null; problem: Problem | null }
export type AssistantConversationRenameResult = { status: number; conversation: AssistantConversationSummary | null; problem: Problem | null }
export type AssistantConversationDeleteResult = { status: number; deletion: AssistantConversationDeletion | null; problem: Problem | null }
export type AssistantConversationsQuery = { workspaceId: number; q?: string; page?: number; limit?: number }
export type AssistantPreferencesLoadResult = { status: 'ok'; preferences: AssistantPreferences; csrf: string | null } | { status: 'signed-out' } | { status: 'denied' }
export type AssistantPreferencesMutationResult = { status: number; preferences: AssistantPreferences | null; problem: Problem | null }

export const loadAssistantContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<AssistantContextLoadResult> => {
    const result = await loadAuthedGet<AssistantContext>(
      context,
      { path: basePath(data.workspaceId), deniedStatuses: [403], errorMessage: 'Unable to load assistant' },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

export const listAssistantConversations = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: AssistantConversationsQuery) => input)
  .handler(async ({ data, context }): Promise<AssistantConversationsLoadResult> => {
    const params = new URLSearchParams()
    if (data.q) params.set('q', data.q)
    if (data.page) params.set('page', String(data.page))
    if (data.limit) params.set('limit', String(data.limit))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const result = await loadAuthedGet<AssistantConversationList, true, { status: 'unavailable' }>(
      context,
      {
        path: `${basePath(data.workspaceId)}/conversations${suffix}`,
        deniedStatuses: [403],
        mapNotFound: true,
        mapStatus: (status) => (status === 503 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load conversations',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status === 'not-found') return { status: 'unavailable' }
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      conversations: result.data.conversations,
      total: result.data.total,
      page: result.data.page,
      limit: result.data.limit,
      csrf: context.csrfCookie,
    }
  })

export const loadAssistantConversation = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; conversationId: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantConversationLoadResult> => {
    const result = await loadAuthedGet<AssistantConversationView, true, { status: 'unavailable' }>(
      context,
      {
        path: conversationPath(data.workspaceId, data.conversationId),
        deniedStatuses: [403],
        mapNotFound: true,
        mapStatus: (status) => (status === 503 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load conversation',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', view: result.data, csrf: context.csrfCookie }
  })

export const createAssistantConversation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: CreateAssistantConversationRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<AssistantConversationSummary>(
      context,
      { path: `${basePath(workspaceId)}/conversations`, method: 'POST', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: null, conversation: outcome.result, problem: outcome.problem }
  })

export const sendAssistantMessage = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SendAssistantMessageRequest & { workspaceId: number; conversationId?: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, csrf, ...body } = data
    const target = conversationId && conversationId !== 'new'
      ? `${conversationPath(workspaceId, conversationId)}/messages`
      : `${basePath(workspaceId)}/conversations/new/messages`
    const outcome = await mutateAuthed<AssistantConversationView>(
      context,
      { path: target, method: 'POST', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export type AssistantReferenceResolveResult = {
  status: number
  references: AssistantReferenceView[] | null
  problem: Problem | null
}

export const resolveAssistantReferences = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: ResolveAssistantReferencesRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantReferenceResolveResult> => {
    const { workspaceId, csrf, references } = data
    const outcome = await mutateAuthed<AssistantReferenceResolveResponse>(
      context,
      { path: `${basePath(workspaceId)}/references/resolve`, method: 'POST', csrf, body: { references } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return {
      status: outcome.status,
      references: outcome.result?.references ?? null,
      problem: outcome.problem,
    }
  })

export const loadAssistantPreferences = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<AssistantPreferencesLoadResult> => {
    const result = await loadAuthedGet<AssistantPreferences>(
      context,
      { path: `${basePath(data.workspaceId)}/preferences`, deniedStatuses: [403], errorMessage: 'Unable to load AI preferences' },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', preferences: result.data, csrf: context.csrfCookie }
  })

export function assistantPreferencesOptions(query: { workspaceId: number }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['assistant-preferences', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadAssistantPreferences({ data: { workspaceId: query.workspaceId } }),
    select: (result) => result,
  })
}

export const saveAssistantPreferences = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AssistantPreferencesRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantPreferencesMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<AssistantPreferences>(
      context,
      { path: `${basePath(workspaceId)}/preferences`, method: 'PATCH', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, preferences: outcome.result, problem: outcome.problem }
  })

export const setAssistantConversationModel = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AssistantConversationModelRequest & { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, csrf, model, reasoningLevel } = data
    const outcome = await mutateAuthed<AssistantConversationView>(
      context,
      { path: `${conversationPath(workspaceId, conversationId)}/model`, method: 'POST', csrf, body: { model, reasoningLevel } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const setAssistantConversationMode = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AssistantConversationModeRequest & { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, csrf, mode, confirmed } = data
    const outcome = await mutateAuthed<AssistantConversationView>(
      context,
      { path: `${conversationPath(workspaceId, conversationId)}/mode`, method: 'POST', csrf, body: { mode, confirmed: confirmed === true } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const stopAssistantRun = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AssistantRunActionRequest & { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, csrf, runId } = data
    const outcome = await mutateAuthed<AssistantConversationView>(
      context,
      { path: `${conversationPath(workspaceId, conversationId)}/stop`, method: 'POST', csrf, body: { runId } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const resumeAssistantRun = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AssistantRunActionRequest & { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, csrf, runId } = data
    const outcome = await mutateAuthed<AssistantConversationView>(
      context,
      { path: `${conversationPath(workspaceId, conversationId)}/resume`, method: 'POST', csrf, body: { runId } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

export const decideAssistantApproval = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AssistantApprovalDecisionRequest & { workspaceId: number; conversationId: string; approvalId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantMutationResult> => {
    const { workspaceId, conversationId, approvalId, csrf, decision } = data
    const outcome = await mutateAuthed<AssistantConversationView>(
      context,
      {
        path: `${conversationPath(workspaceId, conversationId)}/approvals/${encodeURIComponent(approvalId)}/decision`,
        method: 'POST',
        csrf,
        body: { decision },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, view: outcome.result, conversation: null, problem: outcome.problem }
  })

// Server-only stream proxy: forwards the session cookie, request id and abort
// signal, preserves Go's status/problem body, and returns the response stream
// without buffering. The browser never receives the private service credential.
export const proxyAssistantStream = createServerOnlyFn(async (request: Request, workspaceId: string, conversationId: string): Promise<Response> => {
  const search = new URL(request.url).search
  const response = await privateUIFetch({
    path: `/_internal/ui/v1/workspaces/${encodeURIComponent(workspaceId)}/assistant/conversations/${encodeURIComponent(conversationId)}/stream${search}`,
    method: 'GET',
    session: getCookies()[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
    lastEventId: request.headers.get('last-event-id') ?? undefined,
    signal: request.signal,
  })
  clearSessionOn401(response, clearSessionCookies)
  const headers = new Headers({ 'Cache-Control': 'private, no-store' })
  for (const name of ['Content-Type', 'Retry-After', 'X-Accel-Buffering']) {
    const value = response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(response.body, { status: response.status, headers })
})

export function assistantConversationsOptions(query: AssistantConversationsQuery) {
  return queryOptions({
    staleTime: 0,
    queryKey: [
      'assistant-conversations',
      { workspaceId: query.workspaceId, q: query.q, page: query.page, limit: query.limit },
    ] as const,
    queryFn: () =>
      listAssistantConversations({
        data: { workspaceId: query.workspaceId, q: query.q, page: query.page, limit: query.limit },
      }),
    select: (result) => result,
  })
}

export const renameAssistantConversation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; conversationId: string; csrf: string; title: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantConversationRenameResult> => {
    const { workspaceId, conversationId, csrf, title } = data
    const outcome = await mutateAuthed<AssistantConversationSummary>(
      context,
      { path: conversationPath(workspaceId, conversationId), method: 'PATCH', csrf, body: { title } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, conversation: outcome.result, problem: outcome.problem }
  })

export const deleteAssistantConversation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; conversationId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantConversationDeleteResult> => {
    const { workspaceId, conversationId, csrf } = data
    const outcome = await mutateAuthed<AssistantConversationDeletion>(
      context,
      { path: conversationPath(workspaceId, conversationId), method: 'DELETE', csrf },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, deletion: outcome.result, problem: outcome.problem }
  })


export type AssistantToolDetailLoadResult =
  | { status: 'ok'; detail: AssistantToolDetail }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'not-found' }

export const loadAssistantToolDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; conversationId: string; callId: string }) => input)
  .handler(async ({ data, context }): Promise<AssistantToolDetailLoadResult> => {
    const result = await loadAuthedGet<AssistantToolDetail, true>(
      context,
      {
        path: `${conversationPath(data.workspaceId, data.conversationId)}/tools/${encodeURIComponent(data.callId)}`,
        deniedStatuses: [403],
        mapNotFound: true,
        errorMessage: 'Unable to load tool details',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', detail: result.data }
  })

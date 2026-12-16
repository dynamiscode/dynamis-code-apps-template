import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []
let mutationResult = null
let mutationProblem = null

mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: (handler) => handler,
  createServerFn: () => {
    const chain = {
      middleware: () => chain,
      validator: () => chain,
      handler: (handler) => handler,
    }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getCookies: () => ({ session: 'session-secret' }),
  getRequestHeader: () => 'req-1',
}))
mock.module('@tanstack/react-query', () => ({ queryOptions: (options) => options }))
mock.module('./private-ui', () => ({
  sessionCookieName: 'session',
  csrfCookieName: 'csrf',
  clearSessionOn401: () => undefined,
  loadAuthedGet: async () => ({
    status: 'ok',
    data: {
      workspaceId: 1, accessGranted: true, accessSource: 'role', canUse: true,
      models: [{ model: 'gpt-b', reasoningLevels: ['high'] }],
      defaultModel: 'gpt-b', defaultReasoningLevel: 'high', model: 'gpt-b', reasoningLevel: 'high', selectionState: 'ok',
    },
  }),
  mutateAuthed: async (_context, input) => {
    calls.push(input)
    return { status: mutationProblem ? 409 : 200, result: mutationProblem ? null : mutationResult, problem: mutationProblem }
  },
  privateUIFetch: async () => new Response(null, { status: 200 }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))

const { loadAssistantPreferences, saveAssistantPreferences, setAssistantConversationModel, setAssistantConversationMode, sendAssistantMessage } = await import('./assistant.ts')

beforeEach(() => {
  calls.length = 0
  mutationProblem = null
  mutationResult = {
    workspaceId: 1, accessGranted: true, accessSource: 'role', canUse: true,
    models: [{ model: 'gpt-b', reasoningLevels: ['high'] }],
    defaultModel: 'gpt-b', defaultReasoningLevel: 'high', model: 'gpt-b', reasoningLevel: 'high', selectionState: 'ok',
  }
})

describe('assistant preferences BFF', () => {
  test('loads member preferences from the workspace-scoped private endpoint with CSRF', async () => {
    const result = await loadAssistantPreferences({ data: { workspaceId: 1 }, context: { csrfCookie: 'csrf-token' } })
    expect(result.status).toBe('ok')
    expect(result.preferences.models).toEqual([{ model: 'gpt-b', reasoningLevels: ['high'] }])
    expect(result.csrf).toBe('csrf-token')
  })

  test('saves member default model and supported reasoning with session and CSRF', async () => {
    const result = await saveAssistantPreferences({
      data: { workspaceId: 1, csrf: 'csrf-token', model: 'gpt-b', reasoningLevel: 'high' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(result.preferences?.selectionState).toBe('ok')
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/1/assistant/preferences',
      method: 'PATCH',
      csrf: 'csrf-token',
      body: { model: 'gpt-b', reasoningLevel: 'high' },
    })
  })

  test('overrides one conversation model and keeps rejection problem for explicit reselection', async () => {
    mutationResult = {
      conversation: { id: 'c1', title: 'Work', mode: 'require_approval', model: '', reasoningLevel: '', modelState: 'unavailable', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
      messages: [], lastEventId: 0, stopDoesNotUndo: true,
    }
    const ok = await setAssistantConversationModel({
      data: { workspaceId: 1, conversationId: 'c1', csrf: 'csrf-token', model: 'gpt-b', reasoningLevel: 'high' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(ok.view?.conversation.model).toBe('')
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/1/assistant/conversations/c1/model',
      method: 'POST',
      csrf: 'csrf-token',
      body: { model: 'gpt-b', reasoningLevel: 'high' },
    })
    mutationProblem = { code: 'assistant-model-locked' }
    const rejected = await setAssistantConversationModel({
      data: { workspaceId: 1, conversationId: 'c1', csrf: 'csrf-token', model: 'gpt-a', reasoningLevel: 'low' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(rejected.status).toBe(409)
    expect(rejected.view).toBeNull()
    expect(rejected.problem?.code).toBe('assistant-model-locked')
  })
})

describe('assistant Auto mode BFF', () => {
  test('changes one conversation mode through the scoped endpoint with CSRF', async () => {
    mutationResult = {
      conversation: { id: 'c1', title: 'Work', mode: 'auto', model: 'gpt-b', reasoningLevel: 'high', modelState: 'available', createdAt: 't', updatedAt: 't', lastActivityAt: 't', deletionState: 'active' },
      messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
    }
    const result = await setAssistantConversationMode({
      data: { workspaceId: 1, conversationId: 'c1', csrf: 'csrf-token', mode: 'auto' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(result.view?.conversation.mode).toBe('auto')
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/1/assistant/conversations/c1/mode',
      method: 'POST',
      csrf: 'csrf-token',
      body: { mode: 'auto' },
    })
    mutationProblem = { code: 'assistant-mode-not-granted' }
    const rejected = await setAssistantConversationMode({
      data: { workspaceId: 1, conversationId: 'c1', csrf: 'csrf-token', mode: 'auto' },
      context: {},
    })
    expect(rejected.status).toBe(409)
    expect(rejected.view).toBeNull()
    expect(rejected.problem?.code).toBe('assistant-mode-not-granted')
  })

  test('new conversation sends the selected mode with the first message', async () => {
    mutationResult = {
      conversation: { id: 'c2', title: 'New', mode: 'auto', model: 'gpt-b', reasoningLevel: 'high', modelState: 'available', createdAt: 't', updatedAt: 't', lastActivityAt: 't', deletionState: 'active' },
      messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
    }
    const result = await sendAssistantMessage({
      data: { workspaceId: 1, conversationId: 'new', csrf: 'csrf-token', content: 'Run it', clientRequestId: 'req-1', model: 'gpt-b', reasoningLevel: 'high', mode: 'auto' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(result.view?.conversation.mode).toBe('auto')
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/1/assistant/conversations/new/messages',
      method: 'POST',
      csrf: 'csrf-token',
      body: { content: 'Run it', clientRequestId: 'req-1', model: 'gpt-b', reasoningLevel: 'high', mode: 'auto' },
    })
  })
})

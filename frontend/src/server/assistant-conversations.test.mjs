import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []
const loads = []
let loadResult = null
let loadTransportStatus = null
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
  loadAuthedGet: async (_context, input) => {
    loads.push(input)
    if (loadTransportStatus !== null) {
      return input.mapStatus?.(loadTransportStatus, undefined, undefined) ?? { status: 'denied' }
    }
    return loadResult
  },
  mutateAuthed: async (_context, input) => {
    calls.push(input)
    return { status: mutationProblem ? mutationProblem.status : 200, result: mutationProblem ? null : mutationResult, problem: mutationProblem?.problem ?? null }
  },
  privateUIFetch: async () => new Response(null, { status: 200 }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))

const { listAssistantConversations, loadAssistantConversation, renameAssistantConversation, deleteAssistantConversation, assistantConversationsOptions } = await import('./assistant.ts')

beforeEach(() => {
  calls.length = 0
  loads.length = 0
  loadTransportStatus = null
  mutationProblem = null
  loadResult = {
    status: 'ok',
    data: {
      conversations: [{ id: 'c1', title: 'Plan', mode: 'require_approval', model: 'gpt', createdAt: 't', updatedAt: 't', lastActivityAt: 't', reasoningLevel: '', modelState: 'available', deletionState: 'active' }],
      total: 7, page: 2, limit: 10,
    },
  }
  mutationResult = { id: 'c1', title: 'Renamed', mode: 'require_approval', model: 'gpt', createdAt: 't', updatedAt: 't', lastActivityAt: 't', reasoningLevel: '', modelState: 'available', deletionState: 'active' }
})

describe('assistant conversation management BFF', () => {
  test('encodes search and pagination and passes CSRF from session', async () => {
    const result = await listAssistantConversations({
      data: { workspaceId: 3, q: 'plan work', page: 2, limit: 10 },
      context: { csrfCookie: 'csrf-token' },
    })
    expect(result).toMatchObject({ status: 'ok', total: 7, page: 2, limit: 10, csrf: 'csrf-token' })
    expect(loads[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/3/assistant/conversations?q=plan+work&page=2&limit=10',
      deniedStatuses: [403],
      mapNotFound: true,
    })
  })

  test('maps not-found and denied list states', async () => {
    loadResult = { status: 'not-found' }
    expect((await listAssistantConversations({ data: { workspaceId: 3 }, context: {} })).status).toBe('unavailable')
    loadResult = { status: 'denied' }
    expect((await listAssistantConversations({ data: { workspaceId: 3 }, context: {} })).status).toBe('denied')
    loadResult = { status: 'signed-out' }
    expect((await listAssistantConversations({ data: { workspaceId: 3 }, context: {} })).status).toBe('signed-out')
  })

  test('maps recovery-unavailable list and conversation responses to unavailable', async () => {
    loadTransportStatus = 503
    expect((await listAssistantConversations({ data: { workspaceId: 3 }, context: {} })).status).toBe('unavailable')
    expect((await loadAssistantConversation({ data: { workspaceId: 3, conversationId: 'c1' }, context: {} })).status).toBe('unavailable')
  })

  test('query options include workspaceId and search identity', () => {
    const options = assistantConversationsOptions({ workspaceId: 3, q: 'plan', page: 2, limit: 10 })
    expect(options.queryKey).toEqual(['assistant-conversations', { workspaceId: 3, q: 'plan', page: 2, limit: 10 }])
    expect(options.staleTime).toBe(0)
  })

  test('renames through PATCH with CSRF and keeps rejection problem', async () => {
    const ok = await renameAssistantConversation({
      data: { workspaceId: 3, conversationId: 'c1', csrf: 'csrf-token', title: 'Renamed' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(ok.conversation?.title).toBe('Renamed')
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/3/assistant/conversations/c1',
      method: 'PATCH',
      csrf: 'csrf-token',
      body: { title: 'Renamed' },
    })
    mutationProblem = { status: 422, problem: { code: 'assistant-invalid', fields: { title: 'bad' } } }
    const rejected = await renameAssistantConversation({
      data: { workspaceId: 3, conversationId: 'c1', csrf: 'csrf-token', title: '' },
      context: {},
    })
    expect(rejected.status).toBe(422)
    expect(rejected.conversation).toBeNull()
    expect(rejected.problem?.code).toBe('assistant-invalid')
  })

  test('deletes through DELETE with CSRF and returns deletion state', async () => {
    mutationResult = { id: 'c1', deletionState: 'deletion_pending', reconciliationRequired: true }
    const pending = await deleteAssistantConversation({
      data: { workspaceId: 3, conversationId: 'c1', csrf: 'csrf-token' },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(pending.deletion?.deletionState).toBe('deletion_pending')
    expect(pending.deletion?.reconciliationRequired).toBe(true)
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/3/assistant/conversations/c1',
      method: 'DELETE',
      csrf: 'csrf-token',
    })
    mutationProblem = { status: 404, problem: { code: 'not-found' } }
    const missing = await deleteAssistantConversation({ data: { workspaceId: 3, conversationId: 'c1', csrf: 'csrf-token' }, context: {} })
    expect(missing.deletion).toBeNull()
    expect(missing.problem?.code).toBe('not-found')
  })
})

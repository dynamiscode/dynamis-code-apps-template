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
  loadAuthedGet: async () => ({ status: 'ok', data: {} }),
  mutateAuthed: async (_context, input) => {
    calls.push(input)
    return {
      status: mutationProblem ? mutationProblem.status : 200,
      result: mutationProblem ? null : mutationResult,
      problem: mutationProblem?.problem ?? null,
    }
  },
  privateUIFetch: async () => new Response(null, { status: 200 }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))

const { resolveAssistantReferences } = await import('./assistant.ts')

beforeEach(() => {
  calls.length = 0
  mutationProblem = null
  mutationResult = {
    references: [
      { kind: 'record', type: 'client', available: true, label: 'Acme Ltd', summary: 'Client' },
      { kind: 'list', type: 'clients', available: false },
    ],
  }
})

describe('assistant reference resolution BFF', () => {
  test('posts compact references with CSRF and returns ordered views', async () => {
    const result = await resolveAssistantReferences({
      data: {
        workspaceId: 3,
        csrf: 'csrf-token',
        references: [
          { kind: 'record', type: 'client', id: 'client-1' },
          { kind: 'list', type: 'clients', query: 'q=acme&page=2' },
        ],
      },
      context: { csrfCookie: 'csrf-token', session: 'session-secret', origin: 'https://app.example' },
    })
    expect(result).toMatchObject({
      status: 200,
      references: [
        { kind: 'record', type: 'client', available: true, label: 'Acme Ltd', summary: 'Client' },
        { kind: 'list', type: 'clients', available: false },
      ],
    })
    expect(calls[0]).toMatchObject({
      path: '/_internal/ui/v1/workspaces/3/assistant/references/resolve',
      method: 'POST',
      csrf: 'csrf-token',
      body: {
        references: [
          { kind: 'record', type: 'client', id: 'client-1' },
          { kind: 'list', type: 'clients', query: 'q=acme&page=2' },
        ],
      },
    })
  })

  test('keeps a safe error and no references on rejection', async () => {
    mutationProblem = { status: 409, problem: { code: 'assistant-reference-unavailable' } }
    const result = await resolveAssistantReferences({
      data: { workspaceId: 3, csrf: 'csrf-token', references: [{ kind: 'record', type: 'client', id: 'gone' }] },
      context: {},
    })
    expect(result.references).toBeNull()
    expect(result.problem?.code).toBe('assistant-reference-unavailable')
  })
})

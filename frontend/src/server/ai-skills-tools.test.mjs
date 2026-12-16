import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []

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
  getCookies: () => ({ '__Host-session': 'session-secret' }),
  getRequestHeader: () => 'req-1',
  setResponseHeader: () => undefined,
}))
mock.module('./private-ui', () => ({
  sessionCookieName: '__Host-session',
  csrfCookieName: '__Host-csrf',
  clearSessionOn401: () => undefined,
  privateUIFetch: async () => new Response(null, { status: 204 }),
  loadAuthedGet: async (_context, options) => {
    calls.push({ kind: 'get', options })
    if (options.path.includes('/tools/call-denied')) return { status: 'denied' }
    return {
      status: 'ok',
      data: {
        callId: 'call-1', toolName: 'clients_list_v1', title: 'List clients', status: 'completed',
        summary: 'Found 1 matching client.', arguments: { search: 'acme' }, detail: { clients: [] },
        createdAt: '2026-12-16T00:00:00Z', updatedAt: '2026-12-16T00:00:00Z',
      },
    }
  },
  mutateAuthed: async (_context, options) => {
    calls.push({ kind: 'mutation', options })
    return {
      status: 200,
      result: {
        workspaceId: 1, workspaceName: 'Alpha', role: 'owner', canManage: true, revision: 2,
        skills: [{ id: 'clients_overview', name: 'Client overview', purpose: 'Guide client summaries.', enabled: false }],
      },
      problem: null,
    }
  },
}))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))

const { loadAssistantToolDetail } = await import('./assistant.ts')
const { updateWorkspaceAISkills } = await import('./ai-settings.ts')

beforeEach(() => {
  calls.length = 0
})

describe('assistant tool detail and owner skill server functions', () => {
  test('loads authorized tool detail on demand with encoded call ID', async () => {
    const result = await loadAssistantToolDetail({ data: { workspaceId: 4, conversationId: 'conv-1', callId: 'call/1' } })
    expect(result.status).toBe('ok')
    expect(result.detail.summary).toBe('Found 1 matching client.')
    expect(calls).toHaveLength(1)
    expect(calls[0].options.path).toBe('/_internal/ui/v1/workspaces/4/assistant/conversations/conv-1/tools/call%2F1')
    expect(calls[0].options.deniedStatuses).toEqual([403])
    expect(calls[0].options.mapNotFound).toBe(true)
  })

  test('preserves denied tool detail status without exposing data', async () => {
    const result = await loadAssistantToolDetail({ data: { workspaceId: 4, conversationId: 'conv-1', callId: 'call-denied' } })
    expect(result).toEqual({ status: 'denied' })
  })

  test('saves explicit owner skill selection with revision and CSRF', async () => {
    const result = await updateWorkspaceAISkills({
      data: {
        workspaceId: 4, csrf: 'csrf-secret', revision: 1,
        skills: [{ id: 'clients_overview', enabled: false }],
      },
    })
    expect(result.status).toBe(200)
    expect(result.skills?.revision).toBe(2)
    expect(result.skills?.skills[0].enabled).toBe(false)
    expect(calls).toHaveLength(1)
    expect(calls[0].options.path).toBe('/_internal/ui/v1/workspaces/4/settings/ai/skills')
    expect(calls[0].options.method).toBe('PATCH')
    expect(calls[0].options.csrf).toBe('csrf-secret')
    expect(calls[0].options.body).toEqual({
      revision: 1,
      skills: [{ id: 'clients_overview', enabled: false }],
    })
  })
})

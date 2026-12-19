import { describe, expect, mock, test } from 'bun:test'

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
  getRequestHeader: () => undefined,
  setResponseHeader: () => undefined,
}))
mock.module('./private-ui', () => ({
  sessionCookieName: '__Host-session',
  csrfCookieName: '__Host-csrf',
  clearSessionOn401: () => undefined,
  loadAuthedGet: async () => ({ status: 'ok', data: {} }),
  mutateAuthed: async () => ({ status: 200, result: {}, problem: null }),
  privateUIFetch: async () => new Response('{"code":"session-required"}', {
    status: 401,
    headers: { 'Content-Type': 'application/problem+json' },
  }),
}))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))

const { proxyAssistantStream } = await import('./assistant.ts')

describe('assistant BFF stream proxy', () => {
  test('propagates Go problem status and body for a rejected stream', async () => {
    const response = await proxyAssistantStream(new Request('https://app.example/workspaces/1/assistant/stream?conversationId=c1'), '1', 'c1')
    expect(response.status).toBe(401)
    expect(response.headers.get('content-type')).toBe('application/problem+json')
    expect(await response.text()).toContain('session-required')
  })
})

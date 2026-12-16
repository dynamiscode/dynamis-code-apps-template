import { beforeEach, describe, expect, mock, test } from 'bun:test'

const calls = []
const headers = { 'x-request-id': 'req-1' }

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
  getRequestHeader: (name) => headers[name],
  setResponseHeader: () => undefined,
}))
mock.module('./private-ui', () => ({
  sessionCookieName: '__Host-session',
  csrfCookieName: '__Host-csrf',
  clearSessionOn401: () => undefined,
  loadAuthedGet: async () => ({ status: 'ok', data: {} }),
  mutateAuthed: async () => ({ status: 200, result: {}, problem: null }),
  privateUIFetch: async (request) => {
    calls.push(request)
    const stream = new ReadableStream({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('event: snapshot\ndata: {"conversation":{"id":"c1"}}\n\n'))
        controller.close()
      },
    })
    return new Response(stream, {
      status: 200,
      headers: {
        'Content-Type': 'text/event-stream',
        'Cache-Control': 'no-cache',
        'X-Accel-Buffering': 'no',
      },
    })
  },
}))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))

const { proxyAssistantStream } = await import('./assistant.ts')

beforeEach(() => {
  calls.length = 0
  headers['x-request-id'] = 'req-1'
})

describe('assistant BFF stream proxy', () => {
  test('forwards session, last-event-id, query and abort signal without buffering', async () => {
    const request = new Request('https://app.example/workspaces/1/assistant/stream?conversationId=c1&after=4', {
      headers: { 'last-event-id': '4' },
    })
    const response = await proxyAssistantStream(request, '1', 'c1')
    expect(calls).toHaveLength(1)
    expect(calls[0].path).toBe('/_internal/ui/v1/workspaces/1/assistant/conversations/c1/stream?conversationId=c1&after=4')
    expect(calls[0].session).toBe('session-secret')
    expect(calls[0].lastEventId).toBe('4')
    expect(calls[0].signal).toBe(request.signal)
    expect(response.status).toBe(200)
    expect(response.headers.get('content-type')).toBe('text/event-stream')
    expect(response.headers.get('x-accel-buffering')).toBe('no')
    expect(response.headers.get('cache-control')).toBe('private, no-store')
    expect(await response.text()).toContain('event: snapshot')
  })

  test('propagates Go problem status and body for a rejected stream', async () => {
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
    const { proxyAssistantStream: proxied } = await import(`./assistant.ts?rejected=${Date.now()}`)
    const response = await proxied(new Request('https://app.example/workspaces/1/assistant/stream?conversationId=c1'), '1', 'c1')
    expect(response.status).toBe(401)
    expect(response.headers.get('content-type')).toBe('application/problem+json')
    expect(await response.text()).toContain('session-required')
  })
})

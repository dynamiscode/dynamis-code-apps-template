import { afterAll, beforeAll, describe, expect, mock, test } from 'bun:test'

mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: (handler) => handler }))
const { forwardResendWebhook } = await import('./resend-webhook.ts')
const token = 'b'.repeat(43)
let server
let received

beforeAll(() => {
  server = Bun.serve({
    port: 0,
    fetch: async (request) => {
      received = { path: new URL(request.url).pathname, id: request.headers.get('svix-id'), timestamp: request.headers.get('svix-timestamp'), signature: request.headers.get('svix-signature'), cookie: request.headers.get('cookie'), authorization: request.headers.get('authorization'), bytes: new Uint8Array(await request.arrayBuffer()) }
      return new Response(null, { status: 204 })
    },
  })
  process.env.PRIVATE_UI_API_URL = server.url.origin
})
afterAll(() => server.stop())

describe('Resend webhook forwarding', () => {
  test('passes the exact body and Svix headers without browser credentials', async () => {
    const bytes = new TextEncoder().encode('{ "type": "email.delivered", "data": "ñ" }\n')
    const request = new Request('https://app.invalid/webhooks/resend/' + token, { method: 'POST', headers: { 'Svix-Id': 'msg_1', 'Svix-Timestamp': '1700000000', 'Svix-Signature': 'v1,synthetic', Cookie: 'session=synthetic', Authorization: 'Bearer synthetic' }, body: bytes })
    const response = await forwardResendWebhook(request, token)
    expect(response.status).toBe(204)
    expect(received.path).toBe('/webhooks/resend/' + token)
    expect(received.id).toBe('msg_1')
    expect(received.timestamp).toBe('1700000000')
    expect(received.signature).toBe('v1,synthetic')
    expect(received.cookie).toBeNull()
    expect(received.authorization).toBeNull()
    expect(received.bytes).toEqual(bytes)
  })

  test('rejects oversized bodies and malformed endpoint identifiers', async () => {
    const oversized = new Request('https://app.invalid/webhook', { method: 'POST', body: new Uint8Array((1 << 20) + 1) })
    expect((await forwardResendWebhook(oversized, token)).status).toBe(413)
    const malformed = new Request('https://app.invalid/webhook', { method: 'POST', body: '{}' })
    expect((await forwardResendWebhook(malformed, '../unsafe')).status).toBe(400)
  })
})

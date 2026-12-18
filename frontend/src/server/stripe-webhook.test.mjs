import { afterAll, beforeAll, describe, expect, mock, test } from 'bun:test'

mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: (handler) => handler }))
const { forwardStripeWebhook } = await import('./stripe-webhook.ts')
const token = 'a'.repeat(43)
let server
let received

beforeAll(() => {
  server = Bun.serve({
    port: 0,
    fetch: async (request) => {
      received = { path: new URL(request.url).pathname, signature: request.headers.get('stripe-signature'), cookie: request.headers.get('cookie'), authorization: request.headers.get('authorization'), bytes: new Uint8Array(await request.arrayBuffer()) }
      return new Response(null, { status: 204 })
    },
  })
  process.env.PRIVATE_UI_API_URL = server.url.origin
})
afterAll(() => server.stop())

describe('Stripe webhook forwarding', () => {
  test('passes the exact body and signature without browser credentials', async () => {
    const bytes = new TextEncoder().encode('{ "data": "ñ" }\n')
    const request = new Request('https://app.invalid/webhooks/stripe/' + token, { method: 'POST', headers: { 'Stripe-Signature': 't=1,v1=synthetic', Cookie: 'session=synthetic', Authorization: 'Bearer synthetic' }, body: bytes })
    const response = await forwardStripeWebhook(request, token)
    expect(response.status).toBe(204)
    expect(received.path).toBe('/webhooks/stripe/' + token)
    expect(received.signature).toBe('t=1,v1=synthetic')
    expect(received.cookie).toBeNull()
    expect(received.authorization).toBeNull()
    expect(received.bytes).toEqual(bytes)
  })

  test('rejects oversized bodies and malformed endpoint identifiers', async () => {
    const oversized = new Request('https://app.invalid/webhook', { method: 'POST', body: new Uint8Array((1 << 20) + 1) })
    expect((await forwardStripeWebhook(oversized, token)).status).toBe(413)
    const malformed = new Request('https://app.invalid/webhook', { method: 'POST', body: '{}' })
    expect((await forwardStripeWebhook(malformed, '../unsafe')).status).toBe(400)
  })
})

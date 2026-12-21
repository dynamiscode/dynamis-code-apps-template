import { afterAll, describe, expect, mock, test } from 'bun:test'

mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: handler => handler }))

let received = []
let upstreamStatus = 200
const origin = 'https://app.example'
const tokenA = 'a'.repeat(43)

process.env.PUBLIC_ORIGIN = origin
process.env.PRIVATE_UI_SERVICE_CREDENTIAL = 'service-credential'
process.env.PUBLIC_LIMIT_HMAC_SECRET = 'withdrawal-handler-secret'
process.env.PUBLIC_LIMIT_STORAGE = 'memory'
process.env.PUBLIC_LIMIT_PER_SOURCE_PER_MINUTE = '100'
process.env.PUBLIC_LIMIT_PER_TARGET_PER_MINUTE = '1'
process.env.PUBLIC_LIMIT_GLOBAL_PER_MINUTE = '1000'

const server = Bun.serve({
  port: 0,
  fetch: async request => {
    received.push({
      path: new URL(request.url).pathname,
      authorization: request.headers.get('authorization'),
      origin: request.headers.get('origin'),
      body: await request.json(),
    })
    return Response.json({ accepted: true }, { status: upstreamStatus })
  },
})
process.env.PRIVATE_UI_API_URL = server.url.origin

afterAll(() => server.stop())

const { handlePromotionalWithdrawal } = await import('./promotional-withdrawal.ts')

function withdrawalRequest(body, headers = {}) {
  return new Request(`${origin}/unsubscribe`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Origin: origin, ...headers },
    body: JSON.stringify(body),
  })
}

describe('promotional withdrawal BFF handler', () => {
  test('requires the exact origin and forwards the token only in the POST body', async () => {
    received = []
    expect((await handlePromotionalWithdrawal(withdrawalRequest({ token: tokenA }, { Origin: 'https://evil.example' }))).status).toBe(403)
    const noOrigin = new Request(`${origin}/unsubscribe`, { method: 'POST', body: JSON.stringify({ token: tokenA }) })
    expect((await handlePromotionalWithdrawal(noOrigin)).status).toBe(403)
    expect(received).toHaveLength(0)
    const response = await handlePromotionalWithdrawal(withdrawalRequest({ token: tokenA }))
    expect(response.status).toBe(200)
    expect(await response.json()).toEqual({ outcome: 'accepted' })
    expect(received).toHaveLength(1)
    expect(received[0]).toEqual({
      path: '/_internal/ui/v1/public/promotional-withdrawal',
      authorization: 'Bearer service-credential',
      origin,
      body: { token: tokenA },
    })
  })

  test('returns generic outcomes without echoing the token', async () => {
    const response = await handlePromotionalWithdrawal(withdrawalRequest({ token: 'b'.repeat(43) }))
    expect(response.status).toBe(200)
    expect(await response.text()).toBe('{"outcome":"accepted"}')
    expect(response.headers.get('referrer-policy')).toBe('no-referrer')
    expect(response.headers.get('cache-control')).toBe('private, no-store')
  })

  test('rejects malformed and oversized bodies without calling Go', async () => {
    received = []
    const malformed = new Request(`${origin}/unsubscribe`, { method: 'POST', headers: { Origin: origin }, body: '{' })
    expect((await handlePromotionalWithdrawal(malformed)).status).toBe(400)
    const oversized = new Request(`${origin}/unsubscribe`, { method: 'POST', headers: { Origin: origin }, body: JSON.stringify({ token: 'x'.repeat(5000) }) })
    expect((await handlePromotionalWithdrawal(oversized)).status).toBe(413)
    expect(received).toHaveLength(0)
  })

  test('fails closed when the private API is unavailable', async () => {
    const previous = upstreamStatus
    upstreamStatus = 503
    try {
      const response = await handlePromotionalWithdrawal(withdrawalRequest({ token: 'c'.repeat(43) }))
      expect(response.status).toBe(503)
      expect(await response.text()).toBe('{"outcome":"unavailable"}')
    } finally {
      upstreamStatus = previous
    }
  })

  test('enforces per-target limits with generic throttling', async () => {
    received = []
    const token = 'd'.repeat(43)
    expect((await handlePromotionalWithdrawal(withdrawalRequest({ token }))).status).toBe(200)
    const throttled = await handlePromotionalWithdrawal(withdrawalRequest({ token }))
    expect(throttled.status).toBe(429)
    expect(throttled.headers.get('retry-after')).toBeTruthy()
    expect(await throttled.text()).toBe('{"outcome":"throttled"}')
    expect(received).toHaveLength(1)
  })
})

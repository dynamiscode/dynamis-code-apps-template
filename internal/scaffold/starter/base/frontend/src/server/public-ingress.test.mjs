import { afterAll, beforeAll, describe, expect, test } from 'bun:test'
import { buildProxyHeaders, capabilityPageRoute, createPublicIngressHandler, peerSource, publicProxyRoute, proxyPublicRequest } from './public-ingress.ts'

let server
let received

beforeAll(() => {
  server = Bun.serve({
    port: 0,
    fetch: async (request) => {
      const bytes = new Uint8Array(await request.arrayBuffer())
      received = {
        method: request.method,
        path: new URL(request.url).pathname,
        search: new URL(request.url).search,
        headers: new Headers(request.headers),
        bytes,
      }
      if (new URL(request.url).pathname === '/api/v1/answer') return Response.json({ ok: true }, { headers: { 'X-Upstream': 'yes' } })
      return new Response('upstream', { status: 200, headers: { 'Content-Type': 'text/plain' } })
    },
  })
})

afterAll(() => server.stop())

function env(overrides = {}) {
  return {
    PUBLIC_LIMIT_HMAC_SECRET: `secret-${crypto.randomUUID()}`,
    PUBLIC_LIMIT_STORAGE: 'memory',
    PUBLIC_LIMIT_PER_SOURCE_PER_MINUTE: '100',
    PUBLIC_LIMIT_PER_TARGET_PER_MINUTE: '100',
    PUBLIC_LIMIT_GLOBAL_PER_MINUTE: '1000',
    PUBLIC_INGRESS_UPSTREAM_URL: server.url.origin,
    ...overrides,
  }
}

function requestWithSource(url, init = {}, remoteAddress = '203.0.113.10') {
  const request = new Request(url, init)
  Object.defineProperty(request, 'runtime', { value: { node: { req: { socket: { remoteAddress } } } } })
  return request
}

describe('public ingress routing', () => {
  test('proxies only intended public and machine routes', () => {
    for (const path of ['/api/v1/auth/login', '/api/v1/intake/abc', '/mcp', '/.well-known/oauth-authorization-server', '/oauth/token', '/oauth/register', '/oauth/revoke', '/webhooks/stripe/token', '/webhooks/resend/token']) {
      expect(publicProxyRoute(path)).not.toBeNull()
    }
    for (const path of ['/_internal/ui/v1/shell-context', '/workspaces/1/clients', '/unsubscribe', '/intake/token']) {
      expect(publicProxyRoute(path)).toBeNull()
    }
  })

  test('derives source from the peer socket and ignores forwarded headers', () => {
    const request = requestWithSource('https://app.example/api/v1/auth/login', {
      headers: { 'x-forwarded-for': '198.51.100.20', forwarded: 'for=198.51.100.20' },
    }, '::ffff:203.0.113.10')
    expect(peerSource(request)).toBe('203.0.113.10')
  })

  test('strips untrusted forwarding headers and cookies, preserves protocol headers, and skips private paths', async () => {
    const handler = createPublicIngressHandler({
      env: env(),
      next: async () => new Response('ssr', { status: 200 }),
    })
    const request = requestWithSource(`${server.url.origin}/api/v1/answer?x=1`, {
      method: 'POST',
      headers: {
        Authorization: 'Bearer machine-token',
        Origin: 'https://app.example',
        'Content-Type': 'application/json',
        'X-Forwarded-For': '198.51.100.20',
        'X-Forwarded-Host': 'evil.example',
        'X-Real-IP': '198.51.100.21',
        Forwarded: 'for=198.51.100.20',
        Cookie: 'session=browser-secret',
      },
      body: '{"hello":"ñ"}',
    })
    const response = await handler(request)
    expect(response.status).toBe(200)
    expect(await response.json()).toEqual({ ok: true })
    expect(response.headers.get('x-upstream')).toBe('yes')
    expect(received.path).toBe('/api/v1/answer')
    expect(received.search).toBe('?x=1')
    expect(received.method).toBe('POST')
    expect(new TextDecoder().decode(received.bytes)).toBe('{"hello":"ñ"}')
    expect(received.headers.get('authorization')).toBe('Bearer machine-token')
    expect(received.headers.get('origin')).toBe('https://app.example')
    expect(received.headers.get('content-type')).toBe('application/json')
    for (const name of ['x-forwarded-for', 'x-forwarded-host', 'x-real-ip', 'forwarded', 'cookie']) {
      expect(received.headers.get(name)).toBeNull()
    }

    const privateResponse = await handler(requestWithSource(`${server.url.origin}/_internal/ui/v1/shell-context`))
    expect(await privateResponse.text()).toBe('ssr')
  })

  test('Resend webhook forwarding drops browser credentials while preserving raw body and Svix headers', async () => {
    const request = requestWithSource(`${server.url.origin}/webhooks/resend/abc`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Svix-Id': 'msg_1',
        'Svix-Timestamp': '1700000000',
        'Svix-Signature': 'v1,signature',
        Origin: 'https://app.example',
        Authorization: 'Bearer browser-token',
        Cookie: 'session=browser-secret',
        'Content-Encoding': 'identity',
      },
      body: new Uint8Array([0, 1, 2, 255]),
    })
    const response = await proxyPublicRequest(request, { env: env() })
    expect(response.status).toBe(200)
    expect(received.path).toBe('/webhooks/resend/abc')
    expect(received.headers.get('svix-id')).toBe('msg_1')
    expect(received.headers.get('svix-timestamp')).toBe('1700000000')
    expect(received.headers.get('svix-signature')).toBe('v1,signature')
    expect(received.headers.get('content-type')).toBe('application/json')
    expect(received.headers.get('origin')).toBe('https://app.example')
    expect(received.headers.get('authorization')).toBeNull()
    expect(received.headers.get('cookie')).toBeNull()
    expect(received.bytes).toEqual(new Uint8Array([0, 1, 2, 255]))
    const headers = buildProxyHeaders(request, '/webhooks/resend/abc')
    expect(headers.get('svix-id')).toBe('msg_1')
    expect(headers.get('svix-timestamp')).toBe('1700000000')
    expect(headers.get('svix-signature')).toBe('v1,signature')
  })

  test('webhook forwarding drops browser credentials while preserving raw body, signature and origin', async () => {
    const request = requestWithSource(`${server.url.origin}/webhooks/stripe/abc`, {
      method: 'POST',
      headers: {
        'Stripe-Signature': 't=1,v1=signature',
        Origin: 'https://app.example',
        Authorization: 'Bearer browser-token',
        Cookie: 'session=browser-secret',
        'Content-Encoding': 'identity',
      },
      body: new Uint8Array([0, 1, 2, 255]),
    })
    const response = await proxyPublicRequest(request, { env: env() })
    expect(response.status).toBe(200)
    expect(received.headers.get('stripe-signature')).toBe('t=1,v1=signature')
    expect(received.headers.get('origin')).toBe('https://app.example')
    expect(received.headers.get('authorization')).toBeNull()
    expect(received.headers.get('cookie')).toBeNull()
    expect(received.bytes).toEqual(new Uint8Array([0, 1, 2, 255]))
    const headers = buildProxyHeaders(request, '/webhooks/stripe/abc')
    expect(headers.get('stripe-signature')).toBe('t=1,v1=signature')
  })

  test('enforces target ceilings generically and never calls upstream when throttled', async () => {
    let calls = 0
    const handler = createPublicIngressHandler({
      env: env({ PUBLIC_LIMIT_PER_TARGET_PER_MINUTE: '1' }),
      next: async () => new Response('ssr'),
      fetchImpl: async () => {
        calls += 1
        return new Response('ok')
      },
    })
    const url = 'https://app.example/api/v1/intake/same-token'
    const first = await handler(requestWithSource(url, {}, '203.0.113.1'))
    expect(first.status).toBe(200)
    const second = await handler(requestWithSource(url, {}, '203.0.113.2'))
    expect(second.status).toBe(429)
    expect(await second.text()).toBe('Too many requests.')
    expect(calls).toBe(1)
    const other = await handler(requestWithSource('https://app.example/api/v1/intake/other-token', {}, '203.0.113.3'))
    expect(other.status).toBe(200)
    expect(calls).toBe(2)
  })

  test('fails closed when shared limiter storage is unavailable', async () => {
    let calls = 0
    const handler = createPublicIngressHandler({
      env: env({ PUBLIC_LIMIT_STORAGE: 'database', PUBLIC_ORIGIN: 'https://app.example', PUBLIC_INGRESS_UPSTREAM_URL: 'https://private.example', PRIVATE_UI_SERVICE_CREDENTIAL: 'service' }),
      next: async () => new Response('ssr'),
      fetchImpl: async () => {
        calls += 1
        return new Response('ok')
      },
    })
    const response = await handler(requestWithSource('https://app.example/api/v1/answer'))
    expect(response.status).toBe(503)
    expect(await response.text()).toBe('Service unavailable.')
    expect(calls).toBe(0)
  })

  test('marks capability pages no-referrer and detects the fragment route without a token', async () => {
    let nextCalled = 0
    const handler = createPublicIngressHandler({
      env: env(),
      next: async () => {
        nextCalled += 1
        return new Response('page', { headers: { 'Content-Type': 'text/html' } })
      },
    })
    const response = await handler(requestWithSource('https://app.example/unsubscribe'))
    expect(response.status).toBe(200)
    expect(response.headers.get('referrer-policy')).toBe('no-referrer')
    expect(response.headers.get('cache-control')).toBe('private, no-store')
    expect(await response.text()).toBe('page')
    expect(nextCalled).toBe(1)
    expect(capabilityPageRoute(new Request('https://app.example/unsubscribe', { method: 'POST' }), '/unsubscribe')).toBeNull()
    expect(capabilityPageRoute(new Request('https://app.example/unsubscribe'), '/unsubscribe').target).toBe('fragment')
    expect(capabilityPageRoute(new Request('https://app.example/intake', { method: 'POST' }), '/intake')).toBeNull()
    expect(capabilityPageRoute(new Request('https://app.example/intake'), '/intake').target).toBe('fragment')
  })

  test('applies capability headers and keyed limits to fragment and legacy intake pages', async () => {
    let nextCalled = 0
    let limited
    const handler = createPublicIngressHandler({
      env: env({ PUBLIC_LIMIT_PER_TARGET_PER_MINUTE: '1' }),
      next: async (request) => {
        nextCalled += 1
        if (new URL(request.url).pathname === '/intake/legacy-token') limited = request
        return new Response('page', { headers: { 'Content-Type': 'text/html' } })
      },
    })
    const fragment = await handler(requestWithSource('https://app.example/intake#opaque-token'))
    expect(fragment.status).toBe(200)
    expect(fragment.headers.get('referrer-policy')).toBe('no-referrer')
    expect(fragment.headers.get('cache-control')).toBe('private, no-store')
    expect(limited).toBeUndefined()
    const throttled = await handler(requestWithSource('https://app.example/intake#another-token', {}, '203.0.113.11'))
    expect(throttled.status).toBe(429)
    expect(nextCalled).toBe(1)

    const legacyHandler = createPublicIngressHandler({
      env: env(),
      next: async () => new Response('legacy', { headers: { 'Content-Type': 'text/html' } }),
    })
    const legacy = await legacyHandler(requestWithSource('https://app.example/intake/legacy-token'))
    expect(legacy.headers.get('referrer-policy')).toBe('no-referrer')
    expect(legacy.headers.get('cache-control')).toBe('private, no-store')
  })
})

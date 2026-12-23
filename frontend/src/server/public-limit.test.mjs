import { describe, expect, test } from 'bun:test'
import {
  DatabasePublicLimitStore,
  MemoryPublicLimitStore,
  createPublicLimiter,
  createPublicLimiter as createLimiter,
  publicLimitKeys,
  readPublicLimitConfig,
} from './public-limit.ts'

const baseConfig = {
  secret: 'dedicated-test-hmac-secret',
  storage: 'memory',
  perSource: 10,
  perTarget: 2,
  global: 100,
  windowSeconds: 60,
  upstreamBase: 'https://private.example',
  credential: 'service-secret',
  publicOrigin: 'https://app.example',
}

describe('public limit configuration and keying', () => {
  test('generates a stable process secret for memory storage and requires one for database storage', () => {
    const first = readPublicLimitConfig({})
    expect(first.secret).not.toBe('')
    expect(readPublicLimitConfig({ PUBLIC_LIMIT_HMAC_SECRET: '  ' }).secret).toBe(first.secret)
    expect(readPublicLimitConfig({}).secret).toBe(first.secret)
    expect(readPublicLimitConfig({ PUBLIC_LIMIT_HMAC_SECRET: 'secret', PUBLIC_LIMIT_STORAGE: 'memory' }).perSource).toBe(60)
    expect(readPublicLimitConfig({ PUBLIC_LIMIT_HMAC_SECRET: 'secret', PUBLIC_LIMIT_STORAGE: 'memory' }).secret).toBe('secret')
    expect(() => readPublicLimitConfig({
      PUBLIC_LIMIT_STORAGE: 'database',
      PRIVATE_UI_SERVICE_CREDENTIAL: 'service',
      PUBLIC_ORIGIN: 'https://app.example',
      PUBLIC_INGRESS_UPSTREAM_URL: 'https://private.example',
    })).toThrow('PUBLIC_LIMIT_HMAC_SECRET is required when PUBLIC_LIMIT_STORAGE=database')
  })

  test('keys are keyed hashes that never contain raw source or target values', () => {
    const keys = publicLimitKeys('secret', '203.0.113.7', 'withdrawal', 'opaque-token-value')
    expect(keys).toHaveLength(3)
    const joined = keys.map(bucket => bucket.key).join(' ')
    for (const raw of ['203.0.113.7', 'opaque-token-value', 'withdrawal']) expect(joined).not.toContain(raw)
    expect(publicLimitKeys('other-secret', '203.0.113.7', 'withdrawal', 'opaque-token-value')[0].key).not.toBe(keys[0].key)
  })

  test('bounds memory and fails closed when the bounded store is full', async () => {
    const store = new MemoryPublicLimitStore(1)
    expect((await store.consume([{ key: 'a', limit: 5, windowSeconds: 60 }], 1000)).allowed).toBe(true)
    expect((await store.consume([{ key: 'b', limit: 5, windowSeconds: 60 }], 1000)).allowed).toBe(false)
    expect((await store.consume([{ key: 'a', limit: 5, windowSeconds: 60 }], 61_000)).allowed).toBe(true)
  })
})

describe('public limiter ceilings', () => {
  test('enforces per-source, per-target and global ceilings atomically', async () => {
    const now = 1_800_000_000_000
    const limiter = createLimiter(baseConfig, { store: new MemoryPublicLimitStore(), now: () => now })
    expect((await limiter.consume({ source: 'source-a', route: 'withdrawal', target: 'token-a' })).allowed).toBe(true)
    expect((await limiter.consume({ source: 'source-a', route: 'withdrawal', target: 'token-a' })).allowed).toBe(true)
    const perTarget = await limiter.consume({ source: 'source-b', route: 'withdrawal', target: 'token-a' })
    expect(perTarget.allowed).toBe(false)
    expect(perTarget.retryAfterSeconds).toBeGreaterThanOrEqual(1)
    expect((await limiter.consume({ source: 'source-c', route: 'withdrawal', target: 'token-b' })).allowed).toBe(true)
    const globalConfig = { ...baseConfig, perSource: 100, perTarget: 100, global: 2 }
    const globalLimiter = createPublicLimiter(globalConfig, { store: new MemoryPublicLimitStore(), now: () => now })
    expect((await globalLimiter.consume({ source: 'a', route: 'x', target: '1' })).allowed).toBe(true)
    expect((await globalLimiter.consume({ source: 'b', route: 'x', target: '2' })).allowed).toBe(true)
    expect((await globalLimiter.consume({ source: 'c', route: 'x', target: '3' })).allowed).toBe(false)
  })

  test('fails closed when the shared limiter store is unavailable', async () => {
    const limiter = createLimiter(baseConfig, {
      store: { consume: async () => { throw new Error('database down') } },
    })
    const result = await limiter.consume({ source: 'a', route: 'r', target: 't' })
    expect(result.allowed).toBe(false)
  })
})

describe('database-backed public limit store', () => {
  test('posts keyed buckets with service auth and exact origin, and fails closed on storage errors', async () => {
    let seen
    const store = new DatabasePublicLimitStore({
      baseURL: 'https://private.example',
      credential: 'service-secret',
      origin: 'https://app.example',
      fetchImpl: async (url, init) => {
        seen = { url: String(url), headers: new Headers(init.headers), body: JSON.parse(String(init.body)) }
        return Response.json({ allowed: true })
      },
    })
    expect(await store.consume([{ key: 'hashed', limit: 4, windowSeconds: 60 }], 1000)).toEqual({ allowed: true })
    expect(seen.url).toBe('https://private.example/_internal/ui/v1/public/limits/consume')
    expect(seen.headers.get('authorization')).toBe('Bearer service-secret')
    expect(seen.headers.get('origin')).toBe('https://app.example')
    expect(seen.body).toEqual({ buckets: [{ key: 'hashed', limit: 4, windowSeconds: 60 }] })

    const throttled = new DatabasePublicLimitStore({
      baseURL: 'https://private.example',
      credential: 'service-secret',
      origin: 'https://app.example',
      fetchImpl: async () => Response.json({ allowed: false, retryAfterSeconds: 7 }, { status: 429, headers: { 'Retry-After': '7' } }),
    })
    expect(await throttled.consume([{ key: 'hashed', limit: 4, windowSeconds: 60 }])).toEqual({ allowed: false, retryAfterSeconds: 7 })

    const unavailable = new DatabasePublicLimitStore({
      baseURL: 'https://private.example',
      credential: 'service-secret',
      origin: 'https://app.example',
      fetchImpl: async () => new Response('down', { status: 503 }),
    })
    await expect(unavailable.consume([{ key: 'hashed', limit: 4, windowSeconds: 60 }])).rejects.toThrow('Public limit storage is unavailable')
  })
})

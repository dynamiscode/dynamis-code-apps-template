import { AsyncLocalStorage } from 'node:async_hooks'
import { createHash, createHmac, randomBytes } from 'node:crypto'

export type PublicLimitStorage = 'memory' | 'database'

export type PublicLimitConfig = {
  secret: string
  storage: PublicLimitStorage
  perSource: number
  perTarget: number
  global: number
  windowSeconds: number
  upstreamBase: string
  credential: string
  publicOrigin: string
}

export type PublicLimitBucket = {
  key: string
  limit: number
  windowSeconds: number
}

export type PublicLimitStoreResult = {
  allowed: boolean
  retryAfterSeconds?: number
}

export interface PublicLimitStore {
  consume(buckets: PublicLimitBucket[], nowMs?: number): Promise<PublicLimitStoreResult>
}

export type PublicLimitConsumeResult = {
  allowed: boolean
  retryAfterSeconds?: number
  failClosed?: boolean
}

type Env = Record<string, string | undefined>

export const PUBLIC_LIMIT_WINDOW_SECONDS = 60

function trimmed(value: string | undefined): string {
  return (value ?? '').trim()
}

function positiveInteger(env: Env, name: string, fallback: number): number {
  const raw = trimmed(env[name])
  if (!raw) return fallback
  if (!/^[0-9]+$/.test(raw)) throw new Error(`${name} must be a positive integer`)
  const value = Number(raw)
  if (!Number.isSafeInteger(value) || value < 1) throw new Error(`${name} must be a positive integer`)
  return value
}

export function publicUpstreamBase(env: Env = process.env): string {
  return trimmed(env.PUBLIC_INGRESS_UPSTREAM_URL ?? env.PRIVATE_UI_API_URL ?? env.GO_UI_API_URL)
}

export function publicServiceCredential(env: Env = process.env): string {
  return trimmed(env.PRIVATE_UI_SERVICE_CREDENTIAL ?? env.GO_UI_SERVICE_TOKEN)
}

let generatedPublicLimitSecret: string | undefined

function processPublicLimitSecret(): string {
  generatedPublicLimitSecret ??= randomBytes(32).toString('base64url')
  return generatedPublicLimitSecret
}

export function readPublicLimitConfig(env: Env = process.env): PublicLimitConfig {
  const storage = trimmed(env.PUBLIC_LIMIT_STORAGE) || 'memory'
  if (storage !== 'memory' && storage !== 'database') {
    throw new Error('PUBLIC_LIMIT_STORAGE must be memory or database')
  }
  const configuredSecret = trimmed(env.PUBLIC_LIMIT_HMAC_SECRET)
  if (!configuredSecret && storage === 'database') {
    throw new Error('PUBLIC_LIMIT_HMAC_SECRET is required when PUBLIC_LIMIT_STORAGE=database')
  }
  const secret = configuredSecret || processPublicLimitSecret()
  const config: PublicLimitConfig = {
    secret,
    storage,
    perSource: positiveInteger(env, 'PUBLIC_LIMIT_PER_SOURCE_PER_MINUTE', 60),
    perTarget: positiveInteger(env, 'PUBLIC_LIMIT_PER_TARGET_PER_MINUTE', 20),
    global: positiveInteger(env, 'PUBLIC_LIMIT_GLOBAL_PER_MINUTE', 600),
    windowSeconds: PUBLIC_LIMIT_WINDOW_SECONDS,
    upstreamBase: publicUpstreamBase(env),
    credential: publicServiceCredential(env),
    publicOrigin: trimmed(env.PUBLIC_ORIGIN),
  }
  if (config.storage === 'database' && (!config.upstreamBase || !config.credential || !config.publicOrigin)) {
    throw new Error('Database public limits require upstream, service credential, and PUBLIC_ORIGIN configuration')
  }
  return config
}

export function publicLimitKeys(secret: string, source: string, route: string, target: string): PublicLimitBucket[] {
  const key = (prefix: string, value: string) => createHmac('sha256', secret).update(prefix).update('\0').update(value).digest('base64url')
  return [
    { key: key('public-limit:v1:source', source), limit: 0, windowSeconds: PUBLIC_LIMIT_WINDOW_SECONDS },
    { key: key('public-limit:v1:target', `${route}\0${target}`), limit: 0, windowSeconds: PUBLIC_LIMIT_WINDOW_SECONDS },
    { key: key('public-limit:v1:global', 'all'), limit: 0, windowSeconds: PUBLIC_LIMIT_WINDOW_SECONDS },
  ]
}

function signatureFor(config: PublicLimitConfig): string {
  return createHash('sha256')
    .update([config.secret, config.storage, config.perSource, config.perTarget, config.global, config.upstreamBase, config.credential, config.publicOrigin].join('\0'))
    .digest('hex')
}

export class MemoryPublicLimitStore implements PublicLimitStore {
  private readonly entries = new Map<string, { start: number; count: number; expiresAt: number }>()
  private readonly maxEntries: number

  constructor(maxEntries = 10_000) {
    this.maxEntries = maxEntries
  }

  async consume(buckets: PublicLimitBucket[], nowMs = Date.now()): Promise<PublicLimitStoreResult> {
    const sorted = [...buckets].sort((left, right) => left.key.localeCompare(right.key))
    const pending = new Map<string, { start: number; count: number; expiresAt: number }>()
    let retryAfter = 0
    let newKeys = 0
    for (const bucket of sorted) {
      const windowMs = bucket.windowSeconds * 1000
      const start = Math.floor(nowMs / windowMs) * windowMs
      const expiresAt = start + windowMs
      const current = pending.get(bucket.key) ?? this.entries.get(bucket.key)
      const sameWindow = current !== undefined && current.start === start
      const count = sameWindow ? current.count : 0
      if (count + 1 > bucket.limit) {
        const retry = Math.max(1, Math.ceil((expiresAt - nowMs) / 1000))
        retryAfter = Math.max(retryAfter, retry)
        continue
      }
      if (current === undefined || !sameWindow) newKeys += 1
      pending.set(bucket.key, { start, count: count + 1, expiresAt })
    }
    if (retryAfter > 0) return { allowed: false, retryAfterSeconds: retryAfter }
    if (this.entries.size + newKeys > this.maxEntries) {
      for (const [key, entry] of this.entries) {
        if (entry.expiresAt <= nowMs) this.entries.delete(key)
      }
      const remainingNew = [...pending.keys()].filter((key) => !this.entries.has(key)).length
      if (this.entries.size + remainingNew > this.maxEntries) {
        return { allowed: false, retryAfterSeconds: 1 }
      }
    }
    for (const [key, entry] of pending) this.entries.set(key, entry)
    return { allowed: true }
  }
}

export type DatabaseLimitStoreOptions = {
  baseURL: string
  credential: string
  origin: string
  fetchImpl?: typeof fetch
  timeoutMs?: number
}

export class DatabasePublicLimitStore implements PublicLimitStore {
  private readonly options: DatabaseLimitStoreOptions

  constructor(options: DatabaseLimitStoreOptions) {
    this.options = options
  }

  async consume(buckets: PublicLimitBucket[]): Promise<PublicLimitStoreResult> {
    const fetchImpl = this.options.fetchImpl ?? fetch
    const base = new URL(this.options.baseURL)
    const target = new URL('/_internal/ui/v1/public/limits/consume', base)
    if (target.origin !== base.origin) throw new Error('Public limit service path escaped configured origin')
    const response = await fetchImpl(target, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${this.options.credential}`,
        Origin: this.options.origin,
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      body: JSON.stringify({ buckets }),
      redirect: 'manual',
      cache: 'no-store',
      signal: AbortSignal.timeout(this.options.timeoutMs ?? 2000),
    })
    if (response.status === 200) {
      const body = (await response.json().catch(() => null)) as { allowed?: unknown } | null
      if (body?.allowed === true) return { allowed: true }
      throw new Error('Public limit service returned an invalid response')
    }
    if (response.status === 429) {
      const header = Number(response.headers.get('retry-after'))
      let retry = Number.isFinite(header) && header >= 1 ? Math.floor(header) : 1
      const body = (await response.json().catch(() => null)) as { retryAfterSeconds?: unknown } | null
      if (typeof body?.retryAfterSeconds === 'number' && Number.isFinite(body.retryAfterSeconds) && body.retryAfterSeconds >= 1) {
        retry = Math.max(retry, Math.ceil(body.retryAfterSeconds))
      }
      return { allowed: false, retryAfterSeconds: retry }
    }
    throw new Error('Public limit storage is unavailable')
  }
}

export type PublicLimiter = {
  config: PublicLimitConfig
  consume(input: { source: string; route: string; target?: string }): Promise<PublicLimitConsumeResult>
}

export function createPublicLimiter(
  config: PublicLimitConfig,
  options: { store?: PublicLimitStore; now?: () => number } = {},
): PublicLimiter {
  const store: PublicLimitStore =
    options.store ??
    (config.storage === 'database'
      ? new DatabasePublicLimitStore({ baseURL: config.upstreamBase, credential: config.credential, origin: config.publicOrigin })
      : new MemoryPublicLimitStore())
  const now = options.now ?? Date.now
  return {
    config,
    async consume(input) {
      const target = input.target && input.target.length > 0 ? input.target : input.route
      const keys = publicLimitKeys(config.secret, input.source, input.route, target)
      const buckets = keys.map((bucket, index) => ({
        ...bucket,
        limit: index === 0 ? config.perSource : index === 1 ? config.perTarget : config.global,
      }))
      try {
        const result = await store.consume(buckets, now())
        return result.allowed
          ? { allowed: true }
          : { allowed: false, retryAfterSeconds: Math.max(1, result.retryAfterSeconds ?? 1) }
      } catch {
        return { allowed: false, retryAfterSeconds: 1, failClosed: true }
      }
    },
  }
}

type PublicRequestContext = {
  source: string
  consumed: Set<string>
}

const requestContext = new AsyncLocalStorage<PublicRequestContext>()

export function runWithPublicRequest<T>(source: string, fn: () => T | Promise<T>): T | Promise<T> {
  return requestContext.run({ source, consumed: new Set() }, fn)
}

export function currentPublicSource(): string | undefined {
  return requestContext.getStore()?.source
}

let cachedLimiter: { signature: string; limiter: PublicLimiter } | undefined

function defaultLimiter(env?: Env): PublicLimiter {
  const config = readPublicLimitConfig(env)
  const signature = signatureFor(config)
  if (!cachedLimiter || cachedLimiter.signature !== signature) {
    cachedLimiter = { signature, limiter: createPublicLimiter(config) }
  }
  return cachedLimiter.limiter
}

export function initializePublicLimits(env: Env = process.env): void {
  const config = readPublicLimitConfig(env)
  const signature = signatureFor(config)
  if (!cachedLimiter || cachedLimiter.signature !== signature) {
    cachedLimiter = { signature, limiter: createPublicLimiter(config) }
  }
}

export async function consumePublicLimit(input: {
  route: string
  target?: string
  source?: string
  env?: Env
}): Promise<PublicLimitConsumeResult> {
  const context = requestContext.getStore()
  const source = input.source ?? context?.source ?? 'unknown'
  const target = input.target ?? input.route
  const dedupeKey = `${input.route}\0${target}`
  if (context?.consumed.has(dedupeKey)) return { allowed: true }
  context?.consumed.add(dedupeKey)
  try {
    return await defaultLimiter(input.env).consume({ source, route: input.route, target })
  } catch {
    return { allowed: false, retryAfterSeconds: 1, failClosed: true }
  }
}

export function publicLimitResponse(result: PublicLimitConsumeResult): Response | null {
  if (result.allowed) return null
  const retry = String(Math.max(1, result.retryAfterSeconds ?? 1))
  if (result.failClosed) {
    return new Response('Service unavailable.', {
      status: 503,
      headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store', 'Retry-After': retry, 'Referrer-Policy': 'no-referrer' },
    })
  }
  return new Response('Too many requests.', {
    status: 429,
    headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store', 'Retry-After': retry, 'Referrer-Policy': 'no-referrer' },
  })
}

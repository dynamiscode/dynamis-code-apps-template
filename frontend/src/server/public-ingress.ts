import { publicUpstreamBase } from './public-limit'
import { consumePublicLimit, publicLimitResponse, runWithPublicRequest, type PublicLimitConsumeResult } from './public-limit'

const WEBHOOK_MAX_BODY_BYTES = 1 << 20

type Env = Record<string, string | undefined>

type NodeRequestLike = Request & {
  ip?: string
  runtime?: { node?: { req?: { socket?: { remoteAddress?: string } } } }
}

const HOP_BY_HOP = new Set([
  'connection',
  'keep-alive',
  'proxy-authenticate',
  'proxy-authorization',
  'te',
  'trailer',
  'transfer-encoding',
  'upgrade',
])

const UNTRUSTED_FORWARDING = new Set([
  'forwarded',
  'x-forwarded-for',
  'x-forwarded-host',
  'x-forwarded-proto',
  'x-forwarded-port',
  'x-forwarded-prefix',
  'x-forwarded-server',
  'x-real-ip',
  'x-client-ip',
  'x-cluster-client-ip',
  'x-original-forwarded-for',
  'x-original-host',
  'x-original-url',
  'x-rewrite-url',
  'x-remote-ip',
  'x-remote-addr',
  'x-proxyuser-ip',
  'x-http-method-override',
  'true-client-ip',
  'cf-connecting-ip',
  'fastly-client-ip',
  'fly-client-ip',
  'via',
])

function normalizeSource(raw: string | undefined): string {
  const value = (raw ?? '').trim()
  if (!value) return 'unknown'
  const normalized = value.toLowerCase().startsWith('::ffff:') ? value.slice(7) : value
  return normalized.slice(0, 128)
}

export function peerSource(request: Request): string {
  const requestLike = request as NodeRequestLike
  return normalizeSource(requestLike.runtime?.node?.req?.socket?.remoteAddress ?? requestLike.ip)
}

function decodedSegment(pathname: string, index: number): string {
  const segment = pathname.split('/').filter(Boolean)[index] ?? ''
  try {
    return decodeURIComponent(segment)
  } catch {
    return segment
  }
}

export type PublicRouteScope = {
  route: string
  target: string
}

export function publicProxyRoute(pathname: string): PublicRouteScope | null {
  if (pathname === '/api/v1' || pathname.startsWith('/api/v1/')) {
    if (pathname.startsWith('/api/v1/intake/')) {
      return { route: 'api:intake', target: decodedSegment(pathname, 3) }
    }
    const parts = pathname.split('/').filter(Boolean)
    if (parts[1] === 'api' && parts[2] === 'v1' && parts[3] === 'workspaces' && parts[4]) {
      return { route: 'api', target: `workspace:${parts[4]}` }
    }
    return { route: 'api', target: parts.slice(2, 5).join('/') || 'root' }
  }
  if (pathname === '/mcp') return { route: 'mcp', target: 'mcp' }
  if (pathname === '/oauth/token' || pathname === '/oauth/register' || pathname === '/oauth/revoke') {
    return { route: 'oauth', target: pathname }
  }
  if (pathname.startsWith('/.well-known/')) return { route: 'well-known', target: pathname }
  if (pathname.startsWith('/webhooks/')) {
    const parts = pathname.split('/').filter(Boolean)
    return { route: 'webhook', target: parts[parts.length - 1] ?? 'webhook' }
  }
  return null
}

export function capabilityPageRoute(request: Request, pathname: string): PublicRouteScope | null {
  if (request.method !== 'GET' && request.method !== 'HEAD') return null
  if (pathname === '/unsubscribe') return { route: 'unsubscribe-page', target: 'fragment' }
  if (pathname.startsWith('/unsubscribe/')) return { route: 'unsubscribe-page', target: decodedSegment(pathname, 1) }
  if (pathname === '/intake') return { route: 'intake-page', target: 'fragment' }
  if (pathname.startsWith('/intake/')) return { route: 'intake-page', target: decodedSegment(pathname, 1) }
  if (pathname.startsWith('/verify-client-email/')) {
    return { route: 'verify-client-email-page', target: decodedSegment(pathname, 1) }
  }
  return null
}

export function buildProxyHeaders(request: Request, pathname: string): Headers {
  const headers = new Headers()
  const webhook = pathname.startsWith('/webhooks/')
  for (const [name, value] of request.headers) {
    const lower = name.toLowerCase()
    if (HOP_BY_HOP.has(lower) || UNTRUSTED_FORWARDING.has(lower)) continue
    if (lower === 'host' || lower === 'content-length' || lower === 'accept-encoding' || lower === 'cookie') continue
    if (webhook && (lower === 'authorization' || lower === 'x-csrf-token')) continue
    headers.append(name, value)
  }
  return headers
}

function unavailable(): Response {
  return new Response('Service unavailable.', {
    status: 503,
    headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store', 'Referrer-Policy': 'no-referrer' },
  })
}

export async function proxyPublicRequest(
  request: Request,
  options: { env?: Env; fetchImpl?: typeof fetch } = {},
): Promise<Response> {
  const base = publicUpstreamBase(options.env ?? process.env)
  if (!base) return unavailable()
  let target: URL
  try {
    const upstream = new URL(base)
    const incoming = new URL(request.url)
    target = new URL(`${incoming.pathname}${incoming.search}`, upstream.origin)
    if (target.origin !== upstream.origin) return unavailable()
  } catch {
    return unavailable()
  }
  const method = request.method.toUpperCase()
  const pathname = new URL(request.url).pathname
  const init: RequestInit & { duplex?: 'half' } = {
    method,
    headers: buildProxyHeaders(request, pathname),
    redirect: 'manual',
    cache: 'no-store',
    signal: request.signal,
  }
  if (method !== 'GET' && method !== 'HEAD' && request.body !== null) {
    if (pathname.startsWith('/webhooks/')) {
      const tooLarge = () => new Response('Payload too large.', { status: 413, headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store' } })
      const declared = request.headers.get('content-length')
      if (declared && Number(declared) > WEBHOOK_MAX_BODY_BYTES) return tooLarge()
      const chunks: Uint8Array[] = []
      let size = 0
      const reader = request.body.getReader()
      try {
        while (true) {
          const { done, value } = await reader.read()
          if (done) break
          size += value.byteLength
          if (size > WEBHOOK_MAX_BODY_BYTES) {
            await reader.cancel()
            return tooLarge()
          }
          chunks.push(value)
        }
      } catch {
        return new Response('Invalid request.', { status: 400, headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store' } })
      } finally {
        reader.releaseLock()
      }
      const body = new Uint8Array(size)
      let offset = 0
      for (const chunk of chunks) {
        body.set(chunk, offset)
        offset += chunk.byteLength
      }
      init.body = body
    } else {
      init.body = request.body
      init.duplex = 'half'
    }
  }
  try {
    const fetchImpl = options.fetchImpl ?? fetch
    const response = await fetchImpl(target, init)
    const headers = new Headers()
    for (const [name, value] of response.headers) {
      const lower = name.toLowerCase()
      if (HOP_BY_HOP.has(lower) || lower === 'content-length' || lower === 'content-encoding') continue
      headers.append(name, value)
    }
    return new Response(response.body, { status: response.status, statusText: response.statusText, headers })
  } catch {
    return unavailable()
  }
}

function withCapabilityHeaders(response: Response, pathname: string): Response {
  const headers = new Headers(response.headers)
  headers.set('Referrer-Policy', 'no-referrer')
  if (pathname === '/unsubscribe' || pathname.startsWith('/unsubscribe/') || pathname === '/intake' || pathname.startsWith('/intake/')) headers.set('Cache-Control', 'private, no-store')
  return new Response(response.body, { status: response.status, statusText: response.statusText, headers })
}

export function createPublicIngressHandler(options: {
  next: (request: Request) => Response | Promise<Response>
  env?: Env
  fetchImpl?: typeof fetch
}) {
  const env = options.env ?? process.env
  return async function handlePublicIngress(request: Request): Promise<Response> {
    const source = peerSource(request)
    return runWithPublicRequest(source, async () => {
      const pathname = new URL(request.url).pathname
      const proxy = publicProxyRoute(pathname)
      if (proxy) {
        const result: PublicLimitConsumeResult = await consumePublicLimit({ source, route: proxy.route, target: proxy.target, env })
        const blocked = publicLimitResponse(result)
        if (blocked) return blocked
        return proxyPublicRequest(request, { env, fetchImpl: options.fetchImpl })
      }
      const capability = capabilityPageRoute(request, pathname)
      if (capability) {
        const result = await consumePublicLimit({ source, route: capability.route, target: capability.target, env })
        const blocked = publicLimitResponse(result)
        if (blocked) return blocked
        const response = await options.next(request)
        return withCapabilityHeaders(response, pathname)
      }
      return options.next(request)
    })
  }
}

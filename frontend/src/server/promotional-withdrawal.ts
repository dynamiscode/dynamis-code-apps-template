import { createServerOnlyFn } from '@tanstack/react-start'
import { readProblem, privateUIFetch, publicOrigin } from './private-ui'
import { consumePublicLimit } from './public-limit'

const maxBodyBytes = 4096

function jsonResponse(body: unknown, status: number, extraHeaders: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Cache-Control': 'private, no-store',
      'Content-Type': 'application/json; charset=utf-8',
      'Referrer-Policy': 'no-referrer',
      'X-Content-Type-Options': 'nosniff',
      ...extraHeaders,
    },
  })
}

async function readToken(request: Request): Promise<{ token: string } | { invalid: true } | { tooLarge: true }> {
  const reader = request.body?.getReader()
  if (!reader) return { invalid: true }
  const chunks: Uint8Array[] = []
  let size = 0
  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      size += value.byteLength
      if (size > maxBodyBytes) {
        await reader.cancel()
        return { tooLarge: true }
      }
      chunks.push(value)
    }
  } catch {
    return { invalid: true }
  } finally {
    reader.releaseLock()
  }
  const bytes = new Uint8Array(size)
  let offset = 0
  for (const chunk of chunks) {
    bytes.set(chunk, offset)
    offset += chunk.byteLength
  }
  try {
    const parsed = JSON.parse(new TextDecoder().decode(bytes)) as { token?: unknown }
    if (typeof parsed?.token !== 'string') return { invalid: true }
    return { token: parsed.token }
  } catch {
    return { invalid: true }
  }
}

export const handlePromotionalWithdrawal = createServerOnlyFn(async (request: Request): Promise<Response> => {
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return jsonResponse({ outcome: 'unavailable' }, 403)
  const parsed = await readToken(request)
  if ('tooLarge' in parsed) return jsonResponse({ outcome: 'unavailable' }, 413)
  if ('invalid' in parsed) return jsonResponse({ outcome: 'unavailable' }, 400)
  const target = parsed.token.length > 0 && parsed.token.length <= 256 ? parsed.token : 'invalid'
  const limit = await consumePublicLimit({ route: 'promotional-withdrawal', target })
  if (!limit.allowed) {
    return jsonResponse({ outcome: 'throttled' }, limit.failClosed ? 503 : 429, {
      'Retry-After': String(Math.max(1, limit.retryAfterSeconds ?? 1)),
    })
  }
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/public/promotional-withdrawal',
    method: 'POST',
    unauthenticated: true,
    origin: publicOrigin,
    requestId: request.headers.get('x-request-id') ?? undefined,
    body: JSON.stringify({ token: parsed.token }),
  }).catch(() => undefined)
  if (!response?.ok) {
    if (response) await readProblem(response).catch(() => undefined)
    return jsonResponse({ outcome: 'unavailable' }, 503)
  }
  return jsonResponse({ outcome: 'accepted' }, 200)
})

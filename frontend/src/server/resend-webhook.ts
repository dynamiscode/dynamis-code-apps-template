import { createServerOnlyFn } from '@tanstack/react-start'

const maxBodyBytes = 1 << 20

export const forwardResendWebhook = createServerOnlyFn(async (request: Request, endpointToken: string): Promise<Response> => {
  const unavailable = () => new Response(null, { status: 503, headers: { 'Cache-Control': 'no-store' } })
  if (!/^[A-Za-z0-9_-]{43}$/.test(endpointToken)) return new Response(null, { status: 400 })
  const baseURL = process.env.PRIVATE_UI_API_URL ?? process.env.GO_UI_API_URL
  if (!baseURL) return unavailable()
  const declaredLength = request.headers.get('content-length')
  if (declaredLength && Number(declaredLength) > maxBodyBytes) return new Response(null, { status: 413, headers: { 'Cache-Control': 'no-store' } })
  const chunks: Uint8Array[] = []
  let size = 0
  if (request.body) {
    const reader = request.body.getReader()
    try {
      while (true) {
        const { done, value } = await reader.read()
        if (done) break
        size += value.byteLength
        if (size > maxBodyBytes) {
          await reader.cancel()
          return new Response(null, { status: 413 })
        }
        chunks.push(value)
      }
    } catch {
      return new Response(null, { status: 400 })
    } finally {
      reader.releaseLock()
    }
  }
  const body = new Uint8Array(size)
  let offset = 0
  for (const chunk of chunks) {
    body.set(chunk, offset)
    offset += chunk.byteLength
  }
  try {
    const response = await fetch(new URL(`/webhooks/resend/${endpointToken}`, baseURL), {
      method: 'POST',
      headers: {
        'Content-Type': request.headers.get('Content-Type') ?? 'application/json',
        'Svix-Id': request.headers.get('Svix-Id') ?? '',
        'Svix-Timestamp': request.headers.get('Svix-Timestamp') ?? '',
        'Svix-Signature': request.headers.get('Svix-Signature') ?? '',
      },
      body,
      redirect: 'manual',
      signal: AbortSignal.timeout(10000),
    })
    return new Response(null, { status: response.status, headers: { 'Cache-Control': 'no-store' } })
  } catch {
    return unavailable()
  }
})

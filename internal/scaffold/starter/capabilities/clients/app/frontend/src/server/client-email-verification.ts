import { createServerOnlyFn } from '@tanstack/react-start'
import { privateUIFetch, publicOrigin } from './private-ui'
import { consumePublicLimit } from './public-limit'

export const completeClientEmailVerification = createServerOnlyFn(async (request: Request, workspaceId: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Referrer-Policy': 'no-referrer' }
  const page = (message: string, status: number) => new Response(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Email verification</title></head><body><main><h1>Email verification</h1><p>${message}</p></main></body></html>`, { status, headers })
  const origin = request.headers.get('origin')
  if (!publicOrigin || (origin !== null && origin !== publicOrigin)) return page('This request is not available.', 403)
  const limit = await consumePublicLimit({ route: 'verify-client-email', target: workspaceId })
  if (!limit.allowed) return page('Too many requests. Please try again later.', limit.failClosed ? 503 : 429)
  let data: FormData
  try { data = await request.formData() } catch { return page('The code could not be verified. Request another code and try again.', 422) }
  const code = data.get('code')
  if (typeof code !== 'string') return page('The code could not be verified. Request another code and try again.', 422)
  const response = await privateUIFetch({
    path: `/_internal/ui/v1/public/client-email-verification/${encodeURIComponent(workspaceId)}`,
    method: 'POST', unauthenticated: true, origin: origin ?? publicOrigin,
    body: JSON.stringify({ code }),
  }).catch(() => undefined)
  if (response?.ok) return page('Your email address was verified.', 200)
  return page('The code could not be verified. Request another code and try again.', 422)
})

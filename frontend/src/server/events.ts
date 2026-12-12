import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { clearSessionOn401, privateUIFetch, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export const proxyEvents = createServerOnlyFn(async (request: Request, path: string): Promise<Response> => {
  // Direct privateUIFetch (not fetchAuthed): SSE stream proxy forwards lastEventId + request signal; fetchAuthed has no lastEventId field.
  const response = await privateUIFetch({
    path: `${path}${new URL(request.url).search}`,
    method: 'GET',
    session: getCookies()[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
    lastEventId: request.headers.get('last-event-id') ?? undefined,
    signal: request.signal,
  })
  clearSessionOn401(response, clearSessionCookies)
  const headers = new Headers({ 'Cache-Control': 'private, no-store' })
  for (const name of ['Content-Type', 'Retry-After', 'X-Accel-Buffering']) {
    const value = response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(response.body, { status: response.status, headers })
})

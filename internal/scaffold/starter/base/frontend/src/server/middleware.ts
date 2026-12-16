import { createMiddleware } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { csrfCookieName, sessionCookieName } from './private-ui'

export type SessionMiddlewareContext = {
  session: string | undefined
  csrfCookie: string | null
  origin: string | undefined
  requestId: string | undefined
}

// Shared session/CSRF/origin plumbing for authenticated server fns. The
// middleware only reads the request and forwards values through context;
// handlers keep forwarding `data.csrf` (the double-submit body token) and
// the Go private UI API keeps validating origin/CSRF/session.
export const sessionMiddleware = createMiddleware({ type: 'function' }).server(async ({ next }) => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  return next({
    context: {
      session: cookies[sessionCookieName],
      csrfCookie: cookies[csrfCookieName] ?? null,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    } satisfies SessionMiddlewareContext,
  })
})

// Request-type counterpart of sessionMiddleware for server routes
// (`server.middleware`): same context fields, read inside the route
// executor's request context. Handlers keep their own param/origin/CSRF
// validation order; this only plumbs the reads and stamps Cache-Control.
export const requestSessionMiddleware = createMiddleware().server(async ({ next }) => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  return next({
    context: {
      session: cookies[sessionCookieName],
      csrfCookie: cookies[csrfCookieName] ?? null,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    } satisfies SessionMiddlewareContext,
  })
})

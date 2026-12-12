import { createCsrfMiddleware, createMiddleware, createStart } from '@tanstack/react-start'
import { publicOrigin } from './server/private-ui'

const securityHeaders = createMiddleware().server(async ({ next }) => {
  const result = await next()
  result.response.headers.set('Permissions-Policy', 'tools=(self)')
  result.response.headers.set('Origin-Agent-Cluster', '?1')
  return result
})

// Explicit origin matcher from PUBLIC_ORIGIN: the request-URL default breaks
// when a proxy/host guard makes the internal Host differ from the public
// origin. Unset PUBLIC_ORIGIN keeps the TanStack default (request origin).
const csrf = createCsrfMiddleware({
  filter: (ctx) => ctx.handlerType === 'serverFn',
  origin: publicOrigin ? (origin) => origin === publicOrigin : undefined,
})

export const startInstance = createStart(() => ({ requestMiddleware: [securityHeaders, csrf] }))

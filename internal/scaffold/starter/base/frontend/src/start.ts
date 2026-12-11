import { createMiddleware, createStart } from '@tanstack/react-start'

const securityHeaders = createMiddleware().server(async ({ next }) => {
  const result = await next()
  result.response.headers.set('Permissions-Policy', 'tools=(self)')
  result.response.headers.set('Origin-Agent-Cluster', '?1')
  return result
})

export const startInstance = createStart(() => ({ requestMiddleware: [securityHeaders] }))

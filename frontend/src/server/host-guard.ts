import { definePlugin } from 'nitro'

export default definePlugin((app) => {
  const origin = new URL(process.env.PUBLIC_ORIGIN ?? '')
  if (!['http:', 'https:'].includes(origin.protocol) || origin.origin !== process.env.PUBLIC_ORIGIN) {
    throw new Error('PUBLIC_ORIGIN must be an HTTP or HTTPS origin')
  }
  const allowedHost = origin.host.toLowerCase()
  const defaultPort = origin.protocol === 'https:' ? '443' : '80'
  const fetch = app.fetch
  app.fetch = (request) => {
    const host = request.headers.get('host')?.toLowerCase()
    if (host !== allowedHost && (origin.port || host !== `${allowedHost}:${defaultPort}`)) {
      return new Response('Invalid Host', { status: 403 })
    }
    return fetch(request)
  }
})

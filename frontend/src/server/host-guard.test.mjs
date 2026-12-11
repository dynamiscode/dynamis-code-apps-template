import assert from 'node:assert/strict'
import { test } from 'node:test'
import hostGuard from './host-guard.ts'

test('accepts only the configured public authority', async () => {
  const previous = process.env.PUBLIC_ORIGIN
  try {
    for (const [origin, accepted, rejected] of [
      ['https://app.example', ['app.example', 'APP.EXAMPLE:443'], ['app.example:80', 'evil.example']],
      ['http://app.example', ['app.example', 'app.example:80'], ['app.example:443', 'evil.example']],
      ['http://localhost:8080', ['localhost:8080'], ['localhost', 'localhost:8081', 'evil.example']],
    ]) {
      process.env.PUBLIC_ORIGIN = origin
      const app = { fetch: () => new Response(null, { status: 204 }) }
      hostGuard(app)
      for (const host of [...accepted, ...rejected]) {
        const response = await app.fetch(new Request('http://localhost/', { headers: { host, 'x-forwarded-host': accepted[0] } }))
        assert.equal(response.status, accepted.includes(host) ? 204 : 403, `${origin}: ${host}`)
      }
    }
  } finally {
    if (previous === undefined) delete process.env.PUBLIC_ORIGIN
    else process.env.PUBLIC_ORIGIN = previous
  }
})

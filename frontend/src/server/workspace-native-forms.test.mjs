import { afterAll, beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
let postStatus = 201
let allowed = true
process.env.PUBLIC_ORIGIN = 'https://example.test'
process.env.PRIVATE_UI_API_URL = 'https://private-ui.example.test'
process.env.PRIVATE_UI_SERVICE_CREDENTIAL = 'service-credential'
const problem = (status, code) =>
  Response.json({ code, detail: 'Invalid entry' }, { status, headers: { 'content-type': 'application/problem+json' } })
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: (handler) => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => cookies }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
const originalFetch = globalThis.fetch
globalThis.fetch = async (url, options = {}) => {
  const parsed = new URL(url)
  const request = { path: `${parsed.pathname}${parsed.search}`, method: options.method ?? 'GET', body: options.body }
  calls.push(request)
  if (request.method === 'POST') {
    return postStatus === 201 ? Response.json({ ok: true }, { status: 201 }) : problem(postStatus, 'invalid')
  }
  if (request.path.endsWith('/catalog')) return Response.json({ catalogEnabled: true, canCreate: allowed, currencies: [{ code: 'USD', decimals: 2, default: true }] })
  if (request.path.endsWith('/scheduling/context')) return Response.json({ schedulingEnabled: true, canCreateResource: allowed, members: [] })
  return Response.json({}, { status: 404 })
}
afterAll(() => { globalThis.fetch = originalFetch })

// Dynamic imports let the native handlers see the mocked request boundary.
const { handleCatalogCreate } = await import('./catalog-native')
const { handleSchedulingCreate } = await import('./scheduling-form')
const request = (fields, origin = 'https://example.test') => new Request('https://example.test/workspaces/1', { method: 'POST', headers: { origin, 'content-type': 'application/x-www-form-urlencoded' }, body: new URLSearchParams({ csrf: 'token', ...fields }) })

beforeEach(() => { calls.length = 0; postStatus = 201; allowed = true; cookies['__Host-session'] = 'session'; cookies['__Host-csrf'] = 'token' })

describe('native workspace forms', () => {
  test('all forms reject invalid CSRF and missing sessions', async () => {
    for (const handle of [handleCatalogCreate, handleSchedulingCreate]) {
      expect((await handle(request({ csrf: 'wrong' }), '1')).status).toBe(403)
      cookies['__Host-session'] = ''
      expect((await handle(request({}), '1')).status).toBe(303)
      cookies['__Host-session'] = 'session'
    }
    expect(calls).toHaveLength(0)
  })
  test('catalog submits a selected currency and keeps draft on validation failure', async () => {
    postStatus = 422
    const response = await handleCatalogCreate(request({ name: 'Consultation', duration_minutes: '30', amount: '12.50', currency: 'USD' }), '1')
    expect(response.status).toBe(422)
    expect(await response.text()).toContain('Consultation')
    expect(JSON.parse(calls[0].body ?? '{}').price.currency).toBe('USD')
  })
  test('scheduling submits a member and blocks cross-origin requests', async () => {
    expect((await handleSchedulingCreate(request({ name: 'Room', user_id: 'member' }, 'https://evil.test'), '1')).status).toBe(403)
    expect(calls).toHaveLength(0)
    const response = await handleSchedulingCreate(request({ name: 'Room', user_id: 'member' }), '1')
    expect(response.status).toBe(303)
    expect(JSON.parse(calls[1].body ?? '{}')).toEqual({ name: 'Room', userId: 'member' })
  })
})

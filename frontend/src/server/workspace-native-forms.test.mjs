import { beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
let postStatus = 201
let allowed = true
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: (handler) => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => cookies }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test',
  readProblem: async (response) => response.json(),
  privateUIFetch: async (request) => {
    calls.push(request)
    if (request.method === 'POST') return postStatus === 201 ? Response.json({ ok: true }, { status: 201 }) : Response.json({ code: 'invalid', detail: 'Invalid entry' }, { status: postStatus })
    if (request.path.endsWith('/catalog')) return Response.json({ catalogEnabled: true, canCreate: allowed, currencies: [{ code: 'USD', decimals: 2, default: true }] })
    if (request.path.endsWith('/scheduling')) return Response.json({ schedulingEnabled: true, canCreateResource: allowed, members: [] })
    return Response.json({ canCreate: allowed, locale: 'en', currencies: [{ code: 'USD', usable: true }], methods: [{ id: 'cash', name: 'Cash', enabled: true }], categories: [], clientOptions: [] })
  },
}))

// Dynamic imports let the native handlers see the mocked request boundary.
const { handleCatalogCreate } = await import('./catalog-native')
const { handleSchedulingCreate } = await import('./scheduling-form')
const { handleTransactionForm } = await import('./transaction-form')
const request = (fields, origin = 'https://example.test') => new Request('https://example.test/workspaces/1', { method: 'POST', headers: { origin, 'content-type': 'application/x-www-form-urlencoded' }, body: new URLSearchParams({ csrf: 'token', ...fields }) })

beforeEach(() => { calls.length = 0; postStatus = 201; allowed = true; cookies['__Host-session'] = 'session'; cookies['__Host-csrf'] = 'token' })

describe('native workspace forms', () => {
  test('all forms reject invalid CSRF and missing sessions', async () => {
    for (const handle of [handleCatalogCreate, handleSchedulingCreate, handleTransactionForm]) {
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
  test('transactions retain rejected drafts and enforce create permission', async () => {
    const fields = { description: 'Private entry', direction: 'out', amount: '12.50', amountMode: 'decimal', currency: 'USD', paymentMethod: 'cash', occurredOn: '2026-12-10', note: 'Draft note' }
    allowed = false
    expect((await handleTransactionForm(request(fields), '1')).status).toBe(403)
    expect(calls.filter((call) => call.method === 'POST')).toHaveLength(0)
    allowed = true
    postStatus = 422
    const rejected = await handleTransactionForm(request(fields), '1')
    expect(rejected.status).toBe(422)
    const html = await rejected.text()
    expect(html).toContain('Private entry')
    expect(html).toContain('Draft note')
    postStatus = 201
    const saved = await handleTransactionForm(request(fields), '1')
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/transactions?saved=1')
    expect(saved.headers.get('location')).not.toContain('Private')
  })
})

import { beforeEach, describe, expect, mock, test } from 'bun:test'

const cookies = { '__Host-session': 'session', '__Host-csrf': 'token' }
const calls = []
let postStatus = 201
let allowed = true
let transactionRevision = 2
let transactionNote = ''
let concurrentUpdate = false
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: (handler) => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => cookies }))
mock.module('./session', () => ({ clearSessionCookies: () => undefined }))
mock.module('./private-ui', () => { const mocked = {
  publicOrigin: 'https://example.test',
  secureCookies: true,
  sessionCookieName: '__Host-session',
  csrfCookieName: '__Host-csrf',
  setupCsrfCookieName: '__Host-setup-csrf',
  mfaChallengeCookieName: '__Host-mfa-challenge',
  mfaCsrfCookieName: '__Host-mfa-csrf',
  invitationHandoffCookieName: '__Host-invitation-handoff',
  invitationHandoffBindingCookieName: '__Host-invitation-handoff-binding',
  managedInvitationHandoffCookieName: '__Host-managed_invitation_handoff',
  managedInvitationBindingCookieName: '__Host-managed_invitation_binding',
  oidcFlowCookieName: 'oidc_flow',
  oidcBrowserCookieName: 'oidc_browser',
  oidcStateCookieName: 'oidc_state',
  oidcVerifierCookieName: 'oidc_verifier',
  oidcNonceCookieName: 'oidc_nonce',
  oidcReturnCookieName: 'oidc_return',
  ownershipReauthCookieName: 'ownership_reauth',
  oidcFlowCookieNames: ['oidc_flow', 'oidc_browser', 'oidc_state', 'oidc_verifier', 'oidc_nonce', 'oidc_return'],
  readProblem: async (response) => response.json(),
  clearSessionOn401: (response, clear) => { if (response?.status !== 401) return false; clear(); return true },
  privateUIFetch: async (request) => {
    calls.push(request)
    if (request.method === 'POST') {
      if (postStatus === 409 && concurrentUpdate) { transactionRevision += 1; transactionNote = `Concurrent update ${transactionRevision}` }
      return postStatus === 201 ? Response.json({ ok: true }, { status: 201 }) : Response.json({ code: postStatus === 409 ? 'edit-conflict' : 'invalid', detail: 'Invalid entry' }, { status: postStatus })
    }
    if (request.path.endsWith('/catalog')) return Response.json({ catalogEnabled: true, canCreate: allowed, currencies: [{ code: 'USD', decimals: 2, default: true }] })
    if (request.path.endsWith('/scheduling/context')) return Response.json({ schedulingEnabled: true, canCreateResource: allowed, members: [] })
    return Response.json({ canCreate: allowed, locale: 'en', today: '2026-12-10', currencies: [{ code: 'USD', usable: true }], methods: [{ id: 'cash', name: 'Cash', enabled: true }], categories: [], clientOptions: [], clientPage: 1, clientTotal: 0, detail: { id: 'entry-1', revision: transactionRevision, direction: 'in', amountMinor: 1250, amountMinorExact: '1250', amountFormatted: '$12.50', currency: 'USD', paymentMethod: 'cash', description: 'Original', clientId: '', categoryId: '', note: transactionNote, occurredOn: '2026-12-10', refundOfEntryId: '', voidedAt: '', canUpdate: allowed, canVoid: allowed } })
  },
  }
  mocked.fetchAuthed = (context, input) => mocked.privateUIFetch({ path: input.path, method: input.method, session: context?.session, origin: context?.origin, requestId: context?.requestId, csrf: input.csrf, signal: input.signal, body: input.body === undefined || typeof input.body === 'string' ? input.body : JSON.stringify(input.body) })
  return mocked })

// Dynamic imports let the native handlers see the mocked request boundary.
const { handleCatalogCreate } = await import('./catalog-native')
const { handleSchedulingCreate } = await import('./scheduling-form')
const { handleTransactionForm } = await import('./transaction-form')
const request = (fields, origin = 'https://example.test') => new Request('https://example.test/workspaces/1', { method: 'POST', headers: { origin, 'content-type': 'application/x-www-form-urlencoded' }, body: new URLSearchParams({ csrf: 'token', ...fields }) })

beforeEach(() => { calls.length = 0; postStatus = 201; allowed = true; transactionRevision = 2; transactionNote = ''; concurrentUpdate = false; cookies['__Host-session'] = 'session'; cookies['__Host-csrf'] = 'token' })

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
  test('transaction edits preserve rejected drafts and send revision on retry', async () => {
    const fields = { action: 'edit', entryId: 'entry-1', field: 'description', version: '2', value: 'Revised entry' }
    postStatus = 409
    const rejected = await handleTransactionForm(request(fields), '1')
    expect(rejected.status).toBe(409)
    expect(await rejected.text()).toContain('Revised entry')
    postStatus = 201
    const saved = await handleTransactionForm(request(fields), '1')
    expect(saved.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body).version).toBe(2)
  })
  test('transaction conflicts show the latest value and retry with its revision', async () => {
    concurrentUpdate = true
    const fields = { action: 'edit', entryId: 'entry-1', field: 'note', version: '2', value: 'Retained draft' }
    postStatus = 409
    const conflict = await handleTransactionForm(request(fields), '1')
    expect(conflict.status).toBe(409)
    const html = await conflict.text()
    expect(html).toContain('Concurrent update 3')
    expect(html).toContain('Retained draft')
    expect(html).toContain('name="version" value="3"')
    const secondConflict = await handleTransactionForm(request({ ...fields, version: '3' }), '1')
    expect(secondConflict.status).toBe(409)
    const secondHtml = await secondConflict.text()
    expect(secondHtml).toContain('Concurrent update 4')
    expect(secondHtml).toContain('Retained draft')
    expect(secondHtml).toContain('name="version" value="4"')
    postStatus = 201
    const retry = await handleTransactionForm(request({ ...fields, version: '4' }), '1')
    expect(retry.status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toMatchObject({ value: 'Retained draft', version: 4 })
  })
  test('transaction void needs confirmation and rejects unavailable permissions', async () => {
    const fields = { action: 'void', entryId: 'entry-1', reason: 'Duplicate', confirm_void: 'yes' }
    allowed = false
    expect((await handleTransactionForm(request(fields), '1')).status).toBe(403)
    expect(calls.filter((call) => call.method === 'POST')).toHaveLength(0)
    allowed = true
    expect((await handleTransactionForm(request({ ...fields, confirm_void: '' }), '1')).status).toBe(400)
    expect(calls.filter((call) => call.method === 'POST')).toHaveLength(0)
    expect((await handleTransactionForm(request(fields), '1')).status).toBe(303)
    expect(JSON.parse(calls.at(-1).body)).toEqual({ reason: 'Duplicate', confirm: true, kind: 'non_refund' })
  })
  test('transaction search and refund retain a draft without creating an entry', async () => {
    const search = await handleTransactionForm(request({ action: 'search', client_q: 'Ada', description: 'Draft', note: 'Private' }), '1')
    expect(await search.text()).toContain('Draft')
    expect(calls.filter((call) => call.method === 'POST')).toHaveLength(0)
    const refund = await handleTransactionForm(request({ action: 'refund', entryId: 'entry-1' }), '1')
    const html = await refund.text()
    expect(html).toContain('name="refundOfEntryId" value="entry-1"')
    expect(calls.filter((call) => call.method === 'POST')).toHaveLength(0)
  })
})

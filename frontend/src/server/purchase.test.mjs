import { beforeEach, describe, expect, mock, test } from 'bun:test'

const requests = []
let postStatus = 201
let problemCode = ''
const draft = { supplierId: 'supplier', quantity: '3', unitCost: '90071992547409.93', currency: 'USD', effectiveOn: '2026-12-10', reference: 'invoice 123', dueOn: '2026-12-20', accountId: '', categoryId: 'category', paymentMethod: '', reason: '' }

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  readProblem: async (response) => response.json().catch(() => null),
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') return postStatus === 201 ? Response.json({ purchaseId: 'purchase', payableId: 'bill', accountMovementId: '' }, { status: 201 }) : Response.json({ code: problemCode }, { status: postStatus })
    if (request.path.endsWith('/stock')) return Response.json({ canAdjust: false, canPurchase: true, stock: { unit: 'item', quantity: 3, revision: 4 } })
    if (request.path.endsWith('/suppliers')) return Response.json({ canRead: true, canCreate: true, suppliers: [{ id: 'supplier', name: 'Supplier', archived: false }] })
    if (request.path.endsWith('/currencies')) return Response.json({ canRead: true, currencies: [{ code: 'USD', decimals: 2, legacy: false }] })
    if (request.path.endsWith('/categories')) return Response.json({ canRead: true, canCreate: false, categories: [{ id: 'category', name: 'Supplies', archived: false }] })
    if (request.path.includes('/payment-methods')) return Response.json({ methods: [{ id: 'cash', name: 'Cash', enabled: true }] })
    if (request.path.includes('/finance/accounts')) return Response.json({ accounts: [{ id: 'account', name: 'Cash', currency: 'USD', balance: '100.00', archived: false }], canRead: true, canCreate: false, page: 1, hasNext: false })
    return new Response(null, { status: 403 })
  },
}))
const { loadPurchaseContext, reviewPurchase, confirmPurchase } = await import('./purchase')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'r1' }

beforeEach(() => { requests.length = 0; postStatus = 201; problemCode = '' })

describe('purchase server functions', () => {
  test('credit review shows exact total and confirmation posts the draft', async () => {
    const loaded = await loadPurchaseContext({ context, data: { workspaceId: 1, entryId: 'item', locale: 'en' } })
    expect(loaded.status).toBe(200)
    expect(loaded.context.suppliers.active[0].name).toBe('Supplier')
    const review = await reviewPurchase({ context, data: { workspaceId: 1, entryId: 'item', draft, locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.details).toContainEqual(['Total', '270215977642229.79 USD'])
    expect(review.review.expectedRevision).toBe(4)
    expect(requests.some(item => item.method === 'POST')).toBe(false)
    const confirmed = await confirmPurchase({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft, expectedRevision: 4, operationKey: 'purchase-key', locale: 'en' } })
    expect(confirmed.ok).toBe(true)
    expect(confirmed.payableId).toBe('bill')
    const post = requests.find(item => item.method === 'POST')
    expect(post.path).toBe('/_internal/ui/v1/workspaces/1/catalog/item/purchases')
    expect(JSON.parse(post.body)).toEqual({ ...draft, quantity: 3, expectedRevision: 4, operationKey: 'purchase-key' })
  })

  test('invalid dates and zero cost fail review without posting', async () => {
    const due = await reviewPurchase({ context, data: { workspaceId: 1, entryId: 'item', draft: { ...draft, dueOn: '2026-12-09' }, locale: 'en' } })
    expect(due.status).toBe(422)
    expect(due.field).toBe('dueOn')
    expect(due.message).toContain('Credit due date must be on or after the purchase date')
    const zero = await reviewPurchase({ context, data: { workspaceId: 1, entryId: 'item', draft: { ...draft, unitCost: '0' }, locale: 'en' } })
    expect(zero.status).toBe(422)
    expect(zero.field).toBe('unitCost')
    expect(requests.some(item => item.method === 'POST')).toBe(false)
  })

  test('insufficient funds and unknown outcomes are distinguished', async () => {
    postStatus = 422; problemCode = 'purchase-insufficient-funds'
    const funds = await confirmPurchase({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft: { ...draft, dueOn: '', accountId: 'account', paymentMethod: 'cash' }, expectedRevision: 4, operationKey: 'purchase-key', locale: 'en' } })
    expect(funds.status).toBe(422)
    expect(funds.field).toBe('accountId')
    expect(funds.message).toContain('insufficient funds')
    postStatus = 503
    const unknown = await confirmPurchase({ context, data: { workspaceId: 1, entryId: 'item', csrf: 'token', draft, expectedRevision: 4, operationKey: 'purchase-key', locale: 'en' } })
    expect(unknown.unknown).toBe(true)
    expect(unknown.status).toBe(503)
  })
})

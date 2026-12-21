import { beforeEach, expect, mock, test } from 'bun:test'

const gets = []
const mutations = []
let postOutcome = 201
let card = { id: 'card-1', name: 'Business card', currency: 'USD', openingOn: '2020-01-01', revision: 7, currentLiability: 'USD 45.00', liabilityAsOf: '2026-12-11' }
let bill = { supplierId: 'supplier-1', amount: '100.00', effectiveOn: '2020-01-01', outstanding: '100.00', outstandingMinor: '10000', currency: 'USD' }
mock.module('@tanstack/react-start', () => ({
  createServerOnlyFn: handler => handler,
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    gets.push(request)
    if (request.path.endsWith('/finance/cards')) {
      return Response.json({ cards: [{ id: 'card-1', name: 'Business card', currency: 'USD' }, { id: 'card-2', name: 'Euro card', currency: 'EUR' }] })
    }
    if (request.path.endsWith('/finance/cards/card-1')) return Response.json({ card })
    if (request.path.endsWith('/finance/suppliers/supplier-1')) return Response.json({ supplier: { name: 'Office supplier' } })
    return Response.json({
      payable: bill,
      canCardPurchase: true,
      canCorrect: true,
      cardPurchases: [{ id: 'purchase-1', cardId: 'card-1', amount: '12.50', effectiveOn: '2026-12-01', reference: 'receipt-1', corrected: false }],
    })
  },
  mutateAuthed: async (_context, input) => {
    mutations.push(input)
    if (postOutcome === 'network') throw new Error('connection lost')
    return postOutcome === 201 ? { status: 201, result: { id: 'purchase' }, problem: null } : { status: postOutcome, result: null, problem: {} }
  },
}))
const { startCardPurchase, previewCardPurchase, saveCardPurchase } = await import('./finance-card-payable')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }
const draft = {
  kind: 'cardPurchase', operationKey: 'operation-1',
  cardId: 'card-1', amount: '12.50', currency: 'USD', effectiveOn: '2026-12-10',
  reference: 'receipt-1', reason: 'Travel expense',
}
const correction = { ...draft, kind: 'cardPurchaseCorrection', purchaseId: 'purchase-1', reason: 'Wrong purchase' }
const row = (rows, label) => rows.find(([name]) => name === label)?.[1]

beforeEach(() => {
  gets.length = 0
  mutations.length = 0
  postOutcome = 201
  card = { id: 'card-1', name: 'Business card', currency: 'USD', openingOn: '2020-01-01', revision: 7, currentLiability: 'USD 45.00', liabilityAsOf: '2026-12-11' }
  bill = { supplierId: 'supplier-1', amount: '100.00', effectiveOn: '2020-01-01', outstanding: '100.00', outstandingMinor: '10000', currency: 'USD' }
})

test('opens a dedicated purchase form with matching cards and preserves position context', async () => {
  const result = await startCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', locale: 'en' } })
  expect(result.status).toBe('ok')
  expect(result.data.currency).toBe('USD')
  expect(result.data.cards.map(item => item.name)).toEqual(['Business card'])
  expect(result.data.operationKey).toBeTruthy()
  expect(mutations).toHaveLength(0)
  expect(gets.every(request => request.method === 'GET')).toBe(true)
})

test('rejects a date before card opening without saving', async () => {
  card.openingOn = '2026-12-11'
  const result = await previewCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft } })
  expect(result.status).toBe('error')
  expect(result.statusCode).toBe(422)
  expect(result.message).toContain('on or after the bill and card opening dates')
  expect(mutations).toHaveLength(0)
})

test('previews liability with exact integer arithmetic beyond safe JavaScript integers', async () => {
  card.currentLiability = 'USD 90,071,992,547,409.93'
  const result = await previewCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: { ...draft, amount: '0.02' } } })
  expect(result.status).toBe('review')
  expect(row(result.review.rows, 'Resulting card liability')).toBe('USD 90071992547409.95')
})

test('previews localized decimal amounts without rounding', async () => {
  card.currentLiability = 'USD 1.234,50'
  bill.amount = '2.000,00'
  bill.outstandingMinor = '200000'
  const result = await previewCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'es', draft: { ...draft, locale: 'es', amount: '0,25' } } })
  expect(result.status).toBe('review')
  expect(row(result.review.rows, 'Deuda resultante de la tarjeta')).toBe('USD 1234,75')
})

for (const [label, fields] of [['purchase', draft], ['correction', correction]]) {
  test(`${label} review shows effects and captures current preconditions before saving`, async () => {
    const result = await previewCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: fields } })
    expect(result.status).toBe('review')
    expect(row(result.review.rows, 'Supplier')).toBe('Office supplier')
    expect(row(result.review.rows, 'Card')).toBe('Business card')
    expect(row(result.review.rows, 'Card liability as of 2026-12-11')).toBe('USD 45.00')
    expect(row(result.review.rows, 'Resulting card liability')).toBe(label === 'purchase' ? 'USD 57.50' : 'USD 32.50')
    expect(row(result.review.rows, 'Current bill amount due')).toBe('100.00 USD')
    expect(row(result.review.rows, 'Amount')).toBe('12.50 USD')
    expect(row(result.review.rows, 'Purchase reference')).toBe('receipt-1')
    expect(result.review.explanation).toContain(label === 'purchase' ? 'increases card liability' : 'reduces card liability')
    expect(result.review.preconditions).toEqual({ expectedOutstandingMinor: '10000', expectedCardRevision: 7 })
    expect(result.operationKey).toBe('operation-1')
    expect(mutations).toHaveLength(0)
    const saved = await saveCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: fields, preconditions: result.review.preconditions } })
    expect(saved).toEqual({ status: 'saved', id: 'purchase' })
    const sent = mutations.at(-1)
    expect(sent.path).toBe(label === 'purchase'
      ? '/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases'
      : '/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases/purchase-1/corrections')
    expect(sent.body).toEqual(label === 'purchase'
      ? { cardId: 'card-1', amount: '12.50', currency: 'USD', effectiveOn: '2026-12-10', reference: 'receipt-1', reason: 'Travel expense', operationKey: 'operation-1', expectedOutstandingMinor: '10000', expectedCardRevision: 7 }
      : { effectiveOn: '2026-12-10', reason: 'Wrong purchase', operationKey: 'operation-1', expectedOutstandingMinor: '10000', expectedCardRevision: 7 })
  })

  test(`${label} conflict returns an error and unknown result retries the identical request`, async () => {
    const preconditions = { expectedOutstandingMinor: '10000', expectedCardRevision: 7 }
    postOutcome = 409
    const conflict = await saveCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: fields, preconditions } })
    expect(conflict.status).toBe('error')
    expect(conflict.statusCode).toBe(409)
    expect(conflict.message).toContain('Review current values and your draft')
    postOutcome = label === 'purchase' ? 503 : 'network'
    const unknown = await saveCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: fields, preconditions } })
    expect(unknown.status).toBe('unknown')
    expect(unknown.statusCode).toBe(502)
    expect(unknown.message).toContain('result is unknown')
    const original = mutations.at(-1)
    postOutcome = 201
    const retried = await saveCardPurchase({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: fields, preconditions } })
    expect(retried).toEqual({ status: 'saved', id: 'purchase' })
    expect(mutations.at(-1)).toEqual(original)
  })
}

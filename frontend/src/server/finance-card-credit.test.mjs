import { beforeEach, expect, mock, test } from 'bun:test'

const gets = []
const mutations = []
let postOutcome = 201
let previewOutcome = 200
let denySupplier = false
let canPay = true
const basePurchase = {
  id: 'purchase-1', cardId: 'card-1', payableId: 'bill-1', amount: '60.00', amountMinor: '6000',
  creditableMinor: '6000', creditable: '60.00', currency: 'USD', effectiveOn: '2021-02-01',
  reference: 'purchase-1', reason: 'Historical purchase', createdAt: '2026-12-10T00:00:00Z', corrected: false, hasCredits: false,
}
const baseCard = { id: 'card-1', name: 'Business card', currency: 'USD', openingOn: '2020-01-01', revision: 2, currentLiability: 'USD 70.00', liabilityAsOf: '2026-12-12' }
const preview = {
  amount: '15.00', amountMinor: '1500', currency: 'USD', effectiveOn: '2026-12-10', reference: 'CN-1', reason: 'Historical credit',
  status: 'applied', creditableBefore: '60.00', creditableBeforeMinor: '6000', creditableAfter: '45.00', creditableAfterMinor: '4500',
  cardBefore: '70.00', cardBeforeMinor: '7000', cardAfter: '55.00', cardAfterMinor: '5500', expenseReduction: '15.00', expenseReductionMinor: '1500',
}
let purchase = { ...basePurchase }
let credits = []
let card = { ...baseCard }
let previewResponse = { ...preview }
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
    if (request.path.endsWith('/finance/cards/card-1')) return Response.json({ card, canPay })
    if (request.path.endsWith('/finance/suppliers/supplier-1')) {
      return denySupplier ? Response.json({}, { status: 403 }) : Response.json({ supplier: { name: 'Office supplier' } })
    }
    return Response.json({
      payable: { id: 'bill-1', supplierId: 'supplier-1', currency: 'USD', amount: '100.00', outstanding: '40.00', outstandingMinor: '4000', canCredit: true },
      canCredit: true, cardPurchases: [purchase], cardCredits: credits,
    })
  },
  mutateAuthed: async (_context, input) => {
    mutations.push(input)
    if (input.path.endsWith('/credits/preview')) {
      if (previewOutcome === 'network') throw new Error('connection lost')
      return previewOutcome === 200 ? { status: 200, result: previewResponse, problem: null } : { status: previewOutcome, result: null, problem: {} }
    }
    if (input.path.endsWith('/credits')) {
      if (postOutcome === 'network') throw new Error('connection lost')
      return postOutcome === 201 ? { status: 201, result: { id: 'credit-1', status: 'applied' }, problem: null } : { status: postOutcome, result: null, problem: {} }
    }
    return { status: 404, result: null, problem: null }
  },
}))
const { startCardCredit, previewCardCredit, saveCardCredit } = await import('./finance-card-credit')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'request-1' }
const draft = {
  purchaseId: 'purchase-1', operationKey: 'operation-1',
  amount: '15.00', reference: 'CN-1', effectiveOn: '2026-12-10', reason: 'Historical credit',
}
const row = (rows, label) => rows.find(([name]) => name === label)?.[1]

beforeEach(() => {
  gets.length = 0
  mutations.length = 0
  postOutcome = 201
  previewOutcome = 200
  denySupplier = false
  canPay = true
  credits = []
  purchase = { ...basePurchase }
  card = { ...baseCard }
  previewResponse = { ...preview }
})

test('starts from the original purchase with prior credits, remaining amount and position context', async () => {
  credits = [{ id: 'credit-0', cardId: 'card-1', purchaseId: 'purchase-1', payableId: 'bill-1', supplierId: 'supplier-1', amount: '5.00', amountMinor: '500', currency: 'USD', effectiveOn: '2021-02-02', reference: 'CN-0', reason: 'Prior', status: 'applied', createdAt: '2026-12-11T00:00:00Z' }]
  purchase = { ...purchase, creditableMinor: '5500', creditable: '55.00', hasCredits: true }
  const result = await startCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', purchaseId: 'purchase-1', locale: 'en' } })
  expect(result.status).toBe('ok')
  expect(result.data.canSubmit).toBe(true)
  expect(result.data.operationKey).toBeTruthy()
  expect(row(result.data.rows, 'Original purchase')).toContain('60.00 USD')
  expect(row(result.data.rows, 'Prior credits')).toContain('CN-0')
  expect(row(result.data.rows, 'Remaining creditable amount')).toBe('55.00 USD')
  expect(mutations).toHaveLength(0)
  expect(gets.every(request => request.method === 'GET')).toBe(true)
})

test('reviews exact card debt and expense effects, then confirms with preconditions', async () => {
  const reviewed = await previewCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft } })
  expect(reviewed.status).toBe('review')
  expect(row(reviewed.review.rows, 'Supplier')).toBe('Office supplier')
  expect(row(reviewed.review.rows, 'Card')).toBe('Business card · USD')
  expect(row(reviewed.review.rows, 'Card liability before')).toBe('70.00 USD')
  expect(row(reviewed.review.rows, 'Card liability after')).toBe('55.00 USD')
  expect(row(reviewed.review.rows, 'Recognized expense reduction')).toBe('15.00 USD')
  expect(reviewed.review.explanation).toContain('reduces card debt and recognized supplier expense')
  expect(reviewed.review.explanation).toContain('Bank cash is unchanged')
  expect(reviewed.review.preconditions).toEqual({ expectedCreditableMinor: '6000', expectedCardRevision: 2 })
  expect(reviewed.operationKey).toBe('operation-1')
  expect(mutations.map(request => request.path)).toEqual(['/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases/purchase-1/credits/preview'])
  const saved = await saveCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft, preconditions: reviewed.review.preconditions } })
  expect(saved).toEqual({ status: 'saved', id: 'credit-1' })
  const sent = mutations.at(-1)
  expect(sent.path).toBe('/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases/purchase-1/credits')
  expect(sent.body).toEqual({ amount: '15.00', effectiveOn: '2026-12-10', reference: 'CN-1', reason: 'Historical credit', operationKey: 'operation-1', expectedCreditableMinor: '6000', expectedCardRevision: 2 })
})

test('shows pending review without claiming a card or expense change', async () => {
  previewResponse = { ...preview, status: 'pending_review', cardAfter: '70.00', cardAfterMinor: '7000', expenseReduction: '0.00', expenseReductionMinor: '0' }
  const result = await previewCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft } })
  expect(result.status).toBe('review')
  expect(result.review.explanation).toContain('held pending review')
  expect(result.review.explanation).toContain('unchanged until review')
  expect(row(result.review.rows, 'Status')).toBe('Pending review')
})

test('invalid and stale reviews return errors without a review or save', async () => {
  const early = await previewCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft: { ...draft, effectiveOn: '2021-01-31' } } })
  expect(early.status).toBe('error')
  expect(early.statusCode).toBe(422)
  expect(early.message).toContain('on or after the purchase and card opening dates')
  expect(mutations.filter(request => request.path.endsWith('/credits/preview'))).toHaveLength(0)
  previewOutcome = 409
  const stale = await previewCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft } })
  expect(stale.status).toBe('error')
  expect(stale.statusCode).toBe(409)
  expect(stale.message).toContain('Review current values and your draft')
})

test('denied supplier returns an error without authorized financial context', async () => {
  denySupplier = true
  const result = await previewCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft } })
  expect(result.status).toBe('error')
  expect(result.statusCode).toBe(403)
  expect(result.message).toBe('Supplier unavailable. Your draft is retained.')
  expect(JSON.stringify(result)).not.toContain('Office supplier')
  expect(JSON.stringify(result)).not.toContain('Business card')
  expect(JSON.stringify(result)).not.toContain('60.00 USD')
})

test('missing card update permission and fully credited purchases stop the start state', async () => {
  canPay = false
  const denied = await startCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', purchaseId: 'purchase-1', locale: 'en' } })
  expect(denied.status).toBe('error')
  expect(denied.statusCode).toBe(403)
  expect(denied.message).toContain('cannot record a credit for this card')
  canPay = true
  purchase = { ...purchase, creditableMinor: '0', creditable: '0.00', hasCredits: true }
  const complete = await startCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', purchaseId: 'purchase-1', locale: 'en' } })
  expect(complete.status).toBe('error')
  expect(complete.statusCode).toBe(409)
  expect(complete.message).toContain('fully credited')
})

test('conflicting confirmation returns the conflict and unknown outcomes retry the identical request', async () => {
  const preconditions = { expectedCreditableMinor: '6000', expectedCardRevision: 2 }
  postOutcome = 409
  const conflict = await saveCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft, preconditions } })
  expect(conflict.status).toBe('error')
  expect(conflict.statusCode).toBe(409)
  expect(conflict.message).toContain('Review current values and your draft')
  postOutcome = 503
  const unknown = await saveCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft, preconditions } })
  expect(unknown.status).toBe('unknown')
  expect(unknown.statusCode).toBe(502)
  expect(unknown.message).toContain('result is unknown')
  const original = mutations.at(-1)
  postOutcome = 201
  const retried = await saveCardCredit({ context, data: { workspaceId: 1, payableId: 'bill-1', csrf: 'token', locale: 'en', draft, preconditions } })
  expect(retried).toEqual({ status: 'saved', id: 'credit-1' })
  expect(mutations.at(-1)).toEqual(original)
})

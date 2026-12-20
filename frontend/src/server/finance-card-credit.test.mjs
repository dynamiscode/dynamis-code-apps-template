import { beforeEach, expect, mock, test } from 'bun:test'

const requests = []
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
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: handler => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST' && request.path.endsWith('/credits/preview')) {
      if (previewOutcome === 'network') throw new Error('connection lost')
      return previewOutcome === 200 ? Response.json(previewResponse) : Response.json({}, { status: previewOutcome })
    }
    if (request.method === 'POST' && request.path.endsWith('/credits')) {
      if (postOutcome === 'network') throw new Error('connection lost')
      return postOutcome === 201 ? Response.json({ id: 'credit-1', status: 'applied' }) : Response.json({}, { status: postOutcome })
    }
    if (request.path.endsWith('/finance/cards/card-1')) return Response.json({ card, canPay })
    if (request.path.endsWith('/finance/suppliers/supplier-1')) {
      return denySupplier ? Response.json({}, { status: 403 }) : Response.json({ supplier: { name: 'Office supplier' } })
    }
    return Response.json({
      payable: { id: 'bill-1', supplierId: 'supplier-1', currency: 'USD', amount: '100.00', outstanding: '40.00', outstandingMinor: '4000', canCredit: true },
      canCredit: true, cardPurchases: [purchase], cardCredits: credits,
    })
  },
}))
const { handleCardPurchaseCreditForm } = await import('./finance-card-credit')
const draft = {
  csrf: 'token', locale: 'en', kind: 'cardPurchaseCredit', purchaseId: 'purchase-1', operationKey: 'operation-1',
  amount: '15.00', reference: 'CN-1', effectiveOn: '2026-12-10', reason: 'Historical credit',
}
const submit = fields => handleCardPurchaseCreditForm(new Request('https://example.test/workspaces/1/finance/payables/bill-1?positionAsOf=2026-12-01', {
  method: 'POST', headers: { origin: 'https://example.test' }, body: new URLSearchParams(fields),
}), '1', 'bill-1')
const hiddenFields = html => Object.fromEntries([...html.matchAll(/<input type="hidden" name="([^"]+)" value="([^"]*)">/g)].map(([, name, value]) => [name, value]))

beforeEach(() => {
  requests.length = 0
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
  const response = await submit({ csrf: 'token', locale: 'en', kind: 'cardPurchaseCredit', purchaseId: 'purchase-1', step: 'start' })
  const html = await response.text()
  expect(response.status).toBe(200)
  expect(html).toContain('Record supplier credit')
  expect(html).toContain('Original purchase')
  expect(html).toContain('60.00 USD')
  expect(html).toContain('CN-0')
  expect(html).toContain('55.00 USD')
  expect(html).toContain('name="amount"')
  expect(html).toContain('name="reference"')
  expect(html).toContain('name="effectiveOn"')
  expect(html).toContain('name="reason"')
  expect(html).toContain('/workspaces/1/finance/payables/bill-1?positionAsOf=2026-12-01')
  expect(hiddenFields(html).operationKey).toBeTruthy()
  expect(requests.every(request => request.method === 'GET')).toBe(true)
})

test('reviews exact card debt and expense effects, then confirms and preserves position context', async () => {
  const review = await submit({ ...draft, step: 'review' })
  const html = await review.text()
  expect(review.status).toBe(200)
  expect(html).toContain('Review before confirming')
  expect(html).toContain('Office supplier')
  expect(html).toContain('Business card')
  expect(html).toContain('70.00 USD')
  expect(html).toContain('55.00 USD')
  expect(html).toContain('15.00 USD')
  expect(html).toContain('reduces card debt and recognized supplier expense')
  expect(html).toContain('Bank cash is unchanged')
  const reviewed = hiddenFields(html)
  expect(reviewed.expectedCreditableMinor).toBe('6000')
  expect(reviewed.expectedCardRevision).toBe('2')
  expect(requests.filter(request => request.method === 'POST').map(request => request.path)).toEqual(['/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases/purchase-1/credits/preview'])
  const saved = await submit({ ...reviewed, step: 'confirm' })
  expect(saved.status).toBe(303)
  expect(saved.headers.get('location')).toBe('/workspaces/1/finance/payables/bill-1?positionAsOf=2026-12-01&saved=credit')
  const sent = requests.at(-1)
  expect(sent.path).toBe('/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases/purchase-1/credits')
  expect(JSON.parse(sent.body)).toEqual({ amount: '15.00', effectiveOn: '2026-12-10', reference: 'CN-1', reason: 'Historical credit', operationKey: 'operation-1', expectedCreditableMinor: '6000', expectedCardRevision: 2 })
})

test('shows pending review without claiming a card or expense change', async () => {
  previewResponse = { ...preview, status: 'pending_review', cardAfter: '70.00', cardAfterMinor: '7000', expenseReduction: '0.00', expenseReductionMinor: '0' }
  const response = await submit({ ...draft, step: 'review' })
  const html = await response.text()
  expect(response.status).toBe(200)
  expect(html).toContain('held pending review')
  expect(html).toContain('unchanged until review')
  expect(html).toContain('Pending review')
})

test('invalid and stale reviews preserve the draft without allowing confirmation', async () => {
  const early = await submit({ ...draft, effectiveOn: '2021-01-31', step: 'review' })
  const earlyHTML = await early.text()
  expect(early.status).toBe(422)
  expect(earlyHTML).toContain('on or after the purchase and card opening dates')
  expect(earlyHTML).toContain('value="15.00"')
  expect(earlyHTML).toContain('value="CN-1"')
  expect(earlyHTML).not.toContain('value="confirm"')
  expect(requests.filter(request => request.method === 'POST')).toHaveLength(0)
  previewOutcome = 409
  const stale = await submit({ ...draft, step: 'review' })
  const staleHTML = await stale.text()
  expect(stale.status).toBe(409)
  expect(staleHTML).toContain('Review current values and your draft')
  expect(staleHTML).toContain('value="15.00"')
  expect(staleHTML).toContain('value="CN-1"')
  expect(staleHTML).not.toContain('value="confirm"')
})

test('denied supplier retains the draft and reveals no authorized financial context', async () => {
  denySupplier = true
  const response = await submit({ ...draft, step: 'review' })
  const html = await response.text()
  expect(response.status).toBe(403)
  expect(html).toContain('Supplier unavailable. Your draft is retained.')
  expect(html).toContain('value="15.00"')
  expect(html).toContain('value="CN-1"')
  expect(html).not.toContain('Office supplier')
  expect(html).not.toContain('Business card')
  expect(html).not.toContain('60.00 USD')
})

test('missing card update permission and fully credited purchases stop the start state', async () => {
  canPay = false
  const denied = await submit({ csrf: 'token', locale: 'en', kind: 'cardPurchaseCredit', purchaseId: 'purchase-1', step: 'start' })
  expect(denied.status).toBe(403)
  expect(await denied.text()).toContain('cannot record a credit for this card')
  canPay = true
  purchase = { ...purchase, creditableMinor: '0', creditable: '0.00', hasCredits: true }
  const complete = await submit({ csrf: 'token', locale: 'en', kind: 'cardPurchaseCredit', purchaseId: 'purchase-1', step: 'start' })
  const completeHTML = await complete.text()
  expect(complete.status).toBe(409)
  expect(completeHTML).toContain('fully credited')
  expect(completeHTML).not.toContain('name="amount"')
})

test('conflicting confirmation preserves the draft and unknown outcomes retry the identical request', async () => {
  postOutcome = 409
  const conflict = await submit({ ...draft, expectedCreditableMinor: '6000', expectedCardRevision: '2', step: 'confirm' })
  const conflictHTML = await conflict.text()
  expect(conflict.status).toBe(409)
  expect(conflictHTML).toContain('value="15.00"')
  expect(conflictHTML).toContain('value="CN-1"')
  expect(conflictHTML).toContain('value="review"')
  postOutcome = 503
  const unknown = await submit({ ...draft, expectedCreditableMinor: '6000', expectedCardRevision: '2', step: 'confirm' })
  const unknownHTML = await unknown.text()
  expect(unknown.status).toBe(502)
  expect(unknownHTML).toContain('result is unknown')
  expect(unknownHTML).toContain('value="confirm"')
  const original = requests.at(-1)
  postOutcome = 201
  const retried = await submit({ ...hiddenFields(unknownHTML), step: 'confirm' })
  expect(retried.status).toBe(303)
  expect(requests.at(-1)).toEqual(original)
})

import { beforeEach, expect, mock, test } from 'bun:test'

const requests = []
let postOutcome = 201
let card = { id: 'card-1', name: 'Business card', currency: 'USD', openingOn: '2020-01-01', revision: 7, currentLiability: 'USD 45.00', liabilityAsOf: '2026-12-11' }
let bill = { supplierId: 'supplier-1', amount: '100.00', effectiveOn: '2020-01-01', outstanding: '100.00', outstandingMinor: '10000', currency: 'USD' }
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: handler => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') {
      if (postOutcome === 'network') throw new Error('connection lost')
      return Response.json(postOutcome === 201 ? { id: 'purchase' } : {}, { status: postOutcome })
    }
    if (request.path.endsWith('/finance/cards')) {
      return Response.json({ cards: [{ id: 'card-1', name: 'Business card', currency: 'USD' }, { id: 'card-2', name: 'Euro card', currency: 'EUR' }] })
    }
    if (request.path.endsWith('/finance/cards/card-1')) {
      return Response.json({ card })
    }
    if (request.path.endsWith('/finance/suppliers/supplier-1')) {
      return Response.json({ supplier: { name: 'Office supplier' } })
    }
    return Response.json({
      payable: bill,
      canCardPurchase: true,
      canCorrect: true,
      cardPurchases: [{ id: 'purchase-1', cardId: 'card-1', amount: '12.50', effectiveOn: '2026-12-01', reference: 'receipt-1', corrected: false }],
    })
  },
}))
const { handleCardPayableForm } = await import('./finance-card-payable')
const draft = {
  csrf: 'token', locale: 'en', kind: 'cardPurchase', operationKey: 'operation-1',
  cardId: 'card-1', amount: '12.50', currency: 'USD', effectiveOn: '2026-12-10',
  reference: 'receipt-1', reason: 'Travel expense',
}
const correction = { ...draft, kind: 'cardPurchaseCorrection', purchaseId: 'purchase-1', reason: 'Wrong purchase' }
const submit = fields => handleCardPayableForm(new Request('https://example.test/workspaces/1/finance/payables/bill-1', {
  method: 'POST', headers: { origin: 'https://example.test' }, body: new URLSearchParams(fields),
}), '1', 'bill-1')
const hiddenFields = html => Object.fromEntries([...html.matchAll(/<input type="hidden" name="([^"]+)" value="([^"]*)">/g)].map(([, name, value]) => [name, value]))

beforeEach(() => {
  requests.length = 0
  postOutcome = 201
  card = { id: 'card-1', name: 'Business card', currency: 'USD', openingOn: '2020-01-01', revision: 7, currentLiability: 'USD 45.00', liabilityAsOf: '2026-12-11' }
  bill = { supplierId: 'supplier-1', amount: '100.00', effectiveOn: '2020-01-01', outstanding: '100.00', outstandingMinor: '10000', currency: 'USD' }
})

test('opens a dedicated purchase form with matching cards and preserves position context', async () => {
  const response = await handleCardPayableForm(new Request('https://example.test/workspaces/1/finance/payables/bill-1?positionAsOf=2026-12-01', {
    method: 'POST', headers: { origin: 'https://example.test' }, body: new URLSearchParams({ csrf: 'token', locale: 'en', kind: 'cardPurchase', operationKey: 'operation-1', step: 'start' }),
  }), '1', 'bill-1')
  const html = await response.text()
  expect(response.status).toBe(200)
  expect(html).toContain('Record card purchase')
  expect(html).toContain('Business card')
  expect(html).not.toContain('Euro card')
  expect(html).toContain('name="cardId"')
  expect(html).toContain('name="amount"')
  expect(html).toContain('name="reference"')
  expect(html).toContain('name="effectiveOn"')
  expect(html).toContain('/workspaces/1/finance/payables/bill-1?positionAsOf=2026-12-01')
  expect(hiddenFields(html).currency).toBe('USD')
  expect(requests.every(request => request.method === 'GET')).toBe(true)
})

test('rejects a date before card opening while retaining a named card selector and draft', async () => {
  card.openingOn = '2026-12-11'
  const response = await submit({ ...draft, step: 'review' })
  const html = await response.text()
  expect(response.status).toBe(422)
  expect(html).toContain('on or after the bill and card opening dates')
  expect(html).toContain('<select name="cardId" required>')
  expect(html).toContain('value="card-1" selected>Business card')
  expect(html).toContain('value="12.50"')
  expect(html).toContain('value="receipt-1"')
  expect(html).not.toContain('value="confirm"')
})

test('previews liability with exact integer arithmetic beyond safe JavaScript integers', async () => {
  card.currentLiability = 'USD 90,071,992,547,409.93'
  const response = await submit({ ...draft, amount: '0.02', step: 'review' })
  expect(response.status).toBe(200)
  expect(await response.text()).toContain('USD 90071992547409.95')
})

test('previews localized decimal amounts without rounding', async () => {
  card.currentLiability = 'USD 1.234,50'
  bill.amount = '2.000,00'
  bill.outstandingMinor = '200000'
  const response = await submit({ ...draft, locale: 'es', amount: '0,25', step: 'review' })
  expect(response.status).toBe(200)
  expect(await response.text()).toContain('USD 1234,75')
})

for (const [label, fields] of [['purchase', draft], ['correction', correction]]) {
  test(`${label} review shows effects and captures current preconditions before saving`, async () => {
    const response = await submit({ ...fields, step: 'review' })
    const html = await response.text()
    expect(response.status).toBe(200)
    expect(html).toContain('Business card')
    expect(html).toContain('Office supplier')
    expect(html).toContain('USD 45.00')
    expect(html).toContain(label === 'purchase' ? 'USD 57.50' : 'USD 32.50')
    expect(html).toContain('2026-12-11')
    expect(html).toContain('100.00 USD')
    expect(html).toContain('12.50 USD')
    expect(html).toContain('receipt-1')
    expect(html).toContain(label === 'purchase' ? 'increases card liability' : 'reduces card liability')
    expect(requests.filter(request => request.method === 'POST')).toHaveLength(0)
    const reviewed = hiddenFields(html)
    expect(reviewed.expectedOutstandingMinor).toBe('10000')
    expect(reviewed.expectedCardRevision).toBe('7')
    expect(reviewed.operationKey).toBe('operation-1')
    const saved = await submit({ ...reviewed, step: 'confirm' })
    expect(saved.status).toBe(303)
    expect(saved.headers.get('location')).toBe('/workspaces/1/finance/payables/bill-1?saved=1')
    const sent = requests.at(-1)
    expect(sent.path).toBe(label === 'purchase'
      ? '/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases'
      : '/_internal/ui/v1/workspaces/1/finance/payables/bill-1/card-purchases/purchase-1/corrections')
    expect(JSON.parse(sent.body)).toEqual(label === 'purchase'
      ? { cardId: 'card-1', amount: '12.50', currency: 'USD', effectiveOn: '2026-12-10', reference: 'receipt-1', reason: 'Travel expense', operationKey: 'operation-1', expectedOutstandingMinor: '10000', expectedCardRevision: 7 }
      : { effectiveOn: '2026-12-10', reason: 'Wrong purchase', operationKey: 'operation-1', expectedOutstandingMinor: '10000', expectedCardRevision: 7 })
  })

  test(`${label} conflict retains the draft for editing and review`, async () => {
    postOutcome = 409
    const response = await submit({ ...fields, expectedOutstandingMinor: '10000', expectedCardRevision: '7', step: 'confirm' })
    const html = await response.text()
    expect(response.status).toBe(409)
    expect(html).toContain('draft')
    expect(html).toContain(`value="${fields.reason}"`)
    expect(html).toContain(`value="${fields.effectiveOn}"`)
    if (label === 'purchase') {
      expect(html).toContain('value="12.50"')
      expect(html).toContain('value="receipt-1"')
    } else {
      expect(html).toContain('value="purchase-1"')
    }
    expect(html).toContain('value="review"')
    expect(hiddenFields(html).operationKey).toBe('operation-1')
  })

  test(`${label} unknown result retries the identical request`, async () => {
    postOutcome = label === 'purchase' ? 503 : 'network'
    const response = await submit({ ...fields, expectedOutstandingMinor: '10000', expectedCardRevision: '7', step: 'confirm' })
    const html = await response.text()
    expect(response.status).toBe(502)
    expect(html).toContain('result is unknown')
    expect(html).toContain('value="confirm"')
    const original = requests.at(-1)
    postOutcome = 201
    const retried = await submit({ ...hiddenFields(html), step: 'confirm' })
    expect(retried.status).toBe(303)
    expect(requests.at(-1)).toEqual(original)
  })
}

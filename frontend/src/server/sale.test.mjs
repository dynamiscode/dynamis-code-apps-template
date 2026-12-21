import { beforeEach, describe, expect, mock, test } from 'bun:test'

const requests = []
let previewStatus = 200
let previewCode = ''
let confirmStatus = 200
let problemCode = ''
let stockStatus = 200
let canSell = true
let canReceipt = true
let historySales = []
const receipt = { id: 'receipt-1', accountId: 'account', accountName: 'Cash', directId: 'direct-1', movementId: 'movement-r1', transactionId: 'txn-1', amountMinor: '500', currency: 'USD', currencyDecimals: 2, effectiveOn: '2026-12-10', paymentMethod: 'cash', supportReference: 'POS-1', correctionOf: '' }
const paidSale = { id: 'sale-1', movementId: 'movement-1', correctionOf: '', quantity: 1, agreedPriceMinor: '500', totalMinor: '500', saleValueMinor: '500', marginMinor: '300', costAmounts: [{ currency: 'USD', currencyDecimals: 2, amountMinor: '200' }], currency: 'USD', currencyDecimals: 2, effectiveOn: '2026-12-10', reason: 'Counter sale', supportReference: 'POS-1', hasReceipt: true, receipt }
const draft = { priceId: 'price', quantity: '1', agreedPrice: '5.00', currency: 'USD', effectiveOn: '2026-12-10', reason: 'Counter sale', saleId: '', recordReceipt: false, accountId: '', paymentMethod: '', supportReference: '' }

mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: () => {} }))
mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
  readProblem: async (response) => response.json().catch(() => null),
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST' && request.path.endsWith('/sales/preview')) {
      if (previewStatus !== 200) return Response.json({ code: previewCode }, { status: previewStatus })
      const body = JSON.parse(request.body)
      if (body.agreedPrice === '0.00') return Response.json({ sale: { ...paidSale, id: '', movementId: '', totalMinor: '0', saleValueMinor: '0', marginMinor: '-200', hasReceipt: false, receipt: null }, stock: { unit: 'units', quantity: 8, threshold: null, revision: 4 } })
      return Response.json({ sale: { ...paidSale, id: '', movementId: '', receipt: { ...receipt, id: '', directId: '', movementId: '', transactionId: '' } }, stock: { unit: 'units', quantity: 9, threshold: null, revision: 3 } })
    }
    if (request.method === 'POST' && request.path.endsWith('/sales')) {
      if (confirmStatus !== 200) return Response.json({ code: problemCode }, { status: confirmStatus })
      const body = JSON.parse(request.body)
      return Response.json({ sale: body.recordReceipt ? paidSale : { ...paidSale, hasReceipt: false, receipt: null }, stock: { unit: 'units', quantity: 9, threshold: null, revision: 3 } })
    }
    if (request.method === 'POST' && request.path.endsWith('/corrections')) return Response.json({ sale: { ...paidSale, id: 'correction-1', movementId: 'movement-2', correctionOf: 'sale-1', effectiveOn: '2026-12-12', reason: 'Customer return', receipt: { ...receipt, id: 'receipt-2', directId: 'direct-2', movementId: 'movement-r2', amountMinor: '-500', effectiveOn: '2026-12-12', correctionOf: 'receipt-1' } }, stock: { unit: 'units', quantity: 10, threshold: null, revision: 5 } })
    if (request.path.endsWith('/stock')) return stockStatus === 200 ? Response.json({ canEnable: false, canAdjust: false, stock: { unit: 'units', quantity: 10, threshold: null, revision: 2 } }) : new Response(null, { status: stockStatus })
    if (request.path.endsWith('/catalog/context')) return Response.json({ entries: [{ id: 'item', name: 'Coffee', archived: false, revision: 1, prices: [{ id: 'price', mode: 'fixed', amount: '5.00', currency: 'USD', variant: 'Default', eligibility: '', revision: 1 }] }], currencies: [{ code: 'USD', decimals: 2, default: true }] })
    if (request.path.includes('/settings/transactions/payment-methods')) return Response.json({ methods: [{ id: 'cash', name: 'cash', enabled: true }] })
    if (request.path.includes('/finance/accounts')) return Response.json({ accounts: [{ id: 'account', name: 'Cash', currency: 'USD', balance: '10.00', balanceMinor: '1000', archived: false }], canRead: true, canCreate: false, page: 1, hasNext: false })
    if (request.path.endsWith('/sales')) return Response.json({ sales: historySales, canSell, canCorrect: true, canReceipt })
    return new Response(null, { status: 404 })
  },
}))
const { loadSaleContext, reviewSale, confirmSale } = await import('./sale')
const context = { session: 'session', csrfCookie: 'token', origin: 'https://example.test', requestId: 'r1' }

beforeEach(() => { requests.length = 0; previewStatus = 200; previewCode = ''; confirmStatus = 200; problemCode = ''; stockStatus = 200; canSell = true; canReceipt = true; historySales = [] })

describe('sale server functions', () => {
  test('immediate receipt review shows authorized value, cost, margin and confirmation sends meta', async () => {
    const input = { ...draft, recordReceipt: true, accountId: 'account', paymentMethod: 'cash', supportReference: 'POS-1' }
    const review = await reviewSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, draft: input, csrf: 'token', locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.details).toContainEqual(['Sale value', '5.00 USD'])
    expect(review.review.details).toContainEqual(['FIFO inventory cost', '2.00 USD'])
    expect(review.review.details).toContainEqual(['Gross margin', '3.00 USD'])
    expect(review.review.meta).toEqual({ expectedRevision: 2, expectedPriceRevision: 1, currency: 'USD', recordReceipt: true })
    expect(requests.filter(item => item.method === 'POST').map(item => item.path)).toEqual(['/_internal/ui/v1/workspaces/1/catalog/item/sales/preview'])
    const confirmed = await confirmSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, saleId: '', csrf: 'token', draft: input, meta: review.review.meta, operationKey: 'operation-key', locale: 'en' } })
    expect(confirmed.ok).toBe(true)
    expect(confirmed.sale.receipt).toEqual({ accountId: 'account', movementId: 'movement-r1' })
    expect(JSON.parse(requests.findLast(item => item.method === 'POST').body)).toEqual({ priceId: 'price', quantity: 1, agreedPrice: '5.00', currency: 'USD', effectiveOn: '2026-12-10', reason: 'Counter sale', expectedRevision: 2, expectedPriceRevision: 1, recordReceipt: true, accountId: 'account', paymentMethod: 'cash', supportReference: 'POS-1', operationKey: 'operation-key' })
  })

  test('zero-price receipt review clears receipt fields and unpaid confirm omits receipt data', async () => {
    const input = { ...draft, agreedPrice: '0.00', reason: 'Complimentary', recordReceipt: true, accountId: 'account', paymentMethod: 'cash' }
    const review = await reviewSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, draft: input, csrf: 'token', locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.meta.recordReceipt).toBe(false)
    expect(review.review.details).toContainEqual(['Payment', 'Unpaid sale (no receipt)'])
    expect(JSON.parse(requests.find(item => item.method === 'POST').body).recordReceipt).toBe(false)
    await confirmSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, saleId: '', csrf: 'token', draft: input, meta: review.review.meta, operationKey: 'operation-key', locale: 'en' } })
    expect(JSON.parse(requests.findLast(item => item.method === 'POST').body)).toMatchObject({ recordReceipt: false, accountId: '', paymentMethod: '' })
  })

  test('stale conflict preserves draft and unknown confirmation is retryable', async () => {
    previewStatus = 409
    previewCode = 'stock-conflict'
    const stale = await reviewSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, draft, csrf: 'token', locale: 'en' } })
    expect(stale.status).toBe(409)
    expect(stale.field).toBe('quantity')
    expect(requests.some(item => item.method === 'POST' && item.path.endsWith('/sales'))).toBe(false)
    previewStatus = 200; previewCode = ''
    const review = await reviewSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, draft, csrf: 'token', locale: 'en' } })
    confirmStatus = 503
    const unknown = await confirmSale({ context, data: { workspaceId: 1, entryId: 'item', correction: false, saleId: '', csrf: 'token', draft, meta: review.review.meta, operationKey: 'operation-key', locale: 'en' } })
    expect(unknown.unknown).toBe(true)
    expect(unknown.status).toBe(503)
  })

  test('correction review and confirmation use the correction path and body', async () => {
    historySales = [paidSale]
    const correctionDraft = { ...draft, saleId: 'sale-1', quantity: '', agreedPrice: '', priceId: '', effectiveOn: '2026-12-12', reason: 'Customer return' }
    const review = await reviewSale({ context, data: { workspaceId: 1, entryId: 'item', correction: true, draft: correctionDraft, csrf: 'token', locale: 'en' } })
    expect(review.status).toBe(200)
    expect(review.review.details).toContainEqual(['Original unit price', '5.00 USD'])
    expect(review.review.details).toContainEqual(['Receipt reversal', 'Compensating reversal recorded'])
    expect(requests.some(item => item.method === 'POST')).toBe(false)
    const confirmed = await confirmSale({ context, data: { workspaceId: 1, entryId: 'item', correction: true, saleId: 'sale-1', csrf: 'token', draft: correctionDraft, meta: review.review.meta, operationKey: 'operation-key', locale: 'en' } })
    expect(confirmed.ok).toBe(true)
    expect(confirmed.sale.receipt).toEqual({ accountId: 'account', movementId: 'movement-r2' })
    const post = requests.find(item => item.method === 'POST')
    expect(post.path).toBe('/_internal/ui/v1/workspaces/1/catalog/item/sales/sale-1/corrections')
    expect(JSON.parse(post.body)).toEqual({ effectiveOn: '2026-12-12', reason: 'Customer return', expectedRevision: 2, operationKey: 'operation-key' })
  })

  test('permission denial prevents loading sale context', async () => {
    stockStatus = 403
    const denied = await loadSaleContext({ context, data: { workspaceId: 1, entryId: 'item', saleId: '', correction: false, locale: 'en' } })
    expect(denied.status).toBe(403)
  })
})

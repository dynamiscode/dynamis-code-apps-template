import { expect, mock, test } from 'bun:test'
import { chromium } from 'playwright'

let previewStatus = 200
let previewCode = ''
let confirmStatus = 200
let problemCode = ''
let stockStatus = 200
let canSell = true
let canReceipt = true
let historySales = []
const requests = []
const receipt = { id: 'receipt-1', accountId: 'account', accountName: 'Cash', directId: 'direct-1', movementId: 'movement-r1', transactionId: 'txn-1', amountMinor: '500', currency: 'USD', currencyDecimals: 2, effectiveOn: '2026-12-10', paymentMethod: 'cash', supportReference: 'POS-1', correctionOf: '' }
const paidSale = { id: 'sale-1', movementId: 'movement-1', correctionOf: '', quantity: 1, agreedPriceMinor: '500', totalMinor: '500', saleValueMinor: '500', marginMinor: '300', costAmounts: [{ currency: 'USD', currencyDecimals: 2, amountMinor: '200' }], currency: 'USD', currencyDecimals: 2, effectiveOn: '2026-12-10', reason: 'Counter sale', supportReference: 'POS-1', hasReceipt: true, receipt }
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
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
      if (body.agreedPrice === '0.00' || !body.recordReceipt) return Response.json({ sale: { ...paidSale, totalMinor: body.agreedPrice === '0.00' ? '0' : '500', saleValueMinor: body.agreedPrice === '0.00' ? '0' : '500', marginMinor: body.agreedPrice === '0.00' ? '-200' : '300', hasReceipt: false, receipt: null }, stock: { unit: 'units', quantity: 9, threshold: null, revision: 3 } })
      return Response.json({ sale: paidSale, stock: { unit: 'units', quantity: 9, threshold: null, revision: 3 } })
    }
    if (request.method === 'POST' && request.path.endsWith('/corrections')) return Response.json({ sale: { ...paidSale, id: 'correction-1', movementId: 'movement-2', correctionOf: 'sale-1', effectiveOn: '2026-12-12', reason: 'Customer return', receipt: { ...receipt, id: 'receipt-2', directId: 'direct-2', movementId: 'movement-r2', amountMinor: '-500', effectiveOn: '2026-12-12', correctionOf: 'receipt-1' } }, stock: { unit: 'units', quantity: 10, threshold: null, revision: 5 } })
    if (request.method === 'GET' && request.path.includes('/shell-context')) return Response.json({ user: { theme: 'dark' } })
    if (request.method === 'GET' && request.path.endsWith('/stock')) return stockStatus === 200 ? Response.json({ canEnable: false, canAdjust: false, stock: { unit: 'units', quantity: 10, threshold: null, revision: 2 }, movements: [], purchases: [], canPurchase: false, canReadPurchases: false }) : new Response(null, { status: stockStatus })
    if (request.method === 'GET' && request.path.endsWith('/catalog/context')) return Response.json({ entries: [{ id: 'item', name: 'Coffee', archived: false, revision: 1, prices: [{ id: 'price', mode: 'fixed', amount: '5.00', currency: 'USD', variant: 'Default', eligibility: '', revision: 1 }] }], currencies: [{ code: 'USD', decimals: 2, default: true }] })
    if (request.method === 'GET' && request.path.includes('/settings/transactions/payment-methods')) return Response.json({ methods: [{ id: 'cash', name: 'Cash', enabled: true }] })
    if (request.method === 'GET' && request.path.includes('/finance/accounts')) return Response.json({ accounts: [{ id: 'account', name: 'Cash', currency: 'USD', balance: '10.00', balanceMinor: '1000', movementVersion: '', openingAmount: '0', openingOn: '2020-01-01', openingReference: 'Opening', archived: false, revision: 1 }], currencies: [{ Code: 'USD', Decimals: 2, Default: true }], canRead: true, canCreate: false, locale: 'en', page: 1, hasNext: false })
    if (request.method === 'GET' && request.path.endsWith('/sales')) return Response.json({ sales: historySales, canSell, canCorrect: true, canReceipt })
    return new Response(null, { status: 404 })
  },
}))
const { handleSaleMutation } = await import('./sale-native')
const fields = { csrf: 'token', locale: 'en', entry: 'item', operationKey: 'operation-key', priceId: 'price', quantity: '1', agreedPrice: '5.00', currency: 'USD', effectiveOn: '2026-12-10', reason: 'Counter sale', expectedRevision: '2', expectedPriceRevision: '1' }
const submit = extra => { const form = new FormData(); for (const [key, value] of Object.entries({ ...fields, ...extra })) form.set(key, value); return handleSaleMutation(new Request('https://example.test/workspaces/1/catalog', { method: 'POST', headers: { origin: 'https://example.test' } }), '1', form) }

test('immediate receipt review shows authorized value, cost, margin, stock and account before confirmation', async () => {
  requests.length = 0
  previewStatus = 200
  const input = { action: 'sale-review', recordReceipt: '1', accountId: 'account', paymentMethod: 'cash', supportReference: 'POS-1' }
  const review = await submit(input)
  expect(review.status).toBe(200)
  const html = await review.text()
  expect(html).toContain('data-theme="brand-dark"')
  expect(html).toContain('Sale value')
  expect(html).toContain('5.00 USD')
  expect(html).toContain('FIFO inventory cost')
  expect(html).toContain('2.00 USD')
  expect(html).toContain('Gross margin')
  expect(html).toContain('3.00 USD')
  expect(html).toContain('Resulting stock')
  expect(html).toContain('9 units')
  expect(html).toContain('Receipt account')
  expect(html).toContain('Cash (USD)')
  expect(html).toContain('Record immediate receipt')
  expect(html).toContain('not proof of bank settlement')
  expect(html).toContain('Reason</dt><dd>Counter sale')
  expect(requests.filter(item => item.method === 'POST').map(item => item.path)).toEqual(['/_internal/ui/v1/workspaces/1/catalog/item/sales/preview'])
  expect(JSON.parse(requests.find(item => item.method === 'POST').body)).toEqual({ priceId: 'price', quantity: 1, agreedPrice: '5.00', currency: 'USD', effectiveOn: '2026-12-10', reason: 'Counter sale', expectedRevision: 2, expectedPriceRevision: 1, recordReceipt: true, accountId: 'account', paymentMethod: 'cash', supportReference: 'POS-1' })
  const confirmed = await submit({ ...input, action: 'sale-confirm', expectedRevision: '2' })
  const success = await confirmed.text()
  expect(confirmed.status).toBe(200)
  expect(success).toContain('Sale and immediate receipt recorded')
  expect(success).toContain('not bank settlement evidence')
  expect(success).toContain('/finance/accounts/account#movement-movement-r1')
  expect(success).toContain('View stock movement')
  const post = requests.findLast(item => item.method === 'POST')
  expect(post.path).toBe('/_internal/ui/v1/workspaces/1/catalog/item/sales')
  expect(JSON.parse(post.body)).toEqual({ priceId: 'price', quantity: 1, agreedPrice: '5.00', currency: 'USD', effectiveOn: '2026-12-10', reason: 'Counter sale', expectedRevision: 2, expectedPriceRevision: 1, recordReceipt: true, accountId: 'account', paymentMethod: 'cash', supportReference: 'POS-1', operationKey: 'operation-key' })
})

test('unpaid and zero-price sales leave no receipt and clear receipt fields', async () => {
  requests.length = 0
  const unpaidReview = await submit({ action: 'sale-review', recordReceipt: '', accountId: 'account', paymentMethod: 'cash' })
  const unpaidHTML = await unpaidReview.text()
  expect(unpaidReview.status).toBe(200)
  expect(unpaidHTML).toContain('Unpaid sale (no receipt)')
  expect(unpaidHTML).toContain('No receipt is recorded')
  expect(JSON.parse(requests.find(item => item.method === 'POST').body)).toMatchObject({ recordReceipt: false, accountId: '', paymentMethod: '' })
  const unpaidConfirm = await submit({ action: 'sale-confirm', recordReceipt: '', accountId: 'account', paymentMethod: 'cash' })
  expect((await unpaidConfirm.text())).toContain('Sale recorded without a receipt. No payment was recorded.')
  expect(JSON.parse(requests.findLast(item => item.method === 'POST').body)).toMatchObject({ recordReceipt: false, accountId: '', paymentMethod: '' })
  requests.length = 0
  const zeroReview = await submit({ action: 'sale-review', agreedPrice: '0.00', reason: 'Complimentary', recordReceipt: '1', accountId: 'account', paymentMethod: 'cash' })
  const zeroHTML = await zeroReview.text()
  expect(zeroReview.status).toBe(200)
  expect(zeroHTML).toContain('Unpaid sale (no receipt)')
  expect(zeroHTML).toContain('-2.00 USD')
  expect(JSON.parse(requests.find(item => item.method === 'POST').body)).toMatchObject({ recordReceipt: false, agreedPrice: '0.00' })
  const zeroConfirm = await submit({ action: 'sale-confirm', agreedPrice: '0.00', reason: 'Complimentary', recordReceipt: '1', accountId: 'account', paymentMethod: 'cash' })
  const zeroSuccess = await zeroConfirm.text()
  expect(zeroSuccess).toContain('Sale recorded without a receipt. No payment was recorded.')
  expect(zeroSuccess).not.toContain('/finance/accounts/')
})

test('insufficient stock and stale conflicts preserve the draft for recovery', async () => {
  requests.length = 0
  const insufficient = await submit({ action: 'sale-review', quantity: '11' })
  const insufficientHTML = await insufficient.text()
  expect(insufficient.status).toBe(422)
  expect(insufficientHTML).toContain('Enter a quantity available in stock')
  expect(insufficientHTML).toContain('value="11"')
  expect(insufficientHTML).toContain('value="operation-key"')
  expect(requests.some(item => item.method === 'POST')).toBe(false)
  previewStatus = 409
  previewCode = 'stock-conflict'
  const stale = await submit({ action: 'sale-review' })
  const staleHTML = await stale.text()
  expect(stale.status).toBe(409)
  expect(staleHTML).toContain('Stock, the listed price or related records changed')
  expect(staleHTML).toContain('role="alert" tabindex="-1" autofocus')
  expect(staleHTML).toContain('value="Counter sale"')
  expect(staleHTML).toContain('value="operation-key"')
  expect(requests.some(item => item.method === 'POST' && item.path.endsWith('/sales'))).toBe(false)
  previewStatus = 200
  previewCode = ''
})

test('permission denial and restricted receipt access preserve the draft', async () => {
  stockStatus = 403
  const unavailable = await submit({ action: 'sale-start' })
  const unavailableHTML = await unavailable.text()
  expect(unavailable.status).toBe(403)
  expect(unavailableHTML).toContain('Sale unavailable')
  expect(unavailableHTML).toContain('value="operation-key"')
  stockStatus = 200
  canReceipt = false
  const restricted = await submit({ action: 'sale-start' })
  const restrictedHTML = await restricted.text()
  expect(restricted.status).toBe(200)
  expect(restrictedHTML).toContain('Immediate receipt is unavailable for your permissions or workspace setup')
  expect(restrictedHTML).not.toContain('name="recordReceipt"')
  canReceipt = true
})

test('unknown result keeps the draft and retries the same confirmation identity', async () => {
  requests.length = 0
  confirmStatus = 503
  const result = await submit({ action: 'sale-confirm', recordReceipt: '1', accountId: 'account', paymentMethod: 'cash', supportReference: 'POS-1' })
  const html = await result.text()
  expect(result.status).toBe(503)
  expect(html).toContain('Result unknown')
  expect(html).toContain('Retry the same request')
  expect(html).toContain('value="operation-key"')
  expect(html).toContain('value="account"')
  expect(html).toContain('value="sale-confirm"')
  confirmStatus = 200
})

test('correction review and confirmation link the compensating receipt reversal', async () => {
  historySales = [paidSale]
  requests.length = 0
  const input = { action: 'sale-correction-review', saleId: 'sale-1', effectiveOn: '2026-12-12', reason: 'Customer return' }
  const review = await submit(input)
  const reviewHTML = await review.text()
  expect(review.status).toBe(200)
  expect(reviewHTML).toContain('Original unit price')
  expect(reviewHTML).toContain('5.00 USD')
  expect(reviewHTML).toContain('Compensating reversal recorded')
  expect(reviewHTML).toContain('Gross margin')
  expect(reviewHTML).toContain('3.00 USD')
  expect(reviewHTML).not.toContain('name="recordReceipt"')
  expect(requests.filter(item => item.method === 'POST')).toEqual([])
  const confirmed = await submit({ ...input, action: 'sale-correction-confirm' })
  const success = await confirmed.text()
  expect(confirmed.status).toBe(200)
  expect(success).toContain('Sale canceled with a compensating stock and cost movement')
  expect(success).toContain('/finance/accounts/account#movement-movement-r2')
  expect(success).toContain('View account reversal')
  const post = requests.find(item => item.method === 'POST')
  expect(post.path).toBe('/_internal/ui/v1/workspaces/1/catalog/item/sales/sale-1/corrections')
  expect(JSON.parse(post.body)).toEqual({ effectiveOn: '2026-12-12', reason: 'Customer return', expectedRevision: 2, operationKey: 'operation-key' })
  historySales = []
})

test('native sale form supports keyboard receipt choice without JavaScript on a narrow screen', async () => {
  const html = await (await submit({ action: 'sale-start' })).text()
  const browser = await chromium.launch({ headless: true })
  try {
    const context = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 640 } })
    const page = await context.newPage()
    await page.setContent(html)
    await page.getByLabel('Whole units').focus()
    await page.keyboard.type('1')
    await page.getByLabel('Agreed unit price').focus()
    await page.keyboard.type('5.00')
    await page.getByLabel('Record immediate receipt').focus()
    await page.keyboard.press('Space')
    expect(await page.getByLabel('Record immediate receipt').isChecked()).toBe(true)
    await page.getByLabel('Receipt account').focus()
    await page.keyboard.press('ArrowDown')
    await page.getByLabel('Payment method').focus()
    await page.keyboard.press('ArrowDown')
    await page.getByLabel('Support reference (optional)').focus()
    await page.keyboard.type('POS-1')
    expect(await page.getByLabel('Support reference (optional)').inputValue()).toBe('POS-1')
    await page.getByRole('button', { name: 'Review' }).focus()
    await page.keyboard.press('Enter').catch(() => {})
  } finally {
    await browser.close()
  }
})

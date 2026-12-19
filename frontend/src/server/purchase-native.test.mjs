import { expect, mock, test } from 'bun:test'

let postStatus = 201
let problemCode = ''
let theme = 'dark'
let supplierData = { canRead: true, canCreate: false, suppliers: [{ id: 'supplier', name: 'Supplier', archived: false }] }
let categoryData = { canRead: true, canCreate: false, categories: [{ id: 'category', name: 'Supplies', archived: false }] }
const requests = []
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') return postStatus === 201 ? Response.json({ purchaseId: 'purchase', payableId: 'bill', accountMovementId: '' }, { status: 201 }) : Response.json({ code: problemCode }, { status: postStatus })
    if (request.path.includes('/shell-context')) return Response.json({ user: { theme } })
    if (request.path.endsWith('/stock')) return Response.json({ canAdjust: false, canPurchase: true, stock: { unit: 'item', quantity: 3, revision: 4 } })
    if (request.path.endsWith('/suppliers')) return Response.json(supplierData)
    if (request.path.endsWith('/currencies')) return Response.json({ canRead: true, currencies: [{ code: 'USD', decimals: 2, legacy: false }] })
    if (request.path.endsWith('/categories')) return Response.json(categoryData)
    return new Response(null, { status: 403 })
  },
}))
const { handlePurchaseMutation } = await import('./purchase-native')
const fields = { csrf: 'token', locale: 'en', entry: 'item', operationKey: 'purchase-key', supplierId: 'supplier', quantity: '3', unitCost: '90071992547409.93', currency: 'USD', effectiveOn: '2026-12-10', dueOn: '2026-12-20', categoryId: 'category', reference: 'invoice 123' }
const request = () => new Request('https://example.test/workspaces/1/catalog', { method: 'POST', headers: { origin: 'https://example.test' } })
const submit = extra => handlePurchaseMutation(request(), '1', formDataFrom({ ...fields, ...extra }))
function formDataFrom(values) { const form = new FormData(); for (const [key, value] of Object.entries(values)) form.set(key, value); return form }

test('credit review shows exact total without account access and confirmation links the bill', async () => {
  requests.length = 0
  postStatus = 201
  const review = await submit({ action: 'purchase-review' })
  const html = await review.text()
  expect(html).toContain('270215977642229.79 USD')
  expect(html).toContain('value="4"')
  expect(requests.some(item => item.method === 'POST')).toBe(false)
  const result = await submit({ action: 'purchase-confirm', expectedRevision: '4' })
  const success = await result.text()
  expect(success).toContain('/finance/payables/bill')
  expect(success).toContain('<dd>3</dd>')
  expect(success).toContain('<dd>90071992547409.93 USD</dd>')
  expect(JSON.parse(requests.findLast(item => item.method === 'POST').body).unitCost).toBe(fields.unitCost)
})

test('rejected backdated purchase preserves draft and explains the reason requirement', async () => {
  postStatus = 422
  const result = await submit({ action: 'purchase-confirm', expectedRevision: '4' })
  const html = await result.text()
  expect(html).toContain('A backdated purchase requires a reason')
  expect(html).toContain('value="90071992547409.93"')
  expect(html).toContain('value="purchase-key"')
})

test('purchase error preserves the selected theme and restricts stylesheet sources', async () => {
  const result = await submit({ action: 'purchase-review', dueOn: '2026-12-09' })
  const html = await result.text()
  expect(html).toContain('data-theme="brand-dark"')
  expect(html).toContain('/workspaces/1/engagements/actions/recovery-style')
  expect(result.headers.get('content-security-policy')).toContain("style-src 'self'")
  expect(result.headers.get('content-security-policy')).not.toContain("'unsafe-inline'")
  theme = 'light'
  const light = await (await submit({ action: 'purchase-review', dueOn: '2026-12-09' })).text()
  expect(light).toContain('data-theme="brand-light"')
  theme = 'dark'
})

test('invalid credit due date focuses an actionable error without losing the draft', async () => {
  const result = await submit({ action: 'purchase-review', dueOn: '2026-12-09' })
  const html = await result.text()
  expect(result.status).toBe(422)
  expect(html).toContain('Credit due date must be on or after the purchase date')
  expect(html).toContain('role="alert" tabindex="-1" autofocus')
  expect(html).toContain('href="#dueOn"')
  expect(html).toContain('value="2026-12-09"')
  expect(html).toContain('value="purchase-key"')
})

test('insufficient funds is distinct from other purchase errors', async () => {
  postStatus = 422
  problemCode = 'purchase-insufficient-funds'
  const result = await submit({ action: 'purchase-confirm', dueOn: '', accountId: 'account', paymentMethod: 'cash', expectedRevision: '4' })
  const html = await result.text()
  expect(result.status).toBe(422)
  expect(html).toContain('insufficient funds on the purchase date or a later date')
  expect(html).toContain('role="alert" tabindex="-1" autofocus')
  expect(html).toContain('href="#accountId"')
  expect(html).toContain('value="account"')
  expect(html).toContain('value="purchase-key"')
  problemCode = ''
  const generic = await (await submit({ action: 'purchase-confirm', expectedRevision: '4' })).text()
  expect(generic).not.toContain('insufficient funds')
})

test('missing prerequisites provide authorized create links and preserve the draft on refresh', async () => {
  supplierData = { canRead: true, canCreate: true, suppliers: [] }
  categoryData = { canRead: true, canCreate: false, categories: [] }
  const html = await (await submit({ action: 'purchase-edit' })).text()
  expect(html).toContain('/finance/suppliers/new" target="_blank"')
  expect(html).not.toContain('/settings/transactions/categories" target="_blank"')
  expect(html).toContain('Ask someone with permission to create one')
  expect(html).toContain('value="purchase-edit" formnovalidate')
  expect(html).toContain('value="90071992547409.93"')
  categoryData = { canRead: true, canCreate: true, categories: [] }
  supplierData = { canRead: true, canCreate: false, suppliers: [] }
  const other = await (await submit({ action: 'purchase-edit' })).text()
  expect(other).not.toContain('/finance/suppliers/new" target="_blank"')
  expect(other).toContain('/settings/transactions/categories" target="_blank"')
  supplierData = { canRead: true, canCreate: false, suppliers: [{ id: 'supplier', name: 'Supplier', archived: false }] }
  categoryData = { canRead: true, canCreate: false, categories: [{ id: 'category', name: 'Supplies', archived: false }] }
})

test('zero unit cost cannot reach purchase review', async () => {
  const result = await submit({ action: 'purchase-review', unitCost: '0' })
  const html = await result.text()
  expect(result.status).toBe(422)
  expect(html).toContain('Enter a positive unit cost')
  expect(html).toContain('href="#unitCost"')
})

test('unknown outcome preserves the operation and confirmed draft for identical retry', async () => {
  postStatus = 503
  const result = await submit({ action: 'purchase-confirm', expectedRevision: '4' })
  const html = await result.text()
  expect(html).toContain('result is unknown')
  expect(html).toContain('value="purchase-key"')
  expect(html).toContain('value="90071992547409.93"')
  expect(html).toContain('value="purchase-confirm"')
})

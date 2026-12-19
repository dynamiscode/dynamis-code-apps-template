import { expect, mock, test } from 'bun:test'

let postStatus = 201
const requests = []
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') return postStatus === 201 ? Response.json({ purchaseId: 'purchase', payableId: 'bill', accountMovementId: '' }, { status: 201 }) : new Response(null, { status: postStatus })
    if (request.path.endsWith('/stock')) return Response.json({ canAdjust: false, canPurchase: true, stock: { unit: 'item', quantity: 3, revision: 4 } })
    if (request.path.endsWith('/suppliers')) return Response.json({ canRead: true, suppliers: [{ id: 'supplier', name: 'Supplier', archived: false }] })
    if (request.path.endsWith('/currencies')) return Response.json({ canRead: true, currencies: [{ code: 'USD', decimals: 2, legacy: false }] })
    if (request.path.endsWith('/categories')) return Response.json({ canRead: true, categories: [{ id: 'category', name: 'Supplies', archived: false }] })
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
  expect(JSON.parse(requests.at(-1).body).unitCost).toBe(fields.unitCost)
})

test('rejected backdated purchase preserves draft and explains the reason requirement', async () => {
  postStatus = 422
  const result = await submit({ action: 'purchase-confirm', expectedRevision: '4' })
  const html = await result.text()
  expect(html).toContain('A backdated purchase requires a reason')
  expect(html).toContain('value="90071992547409.93"')
  expect(html).toContain('value="purchase-key"')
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

import { expect, mock, test } from 'bun:test'

const requests = []
let status = 201
let categoriesDenied = false
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: handler => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') return status === 201 ? Response.json({ id: 'movement', transactionId: 'transaction' }, { status }) : Response.json({}, { status })
    if (request.path.endsWith('/payment-methods')) return Response.json({ methods: [{ id: 'cash', name: 'Cash', enabled: true }] })
    if (request.path.endsWith('/categories')) return categoriesDenied ? new Response(null, { status: 403 }) : Response.json({ categories: [{ id: 'supplies', name: 'Supplies', archived: false }] })
    return Response.json({ account: { name: 'Cash', balance: '$90,071,992,547,409.93', balanceMinor: '9007199254740993', movementVersion: '9007199254740995', currency: 'USD' }, movements: [{ id: 'original', description: 'Receipt', amount: '$12.50', direction: 'in', corrected: false }], canRecord: true, canCorrect: true })
  },
}))
const { handleMovementForm } = await import('./finance-movements')
const request = fields => new Request('https://example.test/workspaces/1', { method: 'POST', headers: { origin: 'https://example.test' }, body: new URLSearchParams({ csrf: 'token', operationKey: 'key', direction: 'in', amount: '12.50', effectiveOn: '2026-12-10', description: 'Receipt', receiptCategory: 'Sales', paymentMethod: 'cash', ...fields }) })

test('review retains exact precondition and confirmation records it unchanged', async () => {
  requests.length = 0
  status = 201
  const review = await handleMovementForm(request({ movementAction: 'review' }), '1', 'cash')
  const reviewHtml = await review.text()
  expect(reviewHtml).toContain('value="9007199254740993"')
  expect(reviewHtml).toContain('value="9007199254740995"')
  expect(requests.filter(item => item.method === 'POST')).toHaveLength(0)
  const result = await handleMovementForm(request({ movementAction: 'confirm', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }), '1', 'cash')
  expect(result.status).toBe(303)
  expect(JSON.parse(requests.at(-1).body).expectedBalanceMinor).toBe('9007199254740993')
  expect(JSON.parse(requests.at(-1).body).expectedRevision).toBe('9007199254740995')
  expect(JSON.parse(requests.at(-1).body).receiptCategory).toBe('Sales')
  expect(JSON.parse(requests.at(-1).body).categoryId).toBe('')
})

test('receipt review works without expense category access; expense remains denied', async () => {
  categoriesDenied = true
  try {
    const receipt = await handleMovementForm(request({ movementAction: 'review' }), '1', 'cash')
    expect(receipt.status).toBe(200)
    expect(await receipt.text()).toContain('Review movement')
    const expense = await handleMovementForm(request({ movementAction: 'review', direction: 'out', categoryId: 'supplies' }), '1', 'cash')
    expect(expense.status).toBe(403)
    expect(await expense.text()).toContain('Expense categories are unavailable')
  } finally {
    categoriesDenied = false
  }
})

test('expense review retains category and sends the expense category ID', async () => {
  status = 201
  const fields = { direction: 'out', categoryId: 'supplies', receiptCategory: '' }
  const review = await handleMovementForm(request({ ...fields, movementAction: 'review' }), '1', 'cash')
  expect(await review.text()).toContain('Supplies')
  const result = await handleMovementForm(request({ ...fields, movementAction: 'confirm', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }), '1', 'cash')
  expect(result.status).toBe(303)
  expect(JSON.parse(requests.at(-1).body).categoryId).toBe('supplies')
  expect(JSON.parse(requests.at(-1).body).receiptCategory).toBe('')
})

test('correction reviews original and preserves draft on stale balance', async () => {
  status = 409
  const fields = { movementId: 'original', reason: 'Wrong account', effectiveOn: '2026-12-11' }
  const review = await handleMovementForm(request({ ...fields, movementAction: 'review' }), '1', 'cash')
  const reviewHtml = await review.text()
  expect(reviewHtml).toContain('Correct Receipt')
  expect(reviewHtml).toContain('decrease this balance')
  const stale = await handleMovementForm(request({ ...fields, movementAction: 'confirm', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }), '1', 'cash')
  expect(stale.status).toBe(409)
  expect(await stale.text()).toContain('Wrong account')
  expect(requests.at(-1).path).toEndWith('/movements/original/corrections')
  expect(JSON.parse(requests.at(-1).body).expectedBalanceMinor).toBe('9007199254740993')
  expect(JSON.parse(requests.at(-1).body).expectedRevision).toBe('9007199254740995')
})

test('unknown result retains the same request and rejected amount retains the draft', async () => {
  status = 503
  const unknown = await handleMovementForm(request({ movementAction: 'confirm', expectedBalanceMinor: '9007199254740993', expectedRevision: '9007199254740995' }), '1', 'cash')
  const html = await unknown.text()
  expect(html).toContain('result is unknown')
  expect(html).toContain('9007199254740993')
  expect(html).toContain('9007199254740995')
  expect(html).toContain('Receipt')
  const invalid = await handleMovementForm(request({ movementAction: 'review', amount: '0' }), '1', 'cash')
  expect(invalid.status).toBe(422)
  expect(await invalid.text()).toContain('Receipt')
})

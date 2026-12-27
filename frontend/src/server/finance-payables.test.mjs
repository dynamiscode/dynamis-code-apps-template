import { expect, mock, test } from 'bun:test'

const context = { session: 'test', origin: 'https://example.test', csrfCookie: 'test' }
const payable = { supplierId: 's', amount: '100,00', outstanding: '100,00', outstandingMinor: '10000', currency: 'USD', documentNumber: 'INV-12' }
const payment = { id: 'p', accountId: 'a', amount: '40,00', effectiveOn: '2026-01-01' }
let allowed = true
mock.module('@tanstack/react-start', () => ({
  createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }),
}))
mock.module('./middleware', () => ({ sessionMiddleware: {} }))
mock.module('./session', () => ({ clearSessionCookies() {} }))
mock.module('./private-ui', () => ({
  publicOrigin: context.origin,
  loadAuthedGet: mock(),
  fetchAuthed: async (_, request) => {
    expect(request.method).toBe('GET')
    if (request.path.endsWith('/accounts/a')) return Response.json({ account: { name: 'Caja', balance: '100,00', currency: 'USD' } })
    if (request.path.endsWith('/suppliers/s')) return Response.json({ supplier: { name: 'Proveedor' } })
    const paid = request.path.endsWith('/paid')
    return Response.json({ payable: paid ? { ...payable, outstanding: '60,00', outstandingMinor: '6000' } : payable, canPay: allowed, canCorrect: allowed, payments: paid ? [payment] : [] })
  },
}))
const { submitPayable } = await import('./finance-payables')
const review = (amount, action = 'payment') => submitPayable({ context, data: {
  workspaceId: 1, id: action === 'payment' ? 'bill' : 'paid', action, step: 'review', locale: 'es', csrf: 'test',
  values: { paymentId: 'p', accountId: 'a', amount },
} })

test('partial payment and its correction identify the bill, account and resulting balance', async () => {
  const result = await review('40,00')
  expect(result.review.accountSummary).toContain('Caja')
  expect(result.review.details.map(row => row.value)).toEqual(expect.arrayContaining(['INV-12', '60,00 USD']))
  const correction = await review('', 'paymentCorrection')
  expect(correction.review.details.map(row => row.value)).toContain('100,00 USD')
})

test('invalid fractions, overpayments and revoked access stop before confirmation', async () => {
  for (const amount of ['0', '1,001', '100,01', '1.25']) {
    expect(await review(amount)).toMatchObject({ status: 'edit', statusCode: 422 })
  }
  allowed = false
  try { expect(await review('10')).toMatchObject({ status: 'edit', statusCode: 403 }) }
  finally { allowed = true }
})

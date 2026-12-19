import { expect, mock, test } from 'bun:test'

const requests = []
let status = 200
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: handler => handler, createServerFn: () => ({ middleware() { return this }, validator() { return this }, handler(fn) { return fn } }) }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
 mock.module('./middleware', () => ({ sessionMiddleware: {} }))
 mock.module('./session', () => ({ clearSessionCookies: () => {} }))
mock.module('./private-ui', () => ({
   publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
   loadAuthedGet: async () => ({ status: 'denied' }),
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'GET') return Response.json({ debt: { revision: 3, startOn: '2026-01-01', currency: 'USD' } })
    if (request.path.endsWith('/review')) return Response.json({ outstanding: 'USD 100.00', amount: 'USD 20.00', remaining: 'USD 80.00', currency: 'USD', movement: { movementId: 'm1', effectiveOn: '2026-02-01' } })
    return Response.json({ id: 7 }, { status })
  },
}))
const { handleDebtForm } = await import('./finance-debts')
const request = fields => new Request('https://example.test/workspaces/1', { method: 'POST', headers: { origin: 'https://example.test' }, body: new URLSearchParams({ csrf: 'token', locale: 'en', operationKey: 'same-key', revision: '3', ...fields }) })

test('installment review does not save and confirmation preserves the exact draft', async () => {
  requests.length = 0
  const fields = { formKind: 'installment', dueOn: '2026-03-01', principal: '12.34' }
  const review = await handleDebtForm(request({ ...fields, action: 'review' }), '1', '7')
  expect(review.status).toBe(200)
  expect(await review.text()).toContain('does not record a payment')
  expect(requests.filter(item => item.method === 'POST')).toHaveLength(0)
  status = 201
  const saved = await handleDebtForm(request({ ...fields, action: 'save' }), '1', '7')
  expect(saved.status).toBe(303)
  expect(JSON.parse(requests.at(-1).body)).toEqual({ dueOn: '2026-03-01', principal: '12.34', revision: 3, operationKey: 'same-key' })
})

test('invalid installment date and stale confirmation retain the draft', async () => {
  const invalid = await handleDebtForm(request({ formKind: 'installment', action: 'review', dueOn: '2026-02-30', principal: '12.34' }), '1', '7')
  expect(invalid.status).toBe(422)
  expect(await invalid.text()).toContain('12.34')
  status = 409
  const stale = await handleDebtForm(request({ formKind: 'installment', action: 'save', installmentId: '8', dueOn: '2026-03-01', principal: '12.34' }), '1', '7')
  expect(stale.status).toBe(409)
  expect(await stale.text()).toContain('12.34')
})

test('repayment review and confirmation retain explicit allocations', async () => {
  status = 201
  const fields = { movementId: 'm1', amount: '20.00', 'allocation-8': '5.25', 'allocation-9': '' }
  const review = await handleDebtForm(request({ ...fields, action: 'review' }), '1', '7')
  const html = await review.text()
  expect(html).toContain('5.25')
  expect(html).toContain('<dd>USD 100.00</dd>')
  expect(html).toContain('<dd>USD 20.00</dd>')
  expect(html).toContain('<dd>USD 80.00</dd>')
  await handleDebtForm(request({ ...fields, action: 'save' }), '1', '7')
  expect(JSON.parse(requests.at(-1).body).allocations).toEqual([{ installmentId: 8, amount: '5.25' }])
})

test('allocation correction submits replacement and retains draft on conflict', async () => {
  status = 409
  const result = await handleDebtForm(request({ formKind: 'allocation', repaymentId: '11', action: 'save', reason: 'Wrong installment', 'allocation-8': '5.25' }), '1', '7')
  expect(result.status).toBe(409)
  expect(await result.text()).toContain('Wrong installment')
  expect(requests.at(-1).path).toEndWith('/repayments/11/allocations')
  expect(JSON.parse(requests.at(-1).body).allocations).toEqual([{ installmentId: 8, amount: '5.25' }])
})

import { expect, mock, test } from 'bun:test'

const requests = []
let status = 201
mock.module('@tanstack/react-start', () => ({ createServerOnlyFn: handler => handler }))
mock.module('@tanstack/react-start/server', () => ({ getCookies: () => ({ session: 'session', csrf: 'token' }) }))
mock.module('./private-ui', () => ({
  publicOrigin: 'https://example.test', sessionCookieName: 'session', csrfCookieName: 'csrf',
  fetchAuthed: async (_context, request) => {
    requests.push(request)
    if (request.method === 'POST') return status === 201 ? Response.json({ id: 'transfer', sourceMovementId: 'out', destinationMovementId: 'in' }, { status }) : Response.json({}, { status })
    if (request.path.includes('?page=')) return Response.json({ accounts: [{ id: 'bank', name: 'Bank', currency: 'USD', archived: false }], hasNext: false })
    const bank = request.path.endsWith('/bank')
    return Response.json({ account: { id: bank ? 'bank' : 'cash', name: bank ? 'Bank' : 'Cash', currency: 'USD', balance: bank ? '$5.00' : '$100.00', balanceMinor: bank ? '500' : '10000', movementVersion: bank ? '4' : '3', archived: false }, movements: bank ? [] : [{ id: 'out', transferId: 'transfer', counterpartAccountId: 'bank', amount: '-$12.50', direction: 'out', corrected: false }], canTransfer: true, canCorrectTransfer: true })
  },
}))
const { handleTransferForm } = await import('./finance-transfers')
const request = fields => new Request('https://example.test/workspaces/1', { method: 'POST', headers: { origin: 'https://example.test' }, body: new URLSearchParams({ csrf: 'token', operationKey: 'key', destinationAccountId: 'bank', amount: '12.50', effectiveOn: '2026-12-10', ...fields }) })

test('review names both effects and confirmation sends exact preconditions', async () => {
  requests.length = 0
  status = 201
  const review = await handleTransferForm(request({ transferAction: 'review' }), '1', 'cash')
  const html = await review.text()
  expect(html).toContain('Cash will decrease')
  expect(html).toContain('Bank will increase')
  expect(html).toContain('value="10000"')
  expect(html).toContain('value="500"')
  expect(requests.filter(item => item.method === 'POST')).toHaveLength(0)
  const result = await handleTransferForm(request({ transferAction: 'confirm', expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' }), '1', 'cash')
  expect(await result.text()).toContain('View destination movement')
  expect(JSON.parse(requests.at(-1).body)).toMatchObject({ destinationAccountId: 'bank', operationKey: 'key', expectedBalanceMinor: '10000', expectedDestinationBalanceMinor: '500' })
})

test('correction reverses both effects and conflict retains reason', async () => {
  status = 409
  const fields = { transferAction: 'review', transferId: 'transfer', reason: 'Wrong account' }
  const review = await handleTransferForm(request(fields), '1', 'cash')
  const html = await review.text()
  expect(html).toContain('Cash will increase')
  expect(html).toContain('Bank will decrease')
  const result = await handleTransferForm(request({ ...fields, transferAction: 'confirm', expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' }), '1', 'cash')
  expect(result.status).toBe(409)
  expect(await result.text()).toContain('Wrong account')
  expect(requests.at(-1).path).toEndWith('/transfers/transfer/corrections')
})

test('unknown outcomes retain the same request and invalid destinations do not submit', async () => {
  status = 503
  const unknown = await handleTransferForm(request({ transferAction: 'confirm', expectedBalanceMinor: '10000', expectedRevision: '3', expectedDestinationBalanceMinor: '500', expectedDestinationRevision: '4' }), '1', 'cash')
  const html = await unknown.text()
  expect(html).toContain('result is unknown')
  expect(html).toContain('value="key"')
  expect(html).toContain('value="500"')
  const invalid = await handleTransferForm(request({ transferAction: 'review', destinationAccountId: 'cash' }), '1', 'cash')
  expect(invalid.status).toBe(422)
  expect(await invalid.text()).toContain('12.50')
})

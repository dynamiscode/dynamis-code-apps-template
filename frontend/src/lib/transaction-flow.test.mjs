import { expect, test } from 'bun:test'
import { decimalAmount, refundBalance, restoreCreate, transactionScope, uncertainWrite } from './transaction-flow'

test('interrupted creates are scoped to one actor, workspace and exact draft', () => {
  expect(transactionScope(1, 2)).not.toBe(transactionScope(2, 2))
  expect(transactionScope(1, 2)).not.toBe(transactionScope(1, 3))
  const draft = {
    requestId: crypto.randomUUID(), amountLocale: 'es', amountMode: 'decimal', amount: '3,50',
    description: 'Return', direction: 'out', currency: 'USD', paymentMethod: 'cash',
    occurredOn: '2026-01-02', note: '', clientId: '', categoryId: '', refundOfEntryId: 'abc', replacesEntryId: '',
  }
  expect(restoreCreate(draft.requestId, JSON.stringify(draft))).toEqual(draft)
  expect(restoreCreate(crypto.randomUUID(), JSON.stringify(draft))).toBeUndefined()
  for (const raw of [null, '{', '{}', JSON.stringify({ ...draft, checkOnly: true })]) {
    expect(restoreCreate(draft.requestId, raw)).toBeUndefined()
  }
})

test('minor amounts retain precision in local notation', () => {
  expect(decimalAmount('5', 0, 'es')).toBe('5')
  expect(decimalAmount('5', 3, 'es')).toBe('0,005')
  expect(decimalAmount('9007199254740993', 2, 'en')).toBe('90071992547409.93')
})

test('only complete linked history can yield a balance, excluding voided refunds', () => {
  const receipt = { id: '123', currency: 'USD', amountMinorExact: '8000', refundCount: 2 }
  const refund = { direction: 'out', refundOfEntryId: '123', currency: 'USD', amountMinorExact: '3000' }
  const history = { canRead: true, total: 2, locale: 'es', entries: [refund, { ...refund, voidedAt: '2026-01-01' }] }
  expect(refundBalance(receipt, history, 2)).toEqual({ refunded: '30,00', available: '50,00', exhausted: false })
  for (const change of [{ total: 3 }, { entries: [refund] }, { canRead: false }, { entries: [refund, { ...refund, currency: 'EUR' }] }]) {
    expect(refundBalance(receipt, { ...history, ...change }, 2)).toBeUndefined()
  }
  expect(refundBalance({ ...receipt, amountMinorExact: '3000' }, history, 2).exhausted).toBe(true)
})

test('timeouts and lost responses need manual verification', () => {
  expect([0, 408, 500, 502, 504].every(uncertainWrite)).toBe(true)
  expect([200, 403, 409, 422].some(uncertainWrite)).toBe(false)
})

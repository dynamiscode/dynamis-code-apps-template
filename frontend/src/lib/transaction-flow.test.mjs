import { expect, test } from 'bun:test'
import { decimalAmount, refundBalance, restoreCreate, selectionTotals, transactionScope, uncertainWrite } from './transaction-flow'

test('page selection separates currencies, skips voids and withholds incomplete totals', () => {
  const context = { locale: 'es', currencies: [{ code: 'USD', usable: true, decimals: 2 }, { code: 'JPY', usable: true, decimals: 0 }] }
  const entry = { currency: 'USD', direction: 'in', amountMinorExact: '9007199254740993' }
  const voided = { ...entry, voidedAt: '2026-01-02' }
  expect(selectionTotals([], context)).toEqual([])
  expect(selectionTotals([voided], context)).toEqual([])
  expect(selectionTotals([entry, voided, { ...entry, direction: 'out', amountMinorExact: '9007199254740994' },
    { ...entry, currency: 'JPY', amountMinorExact: '2' }, { ...entry, currency: 'XXX' }], context)).toEqual([
    { currency: 'USD', incoming: '90071992547409,93', outgoing: '90071992547409,94', net: '−0,01' },
    { currency: 'JPY', incoming: '2', outgoing: '0', net: '2' },
    { currency: 'XXX' },
  ])
  expect(selectionTotals([entry, { ...entry, amountMinorExact: undefined, amountMinor: 5 }], context)).toEqual([{ currency: 'USD' }])
})

test('interrupted creates are scoped to one actor, workspace and exact draft', () => {
  expect(transactionScope(1, 2)).not.toBe(transactionScope(2, 2))
  expect(transactionScope(1, 2)).not.toBe(transactionScope(1, 3))
  const draft = {
    requestId: crypto.randomUUID(), amountLocale: 'es', amountMode: 'decimal', amount: '3,50',
    description: 'Return', direction: 'out', currency: 'USD', paymentMethod: 'cash',
    occurredOn: '2026-01-02', note: '', clientId: '', categoryId: '', refundOfEntryId: 'abc', replacesEntryId: '',
  }
  expect(restoreCreate(JSON.stringify(draft))).toEqual(draft)
  for (const raw of [null, '{', '{}', JSON.stringify({ ...draft, requestId: 'invalid' }), JSON.stringify({ ...draft, checkOnly: true })]) {
    expect(restoreCreate(raw)).toBeUndefined()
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

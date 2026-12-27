import { expect, test } from 'bun:test'
import write from 'write-excel-file/node'
import { moneySheets, transactionPages } from './money-workbook'

const page = (n) => ({
  canRead: true, workspaceId: 1, page: n, limit: 1, total: 2,
  currencies: [{ code: 'USD', decimals: 2 }],
  entries: [{ id: String(n), description: '=2+2', occurredOn: '2026-12-26', direction: 'in',
    currency: 'USD', amountMinorExact: n === 1 ? '125' : '12345678901234567', voidedAt: n === 2 ? 'today' : null }],
})

test('Excel includes all pages, excludes voids from totals and preserves long amounts', async () => {
  const data = await transactionPages(1, page)
  const sheets = moneySheets(data, true)
  expect(sheets[0].data[1][2].value).toBe(1.25)
  expect(sheets[1].data[2][4]).toBe('123456789012345.67')
  const file = await write(sheets).toBuffer()
  expect(file.subarray(0, 2).toString()).toBe('PK')
})

test('never export mixed, incomplete or duplicate pages', async () => {
  for (const patch of [{ canRead: false }, { workspaceId: 2 }, { total: 3 }, { entries: [] }, { entries: page(1).entries }]) {
    await expect(transactionPages(1, n => n === 1 ? page(n) : { ...page(n), ...patch })).rejects.toThrow()
  }
})

test('Empty period preserves the selected range and independent balance date', () => {
  const sheets = moneySheets({...page(1), entries:[], total:0}, true, [{currency:'USD',amount:'5130'}], {from:'2026-11-01',to:'2026-11-30'},'2026-12-26')
  expect(sheets[0].data[0][0].value).toBe('2026-11-01 – 2026-11-30')
  expect(sheets[0].data.at(-1)).toEqual(['Saldo de cuentas · 2026-12-26','USD','5130'])
  expect(sheets[1].data).toHaveLength(1)
})

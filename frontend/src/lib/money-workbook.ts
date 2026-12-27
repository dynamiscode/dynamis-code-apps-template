import type { TransactionsContext } from '../server/private-ui-types'
import type { Row, Sheet, FileContent } from 'write-excel-file/browser'

export const exportLimit = 10000

export async function transactionPages(workspaceId: number, read: (page: number) => Promise<TransactionsContext>) {
  const first = await read(1)
  const entries: TransactionsContext['entries'] = []
  const ids = new Set<string>()
  if (first.total > exportLimit) throw new RangeError('limit')
  for (let page = 1; ; page++) {
    const data = page === 1 ? first : await read(page)
    if (
      !data.canRead ||
      data.workspaceId !== workspaceId ||
      data.page !== page ||
      data.total !== first.total ||
      data.limit !== first.limit ||
      JSON.stringify(data.summary) !== JSON.stringify(first.summary)
    )
      throw Error('changed')
    for (const item of data.entries) {
      if (ids.has(item.id) || item.detailOnly) throw Error('duplicate')
      ids.add(item.id)
      entries.push(item)
    }
    if (entries.length === first.total) return { ...first, entries }
    if (entries.length > first.total || !data.entries.length || data.entries.length !== data.limit)
      throw Error('incomplete')
  }
}

export function moneySheets(
  data: TransactionsContext,
  es: boolean,
  balances: { currency: string; amount: string }[] = [],
  range: { from?: string; to?: string } = {},
  asOf?: string,
): Sheet<FileContent>[] {
  const period = range.from || range.to
    ? (range.from || '…') + ' – ' + (range.to || '…')
    : es ? 'Historial completo' : 'All dates'
  const title = (labels: string[]): Row =>
    labels.map((value) => ({ value, fontWeight: 'bold', backgroundColor: '#202320', color: '#FFFFFF' }))
  const label = (direction: string) =>
    direction === 'in' ? (es ? 'Ingresos' : 'Income') : es ? 'Gastos' : 'Expenses'
  const summary: Row[] = [
    title(
      es
        ? [period, 'Moneda', 'Total', 'Movimientos']
        : [period, 'Currency', 'Total', 'Transactions'],
    ),
  ]
  const rows: Row[] = [
    title(
      es
        ? ['Fecha', 'Concepto', 'Flujo', 'Moneda', 'Importe', 'Estado']
        : ['Date', 'Description', 'Flow', 'Currency', 'Amount', 'Status'],
    ),
  ]
  const totals = new Map<string, { currency: string; direction: string; amount: bigint; count: number }>()
  function decimal(currency: string, minor: bigint) {
    const precision = data.currencies.find((c) => c.code === currency)?.decimals
    if (precision === undefined || precision < 0 || precision > 18) throw Error('currency')
    const digits = minor.toString().padStart(precision + 1, '0')
    const text = precision ? digits.slice(0, -precision) + '.' + digits.slice(-precision) : digits
    return digits.length > 15
      ? text
      : { value: Number(text), format: precision ? '0.' + '0'.repeat(precision) : '0' }
  }
  for (const entry of data.entries) {
    if (!entry.amountMinorExact && !Number.isSafeInteger(entry.amountMinor)) throw Error('precision')
    const minor = BigInt(entry.amountMinorExact || entry.amountMinor)
    rows.push([
      entry.occurredOn,
      entry.description,
      label(entry.direction),
      entry.currency,
      decimal(entry.currency, minor),
      entry.voidedAt ? (es ? 'Anulada' : 'Voided') : es ? 'Vigente' : 'Active',
    ])
    if (entry.voidedAt) continue
    const key = entry.currency + ':' + entry.direction
    const total = totals.get(key) ?? { currency: entry.currency, direction: entry.direction, amount: 0n, count: 0 }
    total.amount += minor
    total.count++
    totals.set(key, total)
  }
  for (const total of totals.values())
    summary.push([label(total.direction), total.currency, decimal(total.currency, total.amount), total.count])
  summary.push([es ? 'Totales sin movimientos anulados' : 'Totals exclude voided entries'])
  for (const balance of balances)
    summary.push([(es ? 'Saldo de cuentas' : 'Account balance') + (asOf ? ' · ' + asOf : ''), balance.currency, balance.amount])
  return [
    {
      sheet: es ? 'Resumen' : 'Overview',
      data: summary,
      stickyRowsCount: 1,
      columns: [38, 16, 26, 18].map((width) => ({ width })),
    },
    {
      sheet: es ? 'Movimientos' : 'Transactions',
      data: rows,
      stickyRowsCount: 1,
      columns: [16, 46, 16, 14, 26, 18].map((width) => ({ width })),
    },
  ]
}

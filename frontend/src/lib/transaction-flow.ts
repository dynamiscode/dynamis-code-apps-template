import type { TransactionEntry, TransactionsContext } from '../server/private-ui-types'

export function decimalAmount(minor: string, decimals: number, locale: string) {
  const digits = minor.padStart(decimals + 1, '0')
  if (!decimals) return digits
  const separator = new Intl.NumberFormat(locale).formatToParts(1.1).find(part => part.type === 'decimal')?.value
  return digits.slice(0, -decimals) + separator + digits.slice(-decimals)
}

// ponytail: one authorized page of up to 100 refunds. Use an unrestricted server balance for larger histories.
export function refundBalance(entry: TransactionEntry, refunds: TransactionsContext, decimals: number) {
  if (!entry.amountMinorExact || !entry.currency || !refunds.canRead ||
      refunds.total !== entry.refundCount || refunds.total !== refunds.entries.length) return
  let used = 0n
  for (const refund of refunds.entries) {
    if (refund.refundOfEntryId !== entry.id || refund.currency !== entry.currency ||
        refund.direction !== 'out' || !refund.amountMinorExact) return
    if (!refund.voidedAt) used += BigInt(refund.amountMinorExact)
  }
  const left = BigInt(entry.amountMinorExact) - used
  if (left < 0n) return
  return {
    refunded: decimalAmount(String(used), decimals, refunds.locale),
    available: decimalAmount(String(left), decimals, refunds.locale),
    exhausted: left === 0n,
  }
}

export function uncertainWrite(status: number) {
  return status === 408 || status < 200 || status >= 500
}

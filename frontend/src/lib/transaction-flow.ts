import { z } from 'zod'
import type { TransactionEntry, TransactionsContext } from '../server/private-ui-types'

export function transactionScope(workspaceId: number, userId: number) {
  return `transaction-create:${workspaceId}:${userId}`
}

export function pendingCreate(scope: string) {
  const id = localStorage.getItem(scope)
  return id && id === id.toLowerCase() && z.uuidv4().safeParse(id).success ? id : ''
}

const frozenCreate = z.strictObject({
  requestId: z.uuidv4(), amountLocale: z.string(),
  description: z.string(), direction: z.enum(['in', 'out']), amount: z.string(),
  amountMode: z.enum(['decimal', 'minor']), currency: z.string(), paymentMethod: z.string(),
  occurredOn: z.string(), clientId: z.string(), categoryId: z.string(), note: z.string(),
  replacesEntryId: z.string(), refundOfEntryId: z.string(),
})
export type FrozenCreate = z.infer<typeof frozenCreate>

export function restoreCreate(raw: string | null) {
  if (!raw) return
  try {
    const parsed = frozenCreate.safeParse(JSON.parse(raw))
    if (parsed.success && parsed.data.requestId === parsed.data.requestId.toLowerCase()) return parsed.data
  } catch {
    // A damaged draft still permits a receipt check.
  }
}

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

export function selectionTotals(entries: TransactionEntry[], { currencies, locale }: TransactionsContext) {
  const groups = new Map<string, { incoming: bigint, outgoing: bigint, incomplete: boolean }>()
  for (const entry of entries) {
    if (entry.voidedAt) continue
    const group = groups.get(entry.currency) ?? { incoming: 0n, outgoing: 0n, incomplete: false }
    groups.set(entry.currency, group)
    if (!entry.amountMinorExact || !/^\d+$/.test(entry.amountMinorExact)) group.incomplete = true
    else if (entry.direction === 'in') group.incoming += BigInt(entry.amountMinorExact)
    else group.outgoing += BigInt(entry.amountMinorExact)
  }
  return Array.from(groups, ([currency, { incoming, outgoing, incomplete }]) => {
    const scale = currencies.find(item => item.code === currency && item.usable)?.decimals
    if (incomplete || scale === undefined) return { currency }
    const format = (amount: bigint) => amount < 0n
      ? '−' + decimalAmount(String(-amount), scale, locale)
      : decimalAmount(String(amount), scale, locale)
    return { currency, incoming: format(incoming), outgoing: format(outgoing), net: format(incoming - outgoing) }
  })
}

export function uncertainWrite(status: number) {
  return status === 408 || status < 200 || status >= 500
}

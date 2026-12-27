import { decimalAmount } from './transaction-flow'

// Account and debt APIs return a fixed-scale total in the workspace locale.
export function accountPreview(total: string, amounts: string[], locale: string, add = false) {
  const separator = locale.startsWith('es') ? ',' : '.'
  const grouping = separator === ',' ? '.' : ','
  const match = /^(-?)([A-Z]{3}) ([\d.,]+)$/.exec(total)
  if (!match) return
  const scale = match[3].split(separator)[1]?.length ?? 0
  function minor(text: string) {
    if (text.length > 64) return
    const [whole, fraction = '', extra] = text.trim().split(separator)
    const groups = whole.split(grouping)
    if (extra !== undefined || !/^\d*$/.test(fraction) || fraction.length > scale ||
        !/^\d+$/.test(groups[0]) || (groups.length > 1 && groups[0].length > 3) ||
        groups.slice(1).some(group => !/^\d{3}$/.test(group))) return
    return BigInt(groups.join('') + fraction.padEnd(scale, '0'))
  }
  const initial = minor(match[3])
  if (initial === undefined) return
  let remaining = match[1] ? -initial : initial
  for (const amount of amounts) {
    const value = minor(amount.replace(/^-?[A-Z]{3} /, ''))
    if (value === undefined) return
    remaining += add ? value : -value
  }
  return (remaining < 0n ? '-' : '') + match[2] + ' ' + decimalAmount(String(remaining < 0n ? -remaining : remaining), scale, locale)
}

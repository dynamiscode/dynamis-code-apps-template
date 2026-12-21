export type IntakeMode = 'path' | 'fragment'

export function intakeOfferingHref(mode: IntakeMode, token: string, entry: string, price = ''): string {
  const query = new URLSearchParams()
  if (entry) query.set('entry', entry)
  if (price) query.set('price', price)
  const search = query.toString()
  if (mode === 'path') return `/intake/${encodeURIComponent(token)}${search ? `?${search}` : ''}`
  return `/intake${search ? `?${search}` : ''}#${encodeURIComponent(token)}`
}

export function intakeOfferingPrice(mode: string, amount: string | null | undefined, currency: string): string {
  return mode === 'manual' ? 'Price on request' : amount === null || amount === undefined ? 'Price unavailable' : `${amount} ${currency}`
}

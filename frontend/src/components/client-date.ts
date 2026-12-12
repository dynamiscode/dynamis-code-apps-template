import { formatDateMedium, type Locale } from '../lib/locale'

export function formatClientFilterDate(value: string, locale: Locale, empty: string): string {
  if (!value) return empty
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? value : formatDateMedium(locale, parsed, 'UTC')
}

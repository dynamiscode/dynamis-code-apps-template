import type { Locale } from '../lib/locale'

export function formatClientFilterDate(value: string, locale: Locale, empty: string): string {
  if (!value) return empty
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? value : new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en-US', { dateStyle: 'medium', timeZone: 'UTC' }).format(parsed)
}

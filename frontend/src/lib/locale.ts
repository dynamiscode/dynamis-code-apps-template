import { getRouteApi } from '@tanstack/react-router'

export type Locale = 'en' | 'es'

const rootApi = getRouteApi('__root__')

export function useLocale(): Locale {
  const rootData = rootApi.useLoaderData()
  return rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
}

export function intlLocale(locale: Locale): string {
  return locale === 'es' ? 'es-ES' : 'en-US'
}

export function formatDateMedium(locale: Locale, value: string | Date): string {
  const parsed = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(parsed.getTime())) return typeof value === 'string' ? value : ''
  return new Intl.DateTimeFormat(intlLocale(locale), { dateStyle: 'medium' }).format(parsed)
}

export function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(intlLocale(locale), {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

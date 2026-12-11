import { getRouteApi } from '@tanstack/react-router'

export type Locale = 'en' | 'es'

const rootApi = getRouteApi('__root__')

export function useLocale(): Locale {
  const rootData = rootApi.useLoaderData()
  return rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
}

// DC-X3 pilot: `en` is the key/type source; `esPartial` may omit keys,
// which fall back to the `en` strings. Index signature keeps dynamic
// lookups (e.g. `labels[\`reason_\${code}\`]`) typed as `string`.
export function createLabels<En extends Record<string, string>>(
  en: En,
  esPartial?: Partial<En>,
): Record<Locale, En & Record<string, string>> {
  if (import.meta.env.DEV && esPartial) {
    const missing = Object.keys(en).filter((key) => !(key in esPartial))
    if (missing.length > 0) console.warn(`createLabels: es labels missing en keys: ${missing.join(', ')}`)
  }
  return { en, es: { ...en, ...esPartial } }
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

import { getRouteApi } from '@tanstack/react-router'

export type Locale = 'en' | 'es'

const rootApi = getRouteApi('__root__')

export function useLocale(): Locale {
  const rootData = rootApi.useLoaderData()
  return rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
}

export function useLabels<T>(dict: Record<Locale, T>): T {
  return dict[useLocale()]
}

// Signed-out locale source: `es*` Accept-Language → es, anything else → en.
export function localeFromAcceptLanguage(header: string | null | undefined): Locale {
  return header?.trim().toLowerCase().startsWith('es') ? 'es' : 'en'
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

// DC-X6: status strings verified byte-identical (en+es) across the files
// adopting them (script-compare, settings + workspace index). Keys whose
// wording is route-specific (invalid, failure, most signedOut values) stay
// local in each LABELS dict and override these via the spread order below.
export const COMMON_LABELS = {
  en: {
    denied: 'Workspace not available',
    signedOut: 'You are signed out.',
    deniedBody: 'This workspace is not available with your current permissions.',
    home: 'Home',
  },
  es: {
    denied: 'Espacio de trabajo no disponible',
    signedOut: 'Has cerrado sesión.',
    deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio',
  },
}

export function withCommonLabels<En extends Record<string, string>>(
  en: En,
  esPartial?: Partial<En>,
): Record<Locale, En & Record<string, string>> {
  const mergedEn = { ...COMMON_LABELS.en, ...en }
  return { en: mergedEn, es: { ...mergedEn, ...COMMON_LABELS.es, ...esPartial } } as Record<
    Locale,
    En & Record<string, string>
  >
}

export function intlLocale(locale: Locale): string {
  return locale === 'es' ? 'es-ES' : 'en-US'
}

export function formatDateMedium(locale: Locale, value: string | Date, timeZone?: string): string {
  const parsed = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(parsed.getTime())) return typeof value === 'string' ? value : ''
  return new Intl.DateTimeFormat(intlLocale(locale), { dateStyle: 'medium', ...(timeZone ? { timeZone } : {}) }).format(parsed)
}

export function formatDateTimeMedium(locale: Locale, value: string | Date, timeZone?: string): string {
  const parsed = value instanceof Date ? value : new Date(value)
  return new Intl.DateTimeFormat(intlLocale(locale), { dateStyle: 'medium', timeStyle: 'short', ...(timeZone ? { timeZone } : {}) }).format(parsed)
}

export function formatDateNumericUTC(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(intlLocale(locale), {
    year: 'numeric', month: '2-digit', day: '2-digit', timeZone: 'UTC',
  }).format(new Date(iso))
}

export function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(intlLocale(locale), {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

// Intl formatting helpers (P12). Locale accepts the app Locale ('en' | 'es')
// or a BCP47 tag; anything unsupported falls back to en-US. Money renders as
// "<CODE> <amount>" (the shape Go's FormatAmount and the existing summary
// line already use), so en output is byte-identical to the raw strings it
// replaces while es gets proper grouping/decimal separators.

export function resolveIntlLocale(locale?: string | null): string {
  if (!locale) return 'en-US'
  if (locale === 'es') return 'es-ES'
  if (locale === 'en') return 'en-US'
  try {
    return Intl.NumberFormat.supportedLocalesOf(locale).length > 0 ? locale : 'en-US'
  } catch {
    return 'en-US'
  }
}

function parseDate(value: string | Date): Date | null {
  const parsed = value instanceof Date ? value : new Date(value)
  return Number.isNaN(parsed.getTime()) ? null : parsed
}

export function formatDate(value: string | Date, locale?: string | null): string {
  const parsed = parseDate(value)
  if (!parsed) return typeof value === 'string' ? value : ''
  // Date-only strings ("2026-12-10") parse as UTC midnight; pin UTC so the
  // rendered day does not shift with the viewer's timezone.
  const dateOnly = typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value)
  return new Intl.DateTimeFormat(resolveIntlLocale(locale), {
    dateStyle: 'medium',
    ...(dateOnly ? { timeZone: 'UTC' } : {}),
  }).format(parsed)
}

export function formatDateTime(
  value: string | Date,
  locale?: string | null,
  timeZone?: string,
): string {
  const parsed = parseDate(value)
  if (!parsed) return typeof value === 'string' ? value : ''
  return new Intl.DateTimeFormat(resolveIntlLocale(locale), {
    dateStyle: 'medium',
    timeStyle: 'short',
    ...(timeZone ? { timeZone, timeZoneName: 'short' } : {}),
  }).format(parsed)
}

export function formatNumber(
  value: number,
  locale?: string | null,
  options?: Intl.NumberFormatOptions,
): string {
  return new Intl.NumberFormat(resolveIntlLocale(locale), options).format(value)
}

// amountMinor is in the currency's minor units (cents for USD). Pass the
// currency's decimal scale when known (e.g. from the currencies list);
// otherwise it is read from Intl's currency data. Unknown currency codes
// fall back to "<CODE> <minor> minor units" (localized), matching the
// previous summary/Go fallback exactly.
export function formatMoney(
  amountMinor: number,
  currency: string,
  locale?: string | null,
  decimals?: number,
): string {
  const tag = resolveIntlLocale(locale)
  let scale = decimals
  if (scale === undefined) {
    try {
      scale = new Intl.NumberFormat(tag, { style: 'currency', currency }).resolvedOptions()
        .maximumFractionDigits
    } catch {
      scale = undefined
    }
  }
  if (scale === undefined || !Number.isFinite(amountMinor)) {
    const label = tag.startsWith('es') ? 'unidades menores' : 'minor units'
    return `${currency} ${amountMinor} ${label}`
  }
  const formatted = formatNumber(amountMinor / 10 ** scale, locale, {
    minimumFractionDigits: scale,
    maximumFractionDigits: scale,
  })
  return `${currency} ${formatted}`
}

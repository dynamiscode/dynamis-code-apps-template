import type { Locale } from './locale'

export type WorkspaceTerms = { singular: string; plural: string }

const DEFAULT_TERMS: Record<Locale, WorkspaceTerms> = {
  en: { singular: 'Engagement', plural: 'Engagements' },
  es: { singular: 'Gestión', plural: 'Gestiones' },
}

export function workspaceTerms(locale: Locale, singular?: string | null, plural?: string | null): WorkspaceTerms {
  const singularValue = (singular ?? '').trim()
  const pluralValue = (plural ?? '').trim()
  if (!singularValue && !pluralValue) return DEFAULT_TERMS[locale]
  if (!pluralValue) return { singular: singularValue, plural: singularValue }
  if (!singularValue) return { singular: pluralValue, plural: pluralValue }
  return { singular: singularValue, plural: pluralValue }
}

export function hasCustomWorkspaceTerms(singular?: string | null, plural?: string | null): boolean {
  return Boolean((singular ?? '').trim() || (plural ?? '').trim())
}

export function applyWorkspaceTerms<T extends Record<string, unknown>>(
  labels: T,
  locale: Locale,
  singular?: string | null,
  plural?: string | null,
): T {
  if (!hasCustomWorkspaceTerms(singular, plural)) return labels
  const terms = workspaceTerms(locale, singular, plural)
  const replacePlural = () => terms.plural
  const replaceSingular = () => terms.singular
  const entries = Object.entries(labels).map(([key, value]) => [
    key,
    typeof value === 'string'
      ? value
          .replace(/\bengagements\b/gi, replacePlural)
          .replace(/\bengagement\b/gi, replaceSingular)
          .replace(/\bgestiones\b/gi, replacePlural)
          .replace(/\bgestión\b/gi, replaceSingular)
      : value,
  ])
  return Object.fromEntries(entries) as T
}

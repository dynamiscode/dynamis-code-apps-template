import { z } from 'zod'

export const comparisonSearch = {
  closingAccount: z.string().optional().catch(undefined),
  closingPeriod: z.string().optional().catch(undefined),
  closingStart: z.string().optional().catch(undefined),
  closingEnd: z.string().optional().catch(undefined),
  comparisonPeriod: z.string().optional().catch(undefined),
  comparisonStart: z.string().optional().catch(undefined),
  comparisonEnd: z.string().optional().catch(undefined),
  comparisonCurrency: z.string().optional().catch(undefined),
}

type ComparisonContext = { closingAccount?: string; closingPeriod?: string; closingStart?: string; closingEnd?: string; comparisonPeriod?: string; comparisonStart?: string; comparisonEnd?: string; comparisonCurrency?: string }
export function ComparisonReturn({ workspaceId, search, locale }: { workspaceId: string; search: ComparisonContext; locale: string }) {
  if (!search.comparisonPeriod) return null
  const query = new URLSearchParams({ period: search.comparisonPeriod, start: search.comparisonStart ?? '', end: search.comparisonEnd ?? '' })
  if (search.comparisonCurrency) query.set('currency', search.comparisonCurrency)
  if (search.closingAccount) {
    query.set('closingAccount', search.closingAccount)
    query.set('closingPeriod', search.closingPeriod ?? 'day')
    query.set('closingStart', search.closingStart ?? '')
    query.set('closingEnd', search.closingEnd ?? '')
  }
  return <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/comparison?${query}`}>{locale === 'es' ? 'Volver a la comparación' : 'Back to comparison'}</a></p>
}

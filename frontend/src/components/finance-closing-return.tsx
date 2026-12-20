import { z } from 'zod'

export const closingSearch = {
  closingAccount: z.string().optional().catch(undefined),
  closingPeriod: z.string().optional().catch(undefined),
  closingStart: z.string().optional().catch(undefined),
  closingEnd: z.string().optional().catch(undefined),
}

type ClosingContext = { closingAccount?: string; closingPeriod?: string; closingStart?: string; closingEnd?: string }
export function ClosingReturn({ workspaceId, search, locale }: { workspaceId: string; search: ClosingContext; locale: string }) {
  if (!search.closingAccount) return null
  const query = new URLSearchParams({ accountId: search.closingAccount, period: search.closingPeriod ?? 'day', start: search.closingStart ?? '', end: search.closingEnd ?? '' })
  return <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/closing?${query}`}>{locale === 'es' ? 'Volver al cierre de caja' : 'Back to cash closing'}</a></p>
}

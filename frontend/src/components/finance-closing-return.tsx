import { z } from 'zod'
import { FinanceReportReturn } from './finance-report-return'

export const closingSearch = {
  closingAccount: z.string().optional().catch(undefined),
  closingPeriod: z.string().optional().catch(undefined),
  closingStart: z.string().optional().catch(undefined),
  closingEnd: z.string().optional().catch(undefined),
  reportReturn: z.string().optional().catch(undefined),
}

type ClosingContext = { closingAccount?: string; closingPeriod?: string; closingStart?: string; closingEnd?: string; reportReturn?: string }
export function ClosingReturn({ workspaceId, search, locale }: { workspaceId: string; search: ClosingContext; locale: string }) {
  if (!search.closingAccount && !search.reportReturn) return null
  const query = new URLSearchParams({ accountId: search.closingAccount ?? '', period: search.closingPeriod ?? 'day', start: search.closingStart ?? '', end: search.closingEnd ?? '' })
  return <>
    {search.closingAccount && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/closing?${query}`}>{locale === 'es' ? 'Volver al cierre de caja' : 'Back to cash closing'}</a></p>}
    <FinanceReportReturn workspaceId={workspaceId} reportReturn={search.reportReturn} locale={locale} />
  </>
}

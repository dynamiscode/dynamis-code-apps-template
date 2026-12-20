import { z } from 'zod'
import { FinanceReportReturn } from './finance-report-return'

export const obligationsSearch = {
  obligationsCutoff: z.string().optional().catch(undefined),
  reportReturn: z.string().optional().catch(undefined),
}

type ObligationsContext = { obligationsCutoff?: string; reportReturn?: string }
export function ObligationsReturn({ workspaceId, search, locale }: { workspaceId: string; search: ObligationsContext; locale: string }) {
  if (!search.obligationsCutoff && !search.reportReturn) return null
  const query = new URLSearchParams({ cutoff: search.obligationsCutoff ?? '' })
  return <>
    {search.obligationsCutoff && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/obligations?${query}`}>{locale === 'es' ? 'Volver a obligaciones' : 'Back to obligations'}</a></p>}
    <FinanceReportReturn workspaceId={workspaceId} reportReturn={search.reportReturn} locale={locale} />
  </>
}

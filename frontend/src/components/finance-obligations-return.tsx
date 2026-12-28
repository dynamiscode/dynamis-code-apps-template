import { useParams } from '@tanstack/react-router'
import { z } from 'zod'
import { FinanceReportReturn } from './finance-report-return'

export const obligationsSearch = {
  obligationsKind: z.enum(['all', 'payables', 'cards', 'debts']).optional().catch(undefined),
  obligationsInstallment: z.union([z.string(), z.number().int()]).transform(String).pipe(z.string().regex(/^[1-9]\d*$/)).optional().catch(undefined),
  obligationsCutoff: z.string().optional().catch(undefined),
  reportReturn: z.string().optional().catch(undefined),
}

export type ObligationsContext = { obligationsKind?: z.infer<typeof obligationsSearch.obligationsKind>; obligationsInstallment?: string; obligationsCutoff?: string; reportReturn?: string }

export function pendingSource(section: string, id: string, installment?: string) {
  return section + '/' + id + (section === 'debts' && installment ? '/' + installment : '')
}

export function detailQuery(search: ObligationsContext & { positionAsOf?: string }, saved?: string) {
  const query = new URLSearchParams()
  if (search.obligationsCutoff) query.set('obligationsCutoff', search.obligationsCutoff)
  else if (search.obligationsKind) {
    query.set('obligationsKind', search.obligationsKind)
    if (search.obligationsInstallment) query.set('obligationsInstallment', search.obligationsInstallment)
  }
  if (search.positionAsOf) query.set('positionAsOf', search.positionAsOf)
  if (search.reportReturn) query.set('reportReturn', search.reportReturn)
  if (saved) query.set('saved', saved)
  return query.size ? `?${query}` : ''
}

export function ObligationsReturn({ workspaceId, search, locale }: { workspaceId: string; search: ObligationsContext; locale: string }) {
  const { payableId, cardId, debtId } = useParams({ strict: false })
  if (search.obligationsKind && !search.obligationsCutoff) {
    const filter = search.obligationsKind === 'all' ? '' : `?kind=${search.obligationsKind}`
    const href = `/workspaces/${encodeURIComponent(workspaceId)}/finance/obligations${filter}`
    const source = payableId ? 'payables/' + payableId : cardId ? 'cards/' + cardId : pendingSource('debts', debtId ?? '', search.obligationsInstallment)
    return <a href={href} onClick={event => {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      try { sessionStorage.setItem(href, source) } catch { /* Storage may be disabled. */ }
    }}>{locale === 'es' ? 'Volver a pendientes' : 'Back to pending'}</a>
  }
  if (!search.obligationsCutoff && !search.reportReturn) return null
  const query = new URLSearchParams({ cutoff: search.obligationsCutoff ?? '' })
  return <>
    {search.obligationsCutoff && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/obligations?${query}`}>{locale === 'es' ? 'Volver a obligaciones' : 'Back to obligations'}</a></p>}
    <FinanceReportReturn workspaceId={workspaceId} reportReturn={search.reportReturn} locale={locale} />
  </>
}

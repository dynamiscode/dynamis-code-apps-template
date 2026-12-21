import type { PositionReport } from '../server/finance-position'

type ExpenseSource = NonNullable<PositionReport['currencies'][number]['expenses']>[number]['sources'][number]

export function FinanceExpenseSource({ source, workspaceId, asOf, locale }: { source: ExpenseSource; workspaceId: string; asOf: string; locale: string }) {
  const workspace = `/workspaces/${encodeURIComponent(workspaceId)}`
  if (source.sourceType === 'inventory_consumption') {
    return source.catalogEntryId ? <a href={`${workspace}/catalog?${new URLSearchParams({ entry: source.catalogEntryId })}`}>{source.name}</a> : <span>{source.name}</span>
  }
  if (source.sourceType === 'provider_settlement' && source.settlementId) {
    return <a href={`${workspace}/finance/settlements/${encodeURIComponent(source.settlementId)}?${new URLSearchParams({ positionAsOf: asOf })}`}>{locale === 'es' ? 'Liquidación bancaria' : 'Bank settlement'} · {source.name}</a>
  }
  return <a href={`${workspace}/finance/payables/${encodeURIComponent(source.id)}?${new URLSearchParams({ positionAsOf: asOf })}`}>{source.name}{source.documentNumber && ` · ${source.documentNumber}`}</a>
}

import { useEffect, useState } from 'react'
import { useLocale } from '../../../../../lib/locale'
import { createFileRoute, defer } from '@tanstack/react-router'
import { loadExpectedExpenses } from '../../../../../server/finance-expected-expenses'
import { loadSupplierList, type Supplier } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { normalizeDeferredRedirect } from '../../../../../lib/deferred-redirect'
import { DeferredSection } from '../../../../../components/DeferredSection'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../server/list-views'
import { InternalLink as Link } from '../-internal-link'

function loadSupplierOptions(workspaceId: number, returnTo: string): Promise<Supplier[]> {
 return Promise.all([false, true].map(archived => loadSupplierList({ data: { workspaceId, archived } }))).then(items => {
  if (items.some(item => item.status === 'signed-out')) throwSignedOut({ returnTo })
  return items.flatMap(item => item.status === 'ok' && item.data.canRead ? item.data.suppliers : [])
 })
}

export const Route = createFileRoute('/workspaces/$workspaceId/finance/expected-expenses/')({
 staleTime: 0,
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, columns: null }
  const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/expected-expenses`
  const [result, columnsResult] = await Promise.all([
   loadExpectedExpenses({ data: { workspaceId } }),
   loadWorkspaceListColumns({ data: { workspaceId, list: 'finance.expected_expenses' } }),
  ])
  if (result.status === 'signed-out' || columnsResult.status === 'signed-out') throwSignedOut({ returnTo })
  if (result.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
  const columns = columnsResult.status === 'ok' ? columnsResult.columns : null
  if (result.status !== 'ok') return { ...result, columns }
  return { ...result, columns, suppliers: defer(normalizeDeferredRedirect(loadSupplierOptions(workspaceId, returnTo))) }
 },
 component: Page,
})
function Page() {
 const pageLocale = useLocale()
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams()
 const workspaceNumber = Number(workspaceId)
 const [columns, setColumns] = useState<ListColumnsState | null>(result.columns)
 useEffect(() => { setColumns(result.columns) }, [result.columns])
 const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`
 if (result.status !== 'ok') return <div><h1>Expected expenses unavailable</h1><p>You cannot view expected expenses in this workspace.</p></div>
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en
 const columnOptions = [
  { key: 'concept', label: t('Concept', 'Concepto') },
  { key: 'supplier', label: t('Supplier', 'Proveedor') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'amount', label: t('Expected amount', 'Importe previsto') },
  { key: 'currency', label: t('Currency', 'Moneda') },
  { key: 'status', label: t('Status', 'Estado') },
 ]
 const visibleColumns = visibleColumnPrefs(columnOptions, columns, columns?.fixed ?? ['concept'])
 return <div className="space-y-6"><Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`}>{t('Back to payables', 'Volver a cuentas por pagar')}</Link><h1 className="text-2xl font-bold">{t('Expected expenses', 'Gastos previstos')}</h1><p>{t('Forecasts do not recognize expenses or create payables until converted to a bill.', 'Las previsiones no reconocen gastos ni crean cuentas por pagar hasta convertirse en facturas.')}</p>{result.data.canCreate && <Link href={`${base}/new`}>{t('Plan an expense', 'Prever un gasto')}</Link>}{result.data.expectedExpenses.length === 0 ? <p>{t('No expected expenses.', 'No hay gastos previstos.')}</p> : <>
  {columns && <div className="flex flex-wrap items-center gap-2">
   <ServerColumnSelector
    workspaceId={workspaceNumber}
    listKey="finance.expected_expenses"
    csrf={result.csrf}
    columns={columns}
    options={columnOptions}
    fixedKeys={['concept']}
    locale={pageLocale === 'es' ? 'es' : 'en'}
    panelId="finance-expected-expenses-columns"
    onColumnsChange={setColumns}
   />
  </div>}
  <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr>{visibleColumns.map((column) => <th key={column.key}>{column.label}</th>)}</tr></thead><tbody>{result.data.expectedExpenses.map(item => {
   const cells = {
    concept: <Link href={`${base}/${encodeURIComponent(item.id)}`}>{item.concept}</Link>,
    supplier: <DeferredSection promise={result.suppliers} retry={() => loadSupplierOptions(Number(workspaceId), base)} loadingLabel={t('Loading suppliers…', 'Cargando proveedores…')} errorMessage={t('Supplier names could not be loaded.', 'No se pudieron cargar los proveedores.')} retryLabel={t('Try again', 'Volver a intentar')} fallback={<span role="status" aria-busy="true">{item.supplierId}<span className="sr-only"> {t('Loading suppliers…', 'Cargando proveedores…')}</span></span>}>{(suppliers) => suppliers.find(s => s.id === item.supplierId)?.name ?? item.supplierId}</DeferredSection>,
    dueOn: item.dueOn,
    amount: item.amount,
    currency: item.currency,
    status: item.status === 'converted' ? t('Converted', 'Convertido') : t('Expected', 'Previsto'),
   }
   return <tr key={item.id}>{visibleColumns.map((column) => <td key={column.key}>{cells[column.key as keyof typeof cells]}</td>)}</tr>
  })}</tbody></table></div>
 </>}</div>
}

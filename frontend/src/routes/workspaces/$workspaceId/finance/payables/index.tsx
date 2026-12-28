import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { buttonVariants } from '../../../../../components/ui/button'
import { useEffect, useState } from 'react'
import { z } from 'zod'
import { useLocale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { loadPayables } from '../../../../../server/finance-payables'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../server/list-views'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/')({
 validateSearch: z.object({ filter: z.enum(['open', 'paid', 'canceled', 'all']).optional().catch(undefined) }),
 staleTime: 0,
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, columns: null }
  const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables`
  const [result, columnsResult] = await Promise.all([
   loadPayables({ data: { workspaceId } }),
   loadWorkspaceListColumns({ data: { workspaceId, list: 'finance.payables' } }),
  ])
  if (result.status === 'signed-out' || columnsResult.status === 'signed-out') throwSignedOut({ returnTo })
  if (result.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
  const columns = columnsResult.status === 'ok' ? columnsResult.columns : null
  if (result.status !== 'ok') return { ...result, columns }
  const suppliers = await Promise.allSettled([false, true].map(archived => loadSupplierList({ data: { workspaceId, archived } }))); return { ...result, columns, canReadSuppliers: suppliers.some(s => s.status === 'fulfilled' && s.value.status === 'ok' && s.value.data.canRead), partial: suppliers.some(s => s.status === 'rejected' || s.value.status !== 'ok'), suppliers: suppliers.flatMap(s => s.status === 'fulfilled' && s.value.status === 'ok' && s.value.data.canRead ? s.value.data.suppliers : []) }
 },
 component: Page,
})
function Page() {
 const { filter = 'open' } = Route.useSearch()
 const pageLocale = useLocale()
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
 const workspaceNumber = Number(workspaceId)
 const [columns, setColumns] = useState<ListColumnsState | null>(result.columns)
 useEffect(() => { setColumns(result.columns) }, [result.columns])
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en
 if (result.status !== 'ok') return <div><h1>{t('Payables','Cuentas por pagar')}</h1><p>{t('You cannot view payables in this workspace.','No puedes ver cuentas por pagar en este espacio de trabajo.')}</p></div>
 const status=(s:string)=>({open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),partial:t('Partially paid','Pago parcial'),paid:t('Paid','Pagada'),canceled:t('Canceled','Cancelada')}[s]??s)
 const bills = result.data.payables.filter(item => filter === 'all' || (filter === 'open' ? !['paid', 'canceled'].includes(item.status) : item.status === filter)).sort((a,b) => a.dueOn.localeCompare(b.dueOn))
 const columnOptions = [
  { key: 'supplier', label: t('Supplier', 'Proveedor') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'outstanding', label: t('Amount due', 'Importe pendiente') },
  { key: 'status', label: t('Status', 'Estado') },
 ]
 const visibleColumns = visibleColumnPrefs(columnOptions, columns, columns?.fixed ?? ['supplier'])
 return <div className="space-y-4">
  <header className="flex flex-wrap items-center justify-between gap-3">
   <h1 className="text-2xl font-bold">{t('Payables','Cuentas por pagar')}</h1>
   {result.data.canCreate && <Link className={buttonVariants({ className: "h-auto min-h-11 text-center" })} href={`${base}/new?filter=${filter}`}>{t('Record a supplier bill','Registrar factura de proveedor')}</Link>}
  </header>
 <div className="flex flex-wrap gap-x-5 gap-y-1 [&_a]:py-3 [&_a]:underline">
 <Link href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`}>{t('Expected expenses','Gastos previstos')}</Link>
 {result.data.canCreate && <Link href={`/workspaces/${workspaceId}/finance/expected-expenses/new`}>{t('Plan an expense','Prever un gasto')}</Link>}
 {result.canReadSuppliers && <Link href={`/workspaces/${workspaceId}/finance/suppliers`}>{t('Suppliers','Proveedores')}</Link>}
 </div>
 <nav aria-label={t('Bill status','Estado de factura')} className="flex flex-wrap gap-1 border-b">
  {Object.entries({open:t('Outstanding','Pendientes'),paid:t('Paid','Pagadas'),canceled:t('Canceled','Canceladas'),all:t('All','Todas')}).map(([value,label]) => <Link key={value} activeOptions={{ exact: true }} aria-current={filter === value ? 'page' : undefined} className={filter === value ? "rounded-md bg-accent px-2 py-3 font-bold underline" : "px-2 py-3"} href={`${base}?filter=${value}`}>{label}</Link>)}
 </nav>
 {result.partial && <p role="status">{t('Some supplier names are unavailable.', 'Algunos nombres de proveedores no están disponibles.')}</p>}
 {bills.length === 0 ? <p>{result.data.payables.length ? <Link className="underline" href={`${base}?filter=all`}>{t('No matches. Show all bills', 'Sin resultados. Ver todas las facturas')}</Link> : t('No visible supplier bills.','No hay facturas visibles de proveedores.')}</p> : <>
  {columns && <div className="flex flex-wrap items-center gap-2">
   <ServerColumnSelector
    workspaceId={workspaceNumber}
    listKey="finance.payables"
    csrf={result.csrf}
    columns={columns}
    options={columnOptions}
    fixedKeys={['supplier']}
    locale={result.data.locale === 'es' ? 'es' : 'en'}
    panelId="finance-payables-columns"
    onColumnsChange={setColumns}
   />
  </div>}
  <ResponsiveTable name={t('Payables','Cuentas por pagar')} columns={visibleColumns}>
   {bills.map(item => {
   const cells = {
    supplier: <Link href={`${base}/${encodeURIComponent(item.id)}?filter=${filter}`}>{result.suppliers.find(s => s.id === item.supplierId)?.name ?? t('Supplier unavailable','Proveedor no disponible')} {item.documentNumber}</Link>,
    dueOn: item.dueOn,
    outstanding: <>{item.outstanding} {item.currency}</>,
    status: status(item.status),
   }
   return <ResponsiveRow key={item.id} columns={visibleColumns} cells={cells} rowHeader="supplier" numeric={['outstanding']} />
  })}
  </ResponsiveTable>
 </>}</div>
}

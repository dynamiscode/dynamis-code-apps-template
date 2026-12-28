import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { buttonVariants } from '../../../../../components/ui/button'
import { z } from 'zod'
import { useLocale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { loadPayables } from '../../../../../server/finance-payables'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/')({
 validateSearch: z.object({ filter: z.enum(['open', 'paid', 'canceled', 'all']).optional().catch(undefined) }),
 staleTime: 0,
 loader: async ({ params }) => { const workspaceId = Number(params.workspaceId); if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }; const result = await loadPayables({ data: { workspaceId } }); if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables` }); if (result.status !== 'ok') return result; const suppliers = await Promise.allSettled([false, true].map(archived => loadSupplierList({ data: { workspaceId, archived } }))); return { ...result, canReadSuppliers: suppliers.some(s => s.status === 'fulfilled' && s.value.status === 'ok' && s.value.data.canRead), partial: suppliers.some(s => s.status === 'rejected' || s.value.status !== 'ok'), suppliers: suppliers.flatMap(s => s.status === 'fulfilled' && s.value.status === 'ok' && s.value.data.canRead ? s.value.data.suppliers : []) } },
 component: Page,
})
function Page() {
 const { filter = 'open' } = Route.useSearch()
 const pageLocale = useLocale()
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en
 if (result.status !== 'ok') return <div><h1>{t('Payables','Cuentas por pagar')}</h1><p>{t('You cannot view payables in this workspace.','No puedes ver cuentas por pagar en este espacio de trabajo.')}</p></div>
 const status=(s:string)=>({open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),partial:t('Partially paid','Pago parcial'),paid:t('Paid','Pagada'),canceled:t('Canceled','Cancelada')}[s]??s)
 const bills = result.data.payables.filter(item => filter === 'all' || (filter === 'open' ? !['paid', 'canceled'].includes(item.status) : item.status === filter)).sort((a,b) => a.dueOn.localeCompare(b.dueOn))
 const visibleColumns = [
  { key: 'supplier', label: t('Supplier', 'Proveedor') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'outstanding', label: t('Amount due', 'Importe pendiente') },
  { key: 'status', label: t('Status', 'Estado') },
 ]
 return <div className="space-y-4">
  <header className="flex flex-wrap items-center justify-between gap-3">
   <h1 className="text-2xl font-bold">{t('Payables','Cuentas por pagar')}</h1>
   {result.data.canCreate && <a className={buttonVariants({ className: "h-auto min-h-11 text-center" })} href={`${base}/new?filter=${filter}`}>{t('Record a supplier bill','Registrar factura de proveedor')}</a>}
  </header>
 <div className="flex flex-wrap gap-x-5 gap-y-1 [&_a]:py-3 [&_a]:underline">
 <a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`}>{t('Expected expenses','Gastos previstos')}</a>
 {result.data.canCreate && <a href={`/workspaces/${workspaceId}/finance/expected-expenses/new`}>{t('Plan an expense','Prever un gasto')}</a>}
 {result.canReadSuppliers && <a href={`/workspaces/${workspaceId}/finance/suppliers`}>{t('Suppliers','Proveedores')}</a>}
 </div>
 <nav aria-label={t('Bill status','Estado de factura')} className="flex flex-wrap gap-1 border-b">
  {Object.entries({open:t('Outstanding','Pendientes'),paid:t('Paid','Pagadas'),canceled:t('Canceled','Canceladas'),all:t('All','Todas')}).map(([value,label]) => <a key={value} aria-current={filter === value ? 'page' : undefined} className={filter === value ? "rounded-md bg-accent px-2 py-3 font-bold underline" : "px-2 py-3"} href={`${base}?filter=${value}`}>{label}</a>)}
 </nav>
 {result.partial && <p role="status">{t('Some supplier names are unavailable.', 'Algunos nombres de proveedores no están disponibles.')}</p>}
 {bills.length === 0 ? <p>{result.data.payables.length ? <a className="underline" href={`${base}?filter=all`}>{t('No matches. Show all bills', 'Sin resultados. Ver todas las facturas')}</a> : t('No visible supplier bills.','No hay facturas visibles de proveedores.')}</p> : <>
  <ResponsiveTable name={t('Payables','Cuentas por pagar')} columns={visibleColumns}>
   {bills.map(item => {
   const cells = {
    supplier: <a href={`${base}/${encodeURIComponent(item.id)}?filter=${filter}`}>{result.suppliers.find(s => s.id === item.supplierId)?.name ?? t('Supplier unavailable','Proveedor no disponible')} {item.documentNumber}</a>,
    dueOn: item.dueOn,
    outstanding: <>{item.outstanding} {item.currency}</>,
    status: status(item.status),
   }
   return <ResponsiveRow key={item.id} columns={visibleColumns} cells={cells} rowHeader="supplier" numeric={['outstanding']} />
  })}
  </ResponsiveTable>
 </>}</div>
}

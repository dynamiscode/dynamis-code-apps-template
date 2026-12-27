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
 if (result.status !== 'ok') return <div><h1>Payables unavailable</h1><p>You cannot view payables in this workspace.</p></div>
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en; const status=(s:string)=>({open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),partial:t('Partially paid','Pago parcial'),paid:t('Paid','Pagada'),canceled:t('Canceled','Cancelada')}[s]??s)
 const bills = result.data.payables.filter(item => filter === 'all' || (filter === 'open' ? !['paid', 'canceled'].includes(item.status) : item.status === filter)).sort((a,b) => a.dueOn.localeCompare(b.dueOn))
 return <div className="space-y-6"><h1 className="text-2xl font-bold">{t('Payables','Cuentas por pagar')}</h1><p>{t('Supplier bills are separate from payments.','Las facturas de proveedores son independientes de los pagos.')}</p><p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`}>{t('Expected expenses','Gastos previstos')}</a></p>{result.data.canCreate && <a href={`${base}/new`}>{t('Record a supplier bill','Registrar factura de proveedor')}</a>}
 {result.data.canCreate && <a href={`/workspaces/${workspaceId}/finance/expected-expenses/new`}>{t('Plan an expense','Prever un gasto')}</a>}
 {result.canReadSuppliers && <a href={`/workspaces/${workspaceId}/finance/suppliers`}>{t('Suppliers','Proveedores')}</a>}
 <nav aria-label={t('Bill status','Estado de factura')} className="flex flex-wrap gap-4">
  {Object.entries({open:t('Outstanding','Pendientes'),paid:t('Paid','Pagadas'),canceled:t('Canceled','Canceladas'),all:t('All','Todas')}).map(([value,label]) => <a key={value} aria-current={filter === value ? 'page' : undefined} className="py-3 aria-current:font-bold aria-current:underline" href={`${base}?filter=${value}`}>{label}</a>)}
 </nav>
 {result.partial && <p role="status">{t('Some supplier names are unavailable.', 'Algunos nombres de proveedores no están disponibles.')}</p>}
 {bills.length === 0 ? <p>{t('No visible supplier bills.','No hay facturas visibles de proveedores.')}</p> : <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th>{t('Supplier','Proveedor')}</th><th>{t('Due date','Vencimiento')}</th><th>{t('Amount due','Importe pendiente')}</th><th>{t('Status','Estado')}</th></tr></thead><tbody>{bills.map(item => <tr key={item.id}><td><a href={`${base}/${encodeURIComponent(item.id)}?filter=${filter}`}>{result.suppliers.find(s => s.id === item.supplierId)?.name ?? t('Supplier unavailable','Proveedor no disponible')} {item.documentNumber}</a></td><td>{item.dueOn}</td><td>{item.outstanding} {item.currency}</td><td>{status(item.status)}</td></tr>)}</tbody></table></div>}</div>
}

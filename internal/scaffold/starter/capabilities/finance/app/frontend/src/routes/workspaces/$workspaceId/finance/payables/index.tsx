import { createFileRoute } from '@tanstack/react-router'
import { loadPayables } from '../../../../../server/finance-payables'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/')({
 staleTime: 0,
 loader: async ({ params }) => { const workspaceId = Number(params.workspaceId); if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }; const result = await loadPayables({ data: { workspaceId } }); if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables` }); if (result.status !== 'ok') return result; const suppliers = await Promise.all([false, true].map(archived => loadSupplierList({ data: { workspaceId, archived } }))); return { ...result, suppliers: suppliers.flatMap(item => item.status === 'ok' && item.data.canRead ? item.data.suppliers : []) } },
 component: Page,
})
function Page() {
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
 if (result.status !== 'ok') return <div><h1>Payables unavailable</h1><p>You cannot view payables in this workspace.</p></div>
 const t = (en: string, es: string) => result.data.locale === 'es' ? es : en; const status=(s:string)=>({open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),partial:t('Partially paid','Pago parcial'),paid:t('Paid','Pagada'),canceled:t('Canceled','Cancelada')}[s]??s)
 return <div className="space-y-6"><h1 className="text-2xl font-bold">{t('Payables','Cuentas por pagar')}</h1><p>{t('Supplier bills are separate from payments.','Las facturas de proveedores son independientes de los pagos.')}</p><p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`}>{t('Expected expenses','Gastos previstos')}</a></p>{result.data.canCreate && <a href={`${base}/new`}>{t('Record a supplier bill','Registrar factura de proveedor')}</a>}{result.data.payables.length === 0 ? <p>{t('No visible supplier bills.','No hay facturas visibles de proveedores.')}</p> : <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th>{t('Supplier','Proveedor')}</th><th>{t('Due date','Vencimiento')}</th><th>{t('Amount due','Importe pendiente')}</th><th>{t('Status','Estado')}</th></tr></thead><tbody>{result.data.payables.map(item => <tr key={item.id}><td><a href={`${base}/${encodeURIComponent(item.id)}`}>{result.suppliers.find(s => s.id === item.supplierId)?.name ?? item.supplierId}</a></td><td>{item.dueOn}</td><td>{item.outstanding} {item.currency}</td><td>{status(item.status)}</td></tr>)}</tbody></table></div>}</div>
}

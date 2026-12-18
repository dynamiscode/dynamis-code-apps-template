import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleSupplierForm, loadSupplierDetail } from '../../../../../server/finance-suppliers'
import { loadDebts, loadDebt } from '../../../../../server/finance-debts'
import { loadPayables } from '../../../../../server/finance-payables'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

const flag = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
export const Route = createFileRoute('/workspaces/$workspaceId/finance/suppliers/$supplierId')({
  validateSearch: z.object({ archived: flag, saved: flag }),
  server: { handlers: { POST: ({ request, params }) => handleSupplierForm(request, params.workspaceId, params.supplierId) } },
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadSupplierDetail({ data: { workspaceId, supplierId: params.supplierId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/suppliers/${encodeURIComponent(params.supplierId)}` })
    if (result.status !== 'ok') return result
    let debtHistory = null
    try {
      const debts = await loadDebts({ data: { workspaceId } })
      if (debts.status === 'ok' && debts.data.canRead) {
        const related = debts.data.debts.filter(debt => debt.supplierId === params.supplierId)
        const details = await Promise.all(related.map(debt => loadDebt({ data: { workspaceId, id: String(debt.id) } })))
        if (!details.some(detail => detail.status !== 'ok')) debtHistory = details.flatMap(detail => detail.status === 'ok' ? [detail.data] : [])
      }
    } catch { debtHistory = null }
    const bills = await loadPayables({ data: { workspaceId } })
    return { ...result, debtHistory, bills: bills.status === 'ok' ? bills.data.payables.filter(item => item.supplierId === params.supplierId) : null }
  },
  component: SupplierPage,
})
function SupplierPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/suppliers${search.archived === '1' ? '?archived=1' : ''}`
  if (result.status !== 'ok') return <div><h1>Supplier unavailable</h1><p>You cannot view this supplier, or it does not exist.</p><a href={back}>Back to suppliers</a></div>
  const { supplier, links, canUpdate, canLink, locale } = result.data
  const es = locale === 'es'
  return <div className="max-w-2xl space-y-6"><a href={back}>{es ? 'Volver a proveedores' : 'Back to suppliers'}</a><h1 className="text-2xl font-bold">{supplier.name}</h1>
    {search.saved === '1' && <p role="status">{es ? 'Proveedor guardado.' : 'Supplier saved.'}</p>}
    <p>{supplier.archived ? (es ? 'Archivado' : 'Archived') : (es ? 'Activo' : 'Active')}</p>
    <dl className="space-y-2"><dt>{es ? 'Correo electrónico' : 'Email'}</dt><dd>{supplier.email || '—'}</dd><dt>{es ? 'Teléfono' : 'Phone'}</dt><dd>{supplier.phone || '—'}</dd><dt>{es ? 'Notas' : 'Notes'}</dt><dd className="whitespace-pre-wrap">{supplier.notes || '—'}</dd></dl>
    {result.debtHistory !== null && result.debtHistory !== undefined && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Deudas vinculadas' : 'Linked debts'}</h2>{result.debtHistory.length === 0 ? <p>{es ? 'No hay deudas vinculadas.' : 'No linked debts.'}</p> : <ul className="space-y-4">{result.debtHistory.map(({debt, history}) => <li key={debt.id}><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts/${debt.id}`}>{debt.direction === 'owe' ? (es ? 'Debemos' : 'We owe') : (es ? 'Nos deben' : 'Owed to us')} · {debt.outstanding} {debt.currency}</a><p>{debt.outstandingMinor === '0' ? (es ? 'Saldada' : 'Settled') : (es ? 'Activa' : 'Active')}</p><h3>{es ? 'Pagos del principal' : 'Principal repayments'}</h3>{history.length === 0 ? <p>{es ? 'Sin pagos registrados.' : 'No repayments recorded.'}</p> : <ul>{history.map(payment => <li key={payment.id}>{payment.effectiveOn} · {payment.amount} {debt.currency} · {es ? 'Movimiento' : 'Movement'} {payment.movementId}{payment.reversed && (es ? ' · Revertido' : ' · Reversed')}</li>)}</ul>}</li>)}</ul>}</section>}
    {result.bills !== null && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Facturas del proveedor' : 'Supplier bills'}</h2>{result.bills.length ? <ul>{result.bills.map(bill => <li key={bill.id}><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(bill.id)}`}>{bill.dueOn} — {bill.outstanding} {bill.currency} — {bill.status}</a></li>)}</ul> : <p>{es ? 'No hay facturas visibles.' : 'No visible bills.'}</p>}</section>}
    <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Clientes vinculados' : 'Linked clients'}</h2>{links.length ? <ul className="space-y-2">{links.map(link => <li key={link.clientId}><a href={`/workspaces/${encodeURIComponent(workspaceId)}/clients/${encodeURIComponent(link.clientId)}`}>{link.name}</a></li>)}</ul> : <p>{es ? 'No hay vínculos visibles.' : 'No visible links.'}</p>}
      {canLink && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/clients`}>{es ? 'Buscar un cliente' : 'Find a client'}</a>{es ? ' y copia el ID de su dirección.' : ' and copy the ID from its address.'}</p>}
      {canLink && result.csrf && <form method="post" className="space-y-3"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="revision" value={supplier.revision}/><input type="hidden" name="action" value="link"/><div><label htmlFor="client-id">{es ? 'ID del cliente existente' : 'Existing client ID'}</label><Input id="client-id" name="clientId" required /></div><p>{es ? 'El vínculo no concede permisos adicionales.' : 'Linking does not grant additional permissions.'}</p><button className={buttonVariants()} type="submit">{es ? 'Vincular cliente' : 'Link client'}</button></form>}
    </section>
    {canUpdate && result.csrf && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Editar proveedor' : 'Edit supplier'}</h2><form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="revision" value={supplier.revision}/><div><label htmlFor="supplier-name">{es ? 'Nombre' : 'Name'}</label><Input id="supplier-name" name="name" defaultValue={supplier.name} maxLength={200} required /></div><div><label htmlFor="supplier-email">{es ? 'Correo electrónico' : 'Email'}</label><Input id="supplier-email" name="email" type="email" defaultValue={supplier.email} /></div><div><label htmlFor="supplier-phone">{es ? 'Teléfono' : 'Phone'}</label><Input id="supplier-phone" name="phone" type="tel" defaultValue={supplier.phone} /></div><div><label htmlFor="supplier-notes">{es ? 'Notas' : 'Notes'}</label><textarea id="supplier-notes" name="notes" defaultValue={supplier.notes} className="min-h-24 w-full rounded border bg-background px-3 py-2" /></div><div><label htmlFor="supplier-status">{es ? 'Estado' : 'Status'}</label><select id="supplier-status" name="archived" defaultValue={supplier.archived ? '1' : '0'} className="min-h-11 w-full rounded border bg-background px-3"><option value="0">{es ? 'Activo' : 'Active'}</option><option value="1">{es ? 'Archivado' : 'Archived'}</option></select></div><p>{es ? 'Archivar conserva el historial financiero.' : 'Archiving retains financial history.'}</p><button className={buttonVariants()} type="submit">{es ? 'Guardar cambios' : 'Save changes'}</button></form></section>}
  </div>
}

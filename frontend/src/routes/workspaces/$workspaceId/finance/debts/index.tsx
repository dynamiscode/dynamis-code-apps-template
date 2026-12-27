import { useLocale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { loadDebts } from '../../../../../server/finance-debts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/')({
 staleTime: 0,
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadDebts({ data: { workspaceId } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts` })
  return result
 },
 component: DebtsPage,
})
function DebtsPage() {
 const pageLocale = useLocale()
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 if (result.status !== 'ok') return <div><h1>Debts</h1><p>Debt information is unavailable or you do not have permission to view it.</p></div>
 const es = pageLocale === 'es'
 return <div className="space-y-6"><div className="flex flex-wrap items-center justify-between gap-3"><h1 className="text-2xl font-bold">{es ? 'Deudas' : 'Debts'}</h1>{result.data.canCreate && <Link className={buttonVariants()} href={`${base}/new`}>{es ? 'Registrar deuda' : 'Record debt'}</Link>}</div>
  <p>{es ? 'El principal no es ingreso ni gasto. Los intereses y cargos se registran por separado.' : 'Principal is not income or expense. Record interest and fees separately.'}</p>
  {!result.data.canRead ? <p>{es ? 'No tienes permiso para ver deudas.' : 'You do not have permission to view debts.'}</p> : result.data.debts.length === 0 ? <p>{es ? 'Todavía no hay deudas.' : 'No debts yet.'}</p> : <ul className="space-y-4">{result.data.debts.map(debt => <li key={debt.id} className="border-b pb-3"><Link href={`${base}/${debt.id}`}>{debt.counterparty}</Link><p>{debt.direction === 'owe' ? (es ? 'Debemos' : 'We owe') : (es ? 'Nos deben' : 'Owed to us')} · {debt.outstanding} · {debt.outstandingMinor === '0' ? (es ? 'Saldada' : 'Settled') : (es ? 'Activa' : 'Active')}</p></li>)}</ul>}
 </div>
}

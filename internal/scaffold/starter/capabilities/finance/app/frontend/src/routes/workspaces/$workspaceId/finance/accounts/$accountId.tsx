import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleFinanceForm, loadFinanceDetail } from '../../../../../server/finance-accounts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/$accountId')({
  validateSearch: z.object({ archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  server: { handlers: { POST: ({ request, params }) => handleFinanceForm(request, params.workspaceId, params.accountId) } },
  staleTime: 0,
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadFinanceDetail({ data: { workspaceId, accountId: params.accountId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/accounts/${encodeURIComponent(params.accountId)}` })
    return result
  },
  component: AccountPage,
})

function AccountPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const params = new URLSearchParams()
  if (search.archived === '1') params.set('archived', '1')
  if ((search.page ?? 1) > 1) params.set('page', String(search.page))
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts${params.toString() ? `?${params}` : ''}`
  if (result.status !== 'ok') return <div><h1>Account unavailable</h1><p>You cannot view this account, or it does not exist.</p><a href={back}>Back to accounts</a></div>
  const { account, movements, canUpdate, locale } = result.data
  const es = locale === 'es'
  return <div className="space-y-6"><a href={back}>{es ? 'Volver a cuentas' : 'Back to accounts'}</a><h1 className="text-2xl font-bold">{account.name}</h1>
    {search.saved === '1' && <p role="status">{es ? 'Cuenta guardada.' : 'Account saved.'}</p>}
    <p>{account.archived ? (es ? 'Archivada' : 'Archived') : (es ? 'Activa' : 'Active')}</p>
    <dl><dt>{es ? 'Saldo actual' : 'Current balance'}</dt><dd>{account.balance}</dd><dt>{es ? 'Saldo inicial' : 'Opening balance'}</dt><dd>{account.openingAmount}</dd><dt>{es ? 'Fecha efectiva' : 'Effective date'}</dt><dd>{account.openingOn}</dd><dt>{es ? 'Referencia de respaldo' : 'Support reference'}</dt><dd>{account.openingReference}</dd></dl>
    <p>{es ? 'Una referencia de texto no verifica el documento original.' : 'A text reference does not verify the original document.'}</p>
    <section><h2 className="text-xl font-semibold">{es ? 'Movimientos' : 'Movements'}</h2><div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th>{es ? 'Fecha' : 'Date'}</th><th>{es ? 'Origen' : 'Source'}</th><th>{es ? 'Importe' : 'Amount'}</th></tr></thead><tbody>{movements.map(movement => <tr key={movement.id}><td>{movement.date}</td><td>{movement.sourceType === 'opening' ? (es ? 'Saldo inicial' : 'Opening balance') : movement.sourceType}</td><td>{movement.amount}</td></tr>)}</tbody></table></div></section>
    {canUpdate && result.csrf && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Cambiar cuenta' : 'Change account'}</h2><form method="post" className="space-y-3"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="returnPage" value={search.page ?? 1}/><input type="hidden" name="revision" value={account.revision}/><div><label htmlFor="account-name">{es ? 'Nombre' : 'Name'}</label><Input id="account-name" name="name" defaultValue={account.name} maxLength={200} required /></div><div><label htmlFor="account-status">{es ? 'Estado' : 'Status'}</label><select id="account-status" name="archived" className="min-h-11 w-full rounded border bg-background px-3" defaultValue={account.archived ? '1' : '0'}><option value="0">{es ? 'Activa' : 'Active'}</option><option value="1">{es ? 'Archivada' : 'Archived'}</option></select></div><button className={buttonVariants()} type="submit">{es ? 'Guardar cambios' : 'Save changes'}</button></form></section>}
  </div>
}

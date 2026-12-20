import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleFinanceForm, loadFinanceDetail } from '../../../../../server/finance-accounts'
import { handleMovementForm } from '../../../../../server/finance-movements'
import { handleTransferForm } from '../../../../../server/finance-transfers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { closingSearch, ClosingReturn } from '../../../../../components/finance-closing-return'
import { comparisonSearch, ComparisonReturn } from '../../../../../components/finance-comparison-return'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { useLocale } from '../../../../../lib/locale'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/accounts/$accountId')({
  validateSearch: z.object({ ...closingSearch, ...comparisonSearch, positionAsOf: z.string().optional().catch(undefined), archived: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), movementSaved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) }),
  server: { handlers: { POST: async ({ request, params }) => {
    const form = await request.clone().formData()
    return form.has('transferAction') ? handleTransferForm(request, params.workspaceId, params.accountId) : form.has('movementAction') ? handleMovementForm(request, params.workspaceId, params.accountId) : handleFinanceForm(request, params.workspaceId, params.accountId)
  } } },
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
  const pageLocale = useLocale()
  const params = new URLSearchParams()
  if (search.archived === '1') params.set('archived', '1')
  if ((search.page ?? 1) > 1) params.set('page', String(search.page))
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts${params.toString() ? `?${params}` : ''}`
  if (result.status !== 'ok') return <div><h1>{pageLocale === 'es' ? 'Cuenta no disponible' : 'Account unavailable'}</h1><p>{pageLocale === 'es' ? 'No puedes ver esta cuenta o no existe.' : 'You cannot view this account, or it does not exist.'}</p><a href={back}>{pageLocale === 'es' ? 'Volver a cuentas' : 'Back to accounts'}</a><ClosingReturn workspaceId={workspaceId} search={search} locale={pageLocale}/></div>
  const { account, movements, canUpdate, canRecord, canCorrect, canTransfer, canCorrectTransfer, locale } = result.data
  const es = locale === 'es'
  return <div className="space-y-6"><a href={back}>{es ? 'Volver a cuentas' : 'Back to accounts'}</a><ClosingReturn workspaceId={workspaceId} search={search} locale={locale}/><ComparisonReturn workspaceId={workspaceId} search={search} locale={locale}/>{search.positionAsOf && <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/position?${new URLSearchParams({ asOf: search.positionAsOf })}`}>{es ? 'Volver a situación financiera' : 'Back to financial position'}</a></p>}<h1 className="text-2xl font-bold">{account.name}</h1>
    {search.saved === '1' && <p role="status">{es ? 'Cuenta guardada.' : 'Account saved.'}</p>}
    {search.movementSaved === '1' && <p role="status">{es ? 'Movimiento guardado.' : 'Movement saved.'}</p>}
    {canRecord && result.csrf && <form method="post" className="flex flex-wrap gap-2"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="returnPage" value={search.page ?? 1}/><button className={buttonVariants()} name="movementAction" value="start-in">{es ? 'Registrar ingreso' : 'Record money in'}</button><button className={buttonVariants()} name="movementAction" value="start-out">{es ? 'Registrar gasto' : 'Record money out'}</button></form>}
    {canTransfer && result.csrf && <form method="post"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="returnPage" value={search.page ?? 1}/><button className={buttonVariants({ variant: 'outline' })} name="transferAction" value="start">{es ? 'Transferir fondos' : 'Transfer funds'}</button></form>}
    <p>{account.archived ? (es ? 'Archivada' : 'Archived') : (es ? 'Activa' : 'Active')}</p>
    <dl><dt>{es ? 'Saldo actual' : 'Current balance'}</dt><dd>{account.balance}</dd><dt>{es ? 'Saldo inicial' : 'Opening balance'}</dt><dd>{account.openingAmount}</dd><dt>{es ? 'Fecha efectiva' : 'Effective date'}</dt><dd>{account.openingOn}</dd><dt>{es ? 'Referencia de respaldo' : 'Support reference'}</dt><dd>{account.openingReference}</dd></dl>
    <FinanceEvidence workspaceId={workspaceId} locale={locale} reference={account.openingReference} />
    <section id="movements"><h2 className="text-xl font-semibold">{es ? 'Movimientos' : 'Movements'}</h2><div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th>{es ? 'Fecha' : 'Date'}</th><th>{es ? 'Origen' : 'Source'}</th><th>{es ? 'Concepto' : 'Concept'}</th><th>{es ? 'Categoría' : 'Category'}</th><th>{es ? 'Importe' : 'Amount'}</th><th>{es ? 'Acciones' : 'Actions'}</th></tr></thead><tbody>{movements.map(movement => <tr id={`movement-${movement.id}`} key={movement.id}><td>{movement.date}</td><td>{movement.transferId ? (es ? 'Transferencia' : 'Transfer') : movement.sourceType === 'opening' ? (es ? 'Saldo inicial' : 'Opening balance') : movement.sourceType === 'provider_settlement' && movement.settlementId ? <a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/settlements/${encodeURIComponent(movement.settlementId)}${search.positionAsOf ? `?${new URLSearchParams({ positionAsOf: search.positionAsOf })}` : ''}`}>{es ? 'Liquidación bancaria' : 'Bank settlement'}</a> : movement.sourceType}{movement.originalMovementId && <span> {movements.some(original => original.id === movement.originalMovementId) ? <a href={`#movement-${encodeURIComponent(movement.originalMovementId)}`}>{es ? 'Ver movimiento original' : 'View original movement'}</a> : <span>{es ? 'Movimiento original' : 'Original movement'}: {movement.originalMovementId}</span>}</span>}</td><td>{movement.description}{movement.counterparty && <p>{es ? 'Contraparte' : 'Counterparty'}: {movement.counterparty}</p>}{movement.reference && <p>{es ? 'Referencia (solo texto)' : 'Reference (text only)'}: {movement.reference}</p>}{movement.reason && <p>{es ? 'Motivo' : 'Reason'}: {movement.reason}</p>}</td><td>{movement.category}</td><td>{movement.amount}</td><td>{movement.transactionId && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/transactions?details=${encodeURIComponent(movement.transactionId)}`}>{es ? 'Ver transacción' : 'View transaction'}</a>}{movement.transferId && movement.counterpartAccountId && movement.counterpartMovementId && <a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(movement.counterpartAccountId)}#movement-${encodeURIComponent(movement.counterpartMovementId)}`}>{es ? 'Ver otro movimiento' : 'View other movement'}</a>}{movement.corrected && <span>{es ? ' Corregido' : ' Corrected'}</span>}{canCorrectTransfer && result.csrf && movement.transferId && movement.direction === 'out' && !movement.originalMovementId && !movement.corrected && <form method="post"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="transferId" value={movement.transferId}/><input type="hidden" name="destinationAccountId" value={movement.counterpartAccountId}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="returnPage" value={search.page ?? 1}/><button className={buttonVariants({ variant: 'outline' })} name="transferAction" value="start-correction">{es ? 'Corregir transferencia' : 'Correct transfer'}</button></form>}{canCorrect && result.csrf && movement.sourceType === 'direct' && !movement.corrected && <form method="post"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="movementId" value={movement.id}/><button className={buttonVariants({ variant: 'outline' })} name="movementAction" value="start-correction">{es ? 'Corregir' : 'Correct'}</button></form>}</td></tr>)}</tbody></table></div></section>
    {canUpdate && result.csrf && <section className="space-y-3"><h2 className="text-xl font-semibold">{es ? 'Cambiar cuenta' : 'Change account'}</h2><form method="post" className="space-y-3"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={es ? 'es' : 'en'}/><input type="hidden" name="returnArchived" value={search.archived === '1' ? '1' : ''}/><input type="hidden" name="returnPage" value={search.page ?? 1}/><input type="hidden" name="revision" value={account.revision}/><div><label htmlFor="account-name">{es ? 'Nombre' : 'Name'}</label><Input id="account-name" name="name" defaultValue={account.name} maxLength={200} required /></div><div><label htmlFor="account-status">{es ? 'Estado' : 'Status'}</label><select id="account-status" name="archived" className="min-h-11 w-full rounded border bg-background px-3" defaultValue={account.archived ? '1' : '0'}><option value="0">{es ? 'Activa' : 'Active'}</option><option value="1">{es ? 'Archivada' : 'Archived'}</option></select></div><button className={buttonVariants()} type="submit">{es ? 'Guardar cambios' : 'Save changes'}</button></form></section>}
  </div>
}

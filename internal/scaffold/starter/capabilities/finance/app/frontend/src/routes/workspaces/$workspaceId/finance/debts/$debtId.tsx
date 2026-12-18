import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleDebtForm, loadDebt } from '../../../../../server/finance-debts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/$debtId')({
 validateSearch: z.object({ saved: z.union([z.string(),z.number()]).transform(String).optional().catch(undefined) }),
 server: { handlers: { POST: ({ request, params }) => handleDebtForm(request,params.workspaceId,params.debtId) } }, staleTime:0,
 loader: async ({params}) => {
  const workspaceId=Number(params.workspaceId); if(!Number.isSafeInteger(workspaceId)||workspaceId<1) return {status:'denied' as const}
  const result=await loadDebt({data:{workspaceId,id:params.debtId}})
  if(result.status==='signed-out') throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/${encodeURIComponent(params.debtId)}`})
  return result
 }, component:DebtPage,
})
function DebtPage() {
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const search=Route.useSearch(); const back=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 if(result.status!=='ok') return <div><h1>Debt unavailable</h1><p>You cannot view this debt or its related records, or it does not exist.</p><a href={back}>Back to debts</a></div>
 const {debt,history,movements,canRepay,locale}=result.data; const es=locale==='es'; const eligible=movements.filter(m=>m.currency===debt.currency && m.effectiveOn>=debt.startOn && m.direction===(debt.direction==='owe'?'out':'in'))
 return <div className="max-w-2xl space-y-6"><a href={back}>{es?'Volver a deudas':'Back to debts'}</a><h1 className="text-2xl font-bold">{debt.counterparty}</h1>{search.saved==='1' && <p role="status">{es?'Deuda guardada.':'Debt saved.'}</p>}
  <dl className="space-y-2"><dt>{es?'Dirección':'Direction'}</dt><dd>{debt.direction==='owe'?(es?'Debemos':'We owe'):(es?'Nos deben':'Owed to us')}</dd><dt>{es?'Estado':'Status'}</dt><dd>{debt.outstandingMinor==='0'?(es?'Saldada':'Settled'):(es?'Activa':'Active')}</dd><dt>{es?'Principal original':'Original principal'}</dt><dd>{debt.principal} {debt.currency}</dd><dt>{es?'Principal pendiente':'Principal outstanding'}</dt><dd>{debt.outstanding} {debt.currency}</dd><dt>{es?'Fecha de inicio':'Start date'}</dt><dd>{debt.startOn}</dd>{debt.movementId && <><dt>{es?'Movimiento del préstamo':'Loan movement'}</dt><dd>{debt.movementId}</dd></>}</dl>
  <p>{es?'El principal no es ingreso ni gasto. Los intereses y cargos se registran por separado.':'Principal is not income or expense. Interest and fees are recorded separately.'}</p>
  <section className="space-y-3"><h2 className="text-xl font-semibold">{es?'Historial de pagos del principal':'Principal repayment history'}</h2>{history.length===0?<p>{es?'No hay pagos registrados.':'No repayments recorded.'}</p>:<ul className="space-y-2">{history.map(payment=><li key={payment.id}>{payment.effectiveOn} · {payment.amount} {debt.currency} · {es?'Movimiento':'Movement'} {payment.movementId}{payment.reversed && (es?' · Revertido':' · Reversed')}</li>)}</ul>}</section>
  {canRepay && debt.outstandingMinor!=='0' && result.csrf && <section className="space-y-3"><h2 className="text-xl font-semibold">{es?'Registrar pago del principal':'Record principal repayment'}</h2><p><a href={`${back}/movement?returnTo=${debt.id}`}>{es?'Registrar primero un movimiento de principal':'Record a principal movement first'}</a></p>{eligible.length===0?<p>{es?'No hay movimientos de principal elegibles disponibles.':'No eligible principal movements are available.'}</p>:<form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={locale}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="revision" value={debt.revision}/><div><label htmlFor="movementId">{es?'Movimiento de dinero':'Money movement'}</label><select id="movementId" name="movementId" required defaultValue="" className="block w-full rounded border bg-background p-2"><option value="" disabled>{es?'Selecciona un movimiento':'Select a movement'}</option>{eligible.map(m=><option key={m.movementId} value={m.movementId}>{m.effectiveOn} · {m.amount} {m.currency} · {m.movementId}</option>)}</select></div><div><label htmlFor="amount">{es?'Pago del principal':'Principal repayment'}</label><Input id="amount" name="amount" inputMode="decimal" required/></div><button className={buttonVariants()} type="submit" name="action" value="review">{es?'Revisar pago':'Review repayment'}</button></form>}</section>}
 </div>
}

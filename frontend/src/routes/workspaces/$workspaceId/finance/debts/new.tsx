import { createFileRoute } from '@tanstack/react-router'
import { handleDebtForm, loadDebts } from '../../../../../server/finance-debts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/new')({
 server: { handlers: { POST: ({ request, params }) => handleDebtForm(request, params.workspaceId) } }, staleTime: 0,
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadDebts({ data: { workspaceId, movements: true } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/new` })
  return result
 }, component: NewDebt,
})
function NewDebt() {
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const back=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Record debt</h1><p>Debt creation is unavailable or you do not have permission.</p><a href={back}>Back to debts</a></div>
 const es=result.data.locale==='es'
 return <div className="max-w-xl space-y-6"><a href={back}>{es?'Volver a deudas':'Back to debts'}</a><h1 className="text-2xl font-bold">{es?'Registrar deuda':'Record debt'}</h1><p>{es?'Una deuda inicial no crea un movimiento de dinero. Para un préstamo nuevo, selecciona el movimiento real.':'An opening debt creates no money movement. For a new loan, select the actual movement.'}</p>
  <p><a href={`${back}/movement?returnTo=new`}>{es?'Registrar primero un movimiento de principal':'Record a principal movement first'}</a></p>
  <form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={result.data.locale}/><input type="hidden" name="operationKey" value={result.operationKey}/>
   <p>{es?'Indica un nombre o vincula un cliente o proveedor autorizado. Elige solo uno.':'Enter a name or link an authorized client or supplier. Choose exactly one.'}</p>
   <div><label htmlFor="counterparty">{es?'Nombre de la contraparte':'Counterparty name'}</label><Input id="counterparty" name="counterparty" maxLength={200}/></div>
   <div><label htmlFor="clientId">{es?'ID del cliente':'Client ID'}</label><Input id="clientId" name="clientId"/></div><div><label htmlFor="supplierId">{es?'ID del proveedor':'Supplier ID'}</label><Input id="supplierId" name="supplierId"/></div>
   <div><label htmlFor="direction">{es?'Dirección':'Direction'}</label><select id="direction" name="direction" required className="block w-full rounded border bg-background p-2"><option value="owe">{es?'Debemos':'We owe'}</option><option value="owed">{es?'Nos deben':'Owed to us'}</option></select></div>
   <div><label htmlFor="principal">{es?'Principal original':'Original principal'}</label><Input id="principal" name="principal" inputMode="decimal" required/></div><div><label htmlFor="currency">{es?'Moneda':'Currency'}</label><Input id="currency" name="currency" required maxLength={3}/></div><div><label htmlFor="startOn">{es?'Fecha de inicio':'Start date'}</label><Input id="startOn" name="startOn" type="date" required/></div><div><label htmlFor="reason">{es?'Motivo para fecha anterior':'Reason for backdating'}</label><Input id="reason" name="reason"/></div>
   <div><label htmlFor="movementId">{es?'Movimiento para préstamo nuevo':'Movement for a new loan'}</label><select id="movementId" name="movementId" className="block w-full rounded border bg-background p-2"><option value="">{es?'Deuda inicial sin movimiento nuevo':'Opening debt without new movement'}</option>{result.data.movements.map(m=><option key={m.movementId} value={m.movementId}>{m.effectiveOn} · {m.amount} {m.currency} · {m.direction} · {m.movementId}</option>)}</select></div>
   <button type="submit" className={buttonVariants()}>{es?'Registrar deuda':'Record debt'}</button>
  </form></div>
}

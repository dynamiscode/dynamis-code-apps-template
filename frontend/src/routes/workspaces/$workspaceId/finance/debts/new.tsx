import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { createDebt, loadDebts } from '../../../../../server/finance-debts'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/new')({
 staleTime: 0,
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadDebts({ data: { workspaceId, movements: true } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/new` })
  return result
 }, component: NewDebt,
})
function NewDebt() {
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const navigate=useNavigate(); const back=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 const es=result.status==='ok'&&result.data.locale==='es'
 const [draft,setDraft]=useState({counterparty:'',clientId:'',supplierId:'',direction:'owe',principal:'',currency:'',startOn:'',reason:'',movementId:''})
 const [busy,setBusy]=useState(false); const [error,setError]=useState<string|null>(null); const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Record debt</h1><p>Debt creation is unavailable or you do not have permission.</p><Link href={back}>Back to debts</Link></div>
 const csrf=result.csrf; const operationKey=result.operationKey; const movements=result.data.movements; const workspaceIdNum=Number(workspaceId)
 const field=(key:keyof typeof draft)=>({value:draft[key],disabled:busy,'aria-describedby':error?'debt-error':undefined,onChange:(event:{target:{value:string}})=>setDraft(current=>({...current,[key]:event.target.value}))})
 async function submit(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy) return
  setBusy(true); setError(null)
  try {
   const outcome=await createDebt({data:{workspaceId:workspaceIdNum,csrf,body:{...draft,operationKey}}})
   if ((outcome.status===200||outcome.status===201)&&outcome.result&&typeof outcome.result.id==='number') {
    await navigate({to:'/workspaces/$workspaceId/finance/debts/$debtId',params:{workspaceId,debtId:String(outcome.result.id)},search:{saved:'1'}})
    return
   }
   if (outcome.status===401) { goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts/new`); return }
   setError(outcome.status===409?(es?'La deuda o el movimiento cambió. Revisa los datos actuales y tu borrador antes de reintentar.':'The debt or movement changed. Review current records and your draft before trying again.')
    :outcome.status===403?(es?'No tienes acceso a esta deuda o sus registros relacionados.':'You cannot access this debt or its related records.')
    :outcome.status===422?(es?'Revisa la contraparte, el movimiento, el importe, la moneda y las fechas.':'Check the counterparty, movement, amount, currency and dates.')
    :outcome.status>=500?(es?'Se desconoce el resultado. Reintenta con la misma operación o revisa el registro primero.':'The result is unknown. Retry with the same operation or check the record first.')
    :(es?'No se pudo completar la solicitud.':'The request could not be completed.'))
  } catch {
   setError(es?'Se desconoce el resultado. Reintenta con la misma operación o revisa el registro primero.':'The result is unknown. Retry with the same operation or check the record first.')
  } finally { setBusy(false) }
 }
 return <div className="max-w-xl space-y-6"><Link href={back}>{es?'Volver a deudas':'Back to debts'}</Link><h1 className="text-2xl font-bold">{es?'Registrar deuda':'Record debt'}</h1><p>{es?'Una deuda inicial no crea un movimiento de dinero. Para un préstamo nuevo, selecciona el movimiento real.':'An opening debt creates no money movement. For a new loan, select the actual movement.'}</p>
  <p><Link href={`${back}/movement?returnTo=new`}>{es?'Registrar primero un movimiento de principal':'Record a principal movement first'}</Link></p>
  {error&&<p id="debt-error" role="alert" tabIndex={-1} ref={errorRef} className="outline-none">{error}</p>}
  <form onSubmit={(event)=>void submit(event)} aria-busy={busy} className="space-y-4">
   <p>{es?'Indica un nombre o vincula un cliente o proveedor autorizado. Elige solo uno.':'Enter a name or link an authorized client or supplier. Choose exactly one.'}</p>
   <div><label htmlFor="counterparty">{es?'Nombre de la contraparte':'Counterparty name'}</label><Input id="counterparty" name="counterparty" maxLength={200} {...field('counterparty')}/></div>
   <div><label htmlFor="clientId">{es?'ID del cliente':'Client ID'}</label><Input id="clientId" name="clientId" {...field('clientId')}/></div><div><label htmlFor="supplierId">{es?'ID del proveedor':'Supplier ID'}</label><Input id="supplierId" name="supplierId" {...field('supplierId')}/></div>
   <div><label htmlFor="direction">{es?'Dirección':'Direction'}</label><select id="direction" name="direction" required disabled={busy} aria-describedby={error?'debt-error':undefined} value={draft.direction} onChange={event=>setDraft(current=>({...current,direction:event.target.value}))} className="block w-full rounded border bg-background p-2"><option value="owe">{es?'Debemos':'We owe'}</option><option value="owed">{es?'Nos deben':'Owed to us'}</option></select></div>
   <div><label htmlFor="principal">{es?'Principal original':'Original principal'}</label><Input id="principal" name="principal" inputMode="decimal" required {...field('principal')}/></div><div><label htmlFor="currency">{es?'Moneda':'Currency'}</label><Input id="currency" name="currency" required maxLength={3} {...field('currency')}/></div><div><label htmlFor="startOn">{es?'Fecha de inicio':'Start date'}</label><Input id="startOn" name="startOn" type="date" required {...field('startOn')}/></div><div><label htmlFor="reason">{es?'Motivo para fecha anterior':'Reason for backdating'}</label><Input id="reason" name="reason" {...field('reason')}/></div>
   <div><label htmlFor="movementId">{es?'Movimiento para préstamo nuevo':'Movement for a new loan'}</label><select id="movementId" name="movementId" disabled={busy} aria-describedby={error?'debt-error':undefined} value={draft.movementId} onChange={event=>setDraft(current=>({...current,movementId:event.target.value}))} className="block w-full rounded border bg-background p-2"><option value="">{es?'Deuda inicial sin movimiento nuevo':'Opening debt without new movement'}</option>{movements.map(m=><option key={m.movementId} value={m.movementId}>{m.effectiveOn} · {m.amount} · {m.direction} · {m.movementId}</option>)}</select></div>
   <button type="submit" disabled={busy} className={buttonVariants()}>{es?'Registrar deuda':'Record debt'}</button>
  </form></div>
}

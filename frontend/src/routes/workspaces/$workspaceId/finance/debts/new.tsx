import { uncertainWrite } from '../../../../../lib/transaction-flow'
import { PrincipalForm } from './-principal'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import type { PrincipalMovement } from '../../../../../server/finance-debts'
import { useLocale } from '../../../../../lib/locale'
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
 return <DebtDraft key={Route.useParams().workspaceId}/>
}

function DebtDraft() {
 const [party,setParty]=useState('counterparty')
 const [blocked,setBlocked]=useState(false)
 const [accounts,setAccounts]=useState<Awaited<ReturnType<typeof loadFinanceList>> | null>(null)
 const [saved,setSaved]=useState<PrincipalMovement|null>(null)
 const pageLocale = useLocale()
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const navigate=useNavigate(); const back=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 const es=result.status==='ok'&&pageLocale==='es'
 const [draft,setDraft]=useState({counterparty:'',clientId:'',supplierId:'',direction:'owe',principal:'',currency:'',startOn:'',reason:'',movementId:''})
 const [busy,setBusy]=useState(false); const [error,setError]=useState<string|null>(null); const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Record debt</h1><p>Debt creation is unavailable or you do not have permission.</p><Link href={back}>Back to debts</Link></div>
 const csrf=result.csrf
 const operationKey=result.operationKey
 const workspaceIdNum=Number(workspaceId)
 const movements=saved ? [saved] : result.data.movements.filter(item =>
  item.direction === (draft.direction==='owe'?'in':'out'))
 const field=(key:keyof typeof draft)=>({value:draft[key],disabled:busy,'aria-describedby':error?'debt-error':undefined,onChange:(event:{target:{value:string}})=>setDraft(current=>({...current,[key]:event.target.value}))})
 async function record(page: number) {
  if (busy || blocked || saved) return
  setBusy(true)
  setError(null)
  try {
   const list=await loadFinanceList({data:{workspaceId:workspaceIdNum,archived:false,page}})
   if (list.status!=='ok'||!list.data.canRead||!list.csrf) throw new Error()
   setAccounts(list)
  } catch {
   setError(es?'No pudimos cargar las cuentas autorizadas.':'Unable to load authorized accounts.')
  } finally { setBusy(false) }
 }
 if (accounts?.status==='ok') return <PrincipalForm result={accounts} workspaceId={workspaceId} returnTo="new" page={accounts.data.page}
  inline={{
   direction:draft.direction==='owe'?'in':'out', amount:draft.principal, date:draft.startOn,
   cancel:()=>setAccounts(null), changePage:page=>void record(page),
   saved:movement=>{
    setSaved(movement)
    setAccounts(null)
    setDraft(current=>({...current, movementId:movement.movementId, principal:movement.amount, currency:movement.currency, startOn:movement.effectiveOn}))
   },
  }}/>
 async function submit(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy || blocked) return
  setBusy(true); setError(null)
  try {
   const outcome=await createDebt({data:{workspaceId:workspaceIdNum,csrf,body:{...draft,operationKey}}})
   if ((outcome.status===200||outcome.status===201)&&outcome.result&&typeof outcome.result.id==='number') {
    await navigate({to:'/workspaces/$workspaceId/finance/debts/$debtId',params:{workspaceId,debtId:String(outcome.result.id)},search:{saved:'1'}})
    return
   }
   if (outcome.status===401) { goToLogin(`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts/new`); return }
   if (uncertainWrite(outcome.status) || outcome.status<300) throw new Error()
   setError(outcome.status===409?(es?'La deuda o el movimiento cambió. Revisa los datos actuales y tu borrador antes de reintentar.':'The debt or movement changed. Review current records and your draft before trying again.')
    :outcome.status===403?(es?'No tienes acceso a esta deuda o sus registros relacionados.':'You cannot access this debt or its related records.')
    :outcome.status===422?(es?'Revisa la contraparte, el movimiento, el importe, la moneda y las fechas.':'Check the counterparty, movement, amount, currency and dates.')
    :(es?'No se pudo completar la solicitud.':'The request could not be completed.'))
  } catch {
   setBlocked(true)
   setError(es?'Se desconoce el resultado. Comprueba las deudas antes de continuar.':'The result is unknown. Check the debt list before continuing.')
  } finally { setBusy(false) }
 }
 return <div className="max-w-xl space-y-6"><Link href={back}>{es?'Volver a deudas':'Back to debts'}</Link><h1 className="text-2xl font-bold">{es?'Registrar deuda':'Record debt'}</h1><p>{es?'Una deuda inicial no crea un movimiento de dinero. Para un préstamo nuevo, selecciona el movimiento real.':'An opening debt creates no money movement. For a new loan, select the actual movement.'}</p>
  {saved && <p role="status">{es?'Movimiento guardado. Falta vincular el préstamo.':'Movement saved. The loan still needs to be linked.'} {saved.movementId} · {saved.amount} {saved.currency}</p>}
  {error&&<p id="debt-error" role="alert" tabIndex={-1} ref={errorRef} className="outline-none">{error}</p>}
  <form onSubmit={(event)=>void submit(event)} aria-busy={busy} className="space-y-4">
   <label className="block">{es?'Contraparte':'Counterparty'}
    <select className="block w-full rounded border bg-background p-2" value={party} disabled={busy} onChange={event=>{
     setParty(event.target.value)
     setDraft(current=>({...current,counterparty:'',clientId:'',supplierId:''}))
    }}>
     <option value="counterparty">{es?'Persona':'Person'}</option>
     <option value="clientId">{es?'Cliente':'Client'}</option>
     <option value="supplierId">{es?'Proveedor':'Supplier'}</option>
    </select>
   </label>
   {party==='counterparty' ? <div><label htmlFor="counterparty">{es?'Nombre de la contraparte':'Counterparty name'}</label><Input id="counterparty" name="counterparty" required maxLength={200} {...field('counterparty')}/></div>
    : party==='clientId' ? <div><label htmlFor="clientId">{es?'ID del cliente':'Client ID'}</label><Input id="clientId" name="clientId" required {...field('clientId')}/></div>
    : <div><label htmlFor="supplierId">{es?'ID del proveedor':'Supplier ID'}</label><Input id="supplierId" name="supplierId" required {...field('supplierId')}/></div>}
   <div><label htmlFor="direction">{es?'Dirección':'Direction'}</label><select id="direction" name="direction" required disabled={busy || !!saved} aria-describedby={error?'debt-error':undefined} value={draft.direction} onChange={event=>setDraft(current=>({...current,direction:event.target.value,movementId:event.target.value===current.direction?current.movementId:''}))} className="block w-full rounded border bg-background p-2"><option value="owe">{es?'Debemos':'We owe'}</option><option value="owed">{es?'Nos deben':'Owed to us'}</option></select></div>
   <div><label htmlFor="principal">{es?'Principal original':'Original principal'}</label><Input id="principal" name="principal" inputMode="decimal" required {...field('principal')}/></div><div><label htmlFor="currency">{es?'Moneda':'Currency'}</label><Input id="currency" name="currency" required maxLength={3} {...field('currency')}/></div><div><label htmlFor="startOn">{es?'Fecha de inicio':'Start date'}</label><Input id="startOn" name="startOn" type="date" required {...field('startOn')}/></div><div><label htmlFor="reason">{es?'Motivo para fecha anterior':'Reason for backdating'}</label><Input id="reason" name="reason" {...field('reason')}/></div>
   <div><label htmlFor="movementId">{es?'Movimiento para préstamo nuevo':'Movement for a new loan'}</label><select id="movementId" name="movementId" disabled={busy || !!saved} aria-describedby={error?'debt-error':undefined} value={draft.movementId} onChange={event=>{
    const movement=movements.find(item=>item.movementId===event.target.value)
    setDraft(current=>({...current,movementId:movement?.movementId??'',...(movement && {principal:movement.amount.replace(movement.currency+' ',''),currency:movement.currency,startOn:movement.effectiveOn})}))
   }} className="block w-full rounded border bg-background p-2"><option value="">{es?'Deuda inicial sin movimiento nuevo':'Opening debt without new movement'}</option>{movements.map(m=><option key={m.movementId} value={m.movementId}>{m.effectiveOn} · {m.amount} · {m.direction} · {m.movementId}</option>)}</select></div>
   {!draft.movementId && <button type="button" disabled={busy || blocked} onClick={()=>void record(1)} className={buttonVariants({variant:'outline'})}>{es?'Registrar movimiento de principal':'Record a principal movement'}</button>}
   <p>{draft.movementId ? (es?'Se vinculará el movimiento existente sin volver a mover dinero.':'Links the existing movement without moving money again.') : (es?'El principal inicial solo cambia la deuda. El saldo bancario queda igual.':'Opening principal only changes the debt. The bank balance stays the same.')}</p>
   <button type="submit" disabled={busy || blocked} className={buttonVariants()}>{es?'Registrar deuda':'Record debt'}</button>
  </form></div>
}

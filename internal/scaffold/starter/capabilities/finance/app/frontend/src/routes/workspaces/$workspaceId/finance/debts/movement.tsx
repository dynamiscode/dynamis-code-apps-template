import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useLocation, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { previewPrincipalMovement, savePrincipalMovement, type PrincipalMovementReview } from '../../../../../server/finance-principal'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/movement')({
 validateSearch:z.object({returnTo:z.union([z.string(),z.number()]).transform(String).optional().catch(undefined),page:z.coerce.number().int().min(1).max(10000).optional().catch(undefined)}),
 loaderDeps:({search})=>({page:search.page??1}), staleTime:0,
 loader:async({params,deps})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadFinanceList({data:{workspaceId,archived:false,page:deps.page}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/movement`});return result},component:MovementPage,
})
function MovementPage(){
 const result=Route.useLoaderData();const {workspaceId}=Route.useParams();const search=Route.useSearch();const navigate=useNavigate();const list=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`;const returnTo=/^(new|[1-9][0-9]*)$/.test(search.returnTo??'')?search.returnTo??'':'';const back=returnTo?`${list}/${returnTo}`:list;const path=`${list}/movement`
 const es=result.status==='ok'&&result.data.locale==='es'
 const repaymentDirection = useLocation({ select: location => location.state.repaymentDirection })
 const [draft,setDraft]=useState({accountId:'',direction:repaymentDirection ?? 'in',amount:'',effectiveOn:'',reference:'',reason:''})
 const [review,setReview]=useState<PrincipalMovementReview|null>(null)
 const [busy,setBusy]=useState(false);const [error,setError]=useState<string|null>(null);const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 if(result.status!=='ok'||!result.data.canRead||!result.csrf)return <div><h1>Record principal movement</h1><p>Account information is unavailable or you do not have permission.</p><a href={back}>Back to debt</a></div>
 const csrf=result.csrf; const page=search.page??1; const operationKey=result.operationKey; const accounts=result.data.accounts; const workspaceIdNum=Number(workspaceId)
 const pageHref=(n:number)=>`${list}/movement?${new URLSearchParams({page:String(n),...(returnTo?{returnTo}:{})})}`
 const field=(key:'amount'|'effectiveOn'|'reference'|'reason')=>({value:draft[key],disabled:busy,'aria-describedby':error?'movement-error':undefined,onChange:(event:{target:{value:string}})=>setDraft(current=>({...current,[key]:event.target.value}))})
 async function reviewDraft(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy) return
  setBusy(true); setError(null)
  try {
   const outcome=await previewPrincipalMovement({data:{workspaceId:workspaceIdNum,csrf,...draft,operationKey}})
   if (outcome.status===200&&outcome.review) { setReview(outcome.review); return }
   if (outcome.status===401) { goToLogin(`${path}?${new URLSearchParams({...(returnTo?{returnTo}:{}),...(page>1?{page:String(page)}:{})})}`); return }
   if (outcome.status===403) setError(outcome.message==='Request denied.'?(es?'Solicitud denegada.':'Request denied.'):(es?'La cuenta no está disponible. Conserva el borrador y elige una cuenta autorizada.':'The account is unavailable. Keep your draft and choose an authorized account.'))
   else if (outcome.status===502) setError(es?'La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.':'The review is unavailable. Keep your draft and try again.')
   else setError(es?'La cuenta no está disponible. Conserva el borrador y elige una cuenta autorizada.':'The account is unavailable. Keep your draft and choose an authorized account.')
  } catch { setError(es?'La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.':'The review is unavailable. Keep your draft and try again.') } finally { setBusy(false) }
 }
 async function confirmDraft() {
  if (busy||!review) return
  setBusy(true); setError(null)
  try {
   const outcome=await savePrincipalMovement({data:{workspaceId:workspaceIdNum,csrf,...draft,operationKey,expectedBalanceMinor:review.account.balanceMinor,expectedRevision:review.account.movementVersion}})
   if (outcome.status>=200&&outcome.status<300 && outcome.result?.id) {
    await navigate({ href: back, state: returnTo && returnTo !== 'new' ? {
     savedPrincipal: { workspaceId, debtId: returnTo, movementId: outcome.result.id },
    } : {} })
    return
   }
   if (outcome.status===401) { goToLogin(`${path}?${new URLSearchParams({...(returnTo?{returnTo}:{}),...(page>1?{page:String(page)}:{})})}`); return }
   if (!outcome.uncertain) setReview(null)
   setError(outcome.status===409?(es?'La cuenta cambió. Revisa el saldo actual antes de reintentar.':'The account changed. Review its current balance before trying again.')
    :outcome.status===403?(es?'No puedes registrar este movimiento ni acceder a sus registros relacionados.':'You cannot record this movement or access its related records.')
    :outcome.status===422?(es?'Revisa la cuenta, el importe, la fecha y la referencia.':'Check the account, amount, date and reference.')
    :(es?'Se desconoce el resultado. Reintenta la misma operación.':'The movement result is unknown. Retry the same operation.'))
  } catch { setError(es?'Se desconoce el resultado. Reintenta la misma operación.':'The movement result is unknown. Retry the same operation.') } finally { setBusy(false) }
 }
 return <div className="max-w-xl space-y-6"><a href={back}>{es?'Volver a la deuda':'Back to debt'}</a><h1 className="text-2xl font-bold">{es?'Registrar movimiento de principal':'Record principal movement'}</h1><p>{es?'Registra un movimiento de dinero real antes de vincularlo a una deuda. No es ingreso ni gasto.':'Record an actual money movement before linking it to a debt. It is not income or expense.'}</p>
  {error&&<p id="movement-error" role="alert" tabIndex={-1} ref={errorRef} className="outline-none">{error}</p>}
  {accounts.length===0?<p>{es?'No hay cuentas disponibles en esta página.':'No accounts are available on this page.'}</p>
   :review?<section className="space-y-3" aria-label={es?'Revisar movimiento de principal':'Review principal movement'}><h2 className="text-xl font-semibold">{es?'Revisar movimiento de principal':'Review principal movement'}</h2>
    <dl className="space-y-2"><dt>{es?'Cuenta':'Account'}</dt><dd>{review.account.name}</dd><dt>{es?'Saldo actual':'Current balance'}</dt><dd>{review.account.balance} {review.account.currency}</dd><dt>{es?'Dirección':'Direction'}</dt><dd>{review.direction==='in'?(es?'Entrada de dinero':'Money in'):review.direction==='out'?(es?'Salida de dinero':'Money out'):review.direction}</dd><dt>{es?'Importe':'Amount'}</dt><dd>{review.amount} {review.account.currency}</dd><dt>{es?'Fecha':'Date'}</dt><dd>{review.effectiveOn}</dd><dt>{es?'Referencia':'Reference'}</dt><dd>{review.reference}</dd><dt>{es?'Motivo para fecha anterior':'Reason for backdating'}</dt><dd>{review.reason}</dd></dl>
    <p>{es?'Esto registra un movimiento de dinero. No registra ingresos ni gastos y aún no vincula una deuda.':'This records a cash movement. It does not record income or expense, and it does not yet link a debt.'}</p>
    <div className="flex flex-wrap gap-2"><button type="button" value="save" disabled={busy} onClick={()=>void confirmDraft()} className={buttonVariants()}>{es?'Confirmar movimiento':'Confirm movement'}</button><button type="button" disabled={busy} onClick={()=>{setError(null);setReview(null)}} className={buttonVariants({variant:'secondary'})}>{es?'Editar borrador':'Edit draft'}</button></div>
   </section>
   :<form onSubmit={(event)=>void reviewDraft(event)} aria-busy={busy} className="space-y-4">
    <div><label htmlFor="accountId">{es?'Cuenta':'Account'}</label><select id="accountId" name="accountId" required disabled={busy} aria-describedby={error?'movement-error':undefined} value={draft.accountId} onChange={event=>setDraft(current=>({...current,accountId:event.target.value}))} className="block w-full rounded border bg-background p-2"><option value="" disabled>{es?'Selecciona una cuenta':'Select an account'}</option>{accounts.map(account=><option key={account.id} value={account.id}>{account.name} · {account.currency}</option>)}</select></div>
    <div><label htmlFor="direction">{es?'Dirección':'Direction'}</label><select id="direction" name="direction" disabled={busy} aria-describedby={error?'movement-error':undefined} value={draft.direction} onChange={event=>setDraft(current=>({...current,direction:event.target.value==='out'?'out':'in'}))} className="block w-full rounded border bg-background p-2"><option value="in">{es?'Entrada de dinero':'Money in'}</option><option value="out">{es?'Salida de dinero':'Money out'}</option></select></div>
    <div><label htmlFor="amount">{es?'Importe':'Amount'}</label><Input id="amount" name="amount" inputMode="decimal" required {...field('amount')}/></div>
    <div><label htmlFor="effectiveOn">{es?'Fecha':'Date'}</label><Input id="effectiveOn" name="effectiveOn" type="date" required {...field('effectiveOn')}/></div>
    <div><label htmlFor="reference">{es?'Referencia':'Reference'}</label><Input id="reference" name="reference" {...field('reference')}/></div>
    <div><label htmlFor="reason">{es?'Motivo para fecha anterior':'Reason for backdating'}</label><Input id="reason" name="reason" {...field('reason')}/></div>
    <button type="submit" name="action" value="review" disabled={busy} className={buttonVariants()}>{es?'Revisar movimiento':'Review movement'}</button>
   </form>}
  <nav aria-label={es?'Páginas de cuentas':'Account pages'} className="flex gap-4">{page>1&&<a href={pageHref(page-1)}>{es?'Anterior':'Previous'}</a>}{result.data.hasNext&&<a href={pageHref(page+1)}>{es?'Siguiente':'Next'}</a>}</nav>
 </div>
}

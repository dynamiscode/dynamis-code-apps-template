import { uncertainWrite } from '../../../../../lib/transaction-flow'
import { useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useLocation, useNavigate } from '@tanstack/react-router'
import type { loadFinanceList } from '../../../../../server/finance-accounts'
import { previewPrincipalMovement, savePrincipalMovement, type PrincipalMovementReview } from '../../../../../server/finance-principal'
import { goToLogin } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { InternalLink as Link } from '../-internal-link'
import type { PrincipalMovement } from '../../../../../server/finance-debts'
import { detailQuery, type ObligationsContext } from '../../../../../components/finance-obligations-return'

export function PrincipalForm({result, workspaceId, returnTo, search = {}, page, inline}: {
 result: Awaited<ReturnType<typeof loadFinanceList>>
 workspaceId: string
 returnTo: string
 search?: ObligationsContext & { positionAsOf?: string }
 page: number
 inline?: {
  direction: 'in' | 'out'
  amount: string
  date: string
  cancel: () => void
  saved: (movement: PrincipalMovement) => void
  changePage: (page: number) => void
 }
}) {
 const pageLocale = useLocale()
 const navigate=useNavigate()
 const list=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 const back=returnTo?`${list}/${returnTo}${detailQuery(search)}`:list
 const [blocked,setBlocked]=useState(false)
 const es=result.status==='ok'&&pageLocale==='es'
 const repaymentDirection = useLocation({ select: location => location.state.repaymentDirection })
 const [draft,setDraft]=useState({accountId:'',direction:inline?.direction ?? repaymentDirection ?? 'in',amount:inline?.amount ?? '',effectiveOn:inline?.date ?? '',reference:'',reason:''})
 const [review,setReview]=useState<PrincipalMovementReview|null>(null)
 const [busy,setBusy]=useState(false);const [error,setError]=useState<string|null>(null);const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 if(result.status!=='ok'||!result.data.canRead||!result.csrf)return <div><h1>Record principal movement</h1><p>Account information is unavailable or you do not have permission.</p>{inline && !blocked ? <button type="button" disabled={busy} onClick={inline.cancel}>{es?'Volver al préstamo':'Back to loan'}</button> : <Link href={back}>Back to debt</Link>}</div>
 const csrf=result.csrf; const operationKey=result.operationKey; const accounts=result.data.accounts; const workspaceIdNum=Number(workspaceId)
 const pageHref = (n: number) => {
   const query = new URLSearchParams(detailQuery(search))
   if (returnTo) query.set('returnTo', returnTo)
   query.set('page', String(n))
   return `${list}/movement?${query}`
 }
 const field=(key:'amount'|'effectiveOn'|'reference'|'reason')=>({value:draft[key],disabled:busy,'aria-describedby':error?'movement-error':undefined,onChange:(event:{target:{value:string}})=>setDraft(current=>({...current,[key]:event.target.value}))})
 async function reviewDraft(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy) return
  setBusy(true); setError(null)
  try {
   const outcome=await previewPrincipalMovement({data:{workspaceId:workspaceIdNum,csrf,...draft,operationKey}})
   if (outcome.status===200&&outcome.review) { setReview(outcome.review); return }
   if (outcome.status===401) { goToLogin(pageHref(page)); return }
   if (outcome.status===403) setError(outcome.message==='Request denied.'?(es?'Solicitud denegada.':'Request denied.'):(es?'La cuenta no está disponible. Conserva el borrador y elige una cuenta autorizada.':'The account is unavailable. Keep your draft and choose an authorized account.'))
   else if (outcome.status===502) setError(es?'La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.':'The review is unavailable. Keep your draft and try again.')
   else setError(es?'La cuenta no está disponible. Conserva el borrador y elige una cuenta autorizada.':'The account is unavailable. Keep your draft and choose an authorized account.')
  } catch { setError(es?'La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.':'The review is unavailable. Keep your draft and try again.') } finally { setBusy(false) }
 }
 async function confirmDraft() {
  if (busy||blocked||!review) return
  setBusy(true); setError(null)
  try {
   const outcome=await savePrincipalMovement({data:{workspaceId:workspaceIdNum,csrf,...draft,operationKey,expectedBalanceMinor:review.account.balanceMinor,expectedRevision:review.account.movementVersion}})
   if (outcome.status>=200&&outcome.status<300 && outcome.result?.id) {
    if (inline) inline.saved({ movementId:outcome.result.id, accountId:draft.accountId, amount:draft.amount, direction:inline.direction, effectiveOn:draft.effectiveOn, currency:review.account.currency })
    else await navigate({ href: back, state: returnTo && returnTo !== 'new' ? {
     savedPrincipal: { workspaceId, debtId: returnTo, movementId: outcome.result.id },
    } : {} })
    return
   }
   if (outcome.uncertain || uncertainWrite(outcome.status) || outcome.status < 300) throw new Error()
   if (outcome.status===401) { goToLogin(pageHref(page)); return }
   if (!outcome.uncertain) setReview(null)
   setError(outcome.status===409?(es?'La cuenta cambió. Revisa el saldo actual antes de reintentar.':'The account changed. Review its current balance before trying again.')
    :outcome.status===403?(es?'No puedes registrar este movimiento ni acceder a sus registros relacionados.':'You cannot record this movement or access its related records.')
    :outcome.status===422?(es?'Revisa la cuenta, el importe, la fecha y la referencia.':'Check the account, amount, date and reference.')
    :(es?'Se desconoce el resultado. Comprueba el historial de la cuenta antes de continuar.':'The movement result is unknown. Check account history before continuing.'))
  } catch { setBlocked(true); setError(es?'Se desconoce el resultado. Comprueba el historial de la cuenta antes de continuar.':'The movement result is unknown. Check account history before continuing.') } finally { setBusy(false) }
 }
 return <div className="max-w-xl space-y-6">{inline && !blocked ? <button type="button" disabled={busy} onClick={inline.cancel}>{es?'Volver al préstamo':'Back to loan'}</button> : <Link href={back}>{es?'Volver a la deuda':'Back to debt'}</Link>}<h1 className="text-2xl font-bold">{es?'Registrar movimiento de principal':'Record principal movement'}</h1><p>{es?'Registra un movimiento de dinero real antes de vincularlo a una deuda. No es ingreso ni gasto.':'Record an actual money movement before linking it to a debt. It is not income or expense.'}</p>
  {error&&<p id="movement-error" role="alert" tabIndex={-1} ref={errorRef} className="outline-none">{error}</p>}
  {accounts.length===0?<p>{es?'No hay cuentas disponibles en esta página.':'No accounts are available on this page.'}</p>
   :review?<section className="space-y-3" aria-label={es?'Revisar movimiento de principal':'Review principal movement'}><h2 className="text-xl font-semibold">{es?'Revisar movimiento de principal':'Review principal movement'}</h2>
    <dl className="space-y-2"><dt>{es?'Cuenta':'Account'}</dt><dd>{review.account.name}</dd><dt>{es?'Saldo actual':'Current balance'}</dt><dd>{review.account.balance} {review.account.currency}</dd><dt>{es?'Dirección':'Direction'}</dt><dd>{review.direction==='in'?(es?'Entrada de dinero':'Money in'):review.direction==='out'?(es?'Salida de dinero':'Money out'):review.direction}</dd><dt>{es?'Importe':'Amount'}</dt><dd>{review.amount} {review.account.currency}</dd><dt>{es?'Fecha':'Date'}</dt><dd>{review.effectiveOn}</dd><dt>{es?'Referencia':'Reference'}</dt><dd>{review.reference}</dd><dt>{es?'Motivo para fecha anterior':'Reason for backdating'}</dt><dd>{review.reason}</dd></dl>
    <p>{es?'Esto registra un movimiento de dinero. No registra ingresos ni gastos y aún no vincula una deuda.':'This records a cash movement. It does not record income or expense, and it does not yet link a debt.'}</p>
    <div className="flex flex-wrap gap-2"><button type="button" value="save" disabled={busy || blocked} onClick={()=>void confirmDraft()} className={buttonVariants()}>{es?'Confirmar movimiento':'Confirm movement'}</button><button type="button" disabled={busy || blocked} onClick={()=>{setError(null);setReview(null)}} className={buttonVariants({variant:'secondary'})}>{es?'Editar borrador':'Edit draft'}</button></div>
   </section>
   :<form onSubmit={(event)=>void reviewDraft(event)} aria-busy={busy} className="space-y-4">
    <div><label htmlFor="accountId">{es?'Cuenta':'Account'}</label><select id="accountId" name="accountId" required disabled={busy || blocked} aria-describedby={error?'movement-error':undefined} value={draft.accountId} onChange={event=>setDraft(current=>({...current,accountId:event.target.value}))} className="block w-full rounded border bg-background p-2"><option value="" disabled>{es?'Selecciona una cuenta':'Select an account'}</option>{accounts.map(account=><option key={account.id} value={account.id}>{account.name} · {account.currency}</option>)}</select></div>
    <div><label htmlFor="direction">{es?'Dirección':'Direction'}</label><select id="direction" name="direction" disabled={busy || blocked || !!inline} aria-describedby={error?'movement-error':undefined} value={draft.direction} onChange={event=>setDraft(current=>({...current,direction:event.target.value==='out'?'out':'in'}))} className="block w-full rounded border bg-background p-2"><option value="in">{es?'Entrada de dinero':'Money in'}</option><option value="out">{es?'Salida de dinero':'Money out'}</option></select></div>
    <div><label htmlFor="amount">{es?'Importe':'Amount'}</label><Input id="amount" name="amount" inputMode="decimal" required {...field('amount')}/></div>
    <div><label htmlFor="effectiveOn">{es?'Fecha':'Date'}</label><Input id="effectiveOn" name="effectiveOn" type="date" required {...field('effectiveOn')}/></div>
    <div><label htmlFor="reference">{es?'Referencia':'Reference'}</label><Input id="reference" name="reference" {...field('reference')}/></div>
    <div><label htmlFor="reason">{es?'Motivo para fecha anterior':'Reason for backdating'}</label><Input id="reason" name="reason" {...field('reason')}/></div>
    <button type="submit" name="action" value="review" disabled={busy || blocked} className={buttonVariants()}>{es?'Revisar movimiento':'Review movement'}</button>
   </form>}
  <nav aria-label={es?'Páginas de cuentas':'Account pages'} className="flex gap-4">{page>1&&(inline ? <button type="button" disabled={busy || blocked || !!review} onClick={()=>inline.changePage(page-1)}>{es?'Anterior':'Previous'}</button> : <Link href={pageHref(page-1)}>{es?'Anterior':'Previous'}</Link>)}{result.data.hasNext&&(inline ? <button type="button" disabled={busy || blocked || !!review} onClick={()=>inline.changePage(page+1)}>{es?'Siguiente':'Next'}</button> : <Link href={pageHref(page+1)}>{es?'Siguiente':'Next'}</Link>)}</nav>
 </div>
}

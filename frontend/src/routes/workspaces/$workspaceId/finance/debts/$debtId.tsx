import { uncertainWrite } from '../../../../../lib/transaction-flow'
import { accountPreview } from '../../../../../lib/account-preview'
import { formatTime, useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent, type RefObject } from 'react'
import { createFileRoute, useLocation, useNavigate } from '@tanstack/react-router'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import {
  debtOptions,
  previewAllocationCorrection,
  previewDebtRepayment,
  previewInstallmentChange,
  recordDebtRepayment,
  saveAllocationCorrection,
  saveDebtInstallment,
  type AllocationReview,
  type DebtCurrent,
  type DebtRepaymentPreview,
  type InstallmentReview,
  type DebtDetail,
} from '../../../../../server/finance-debts'
import { throwSignedOut, goToLogin } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { detailQuery, obligationsSearch, ObligationsReturn } from '../../../../../components/finance-obligations-return'
import { InternalLink as Link } from '../-internal-link'

declare module '@tanstack/react-router' {
 interface HistoryState {
  repaymentDirection?: 'in' | 'out'
  savedPrincipal?: { workspaceId: string; debtId: string; movementId: string }
 }
}

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/$debtId')({
 validateSearch: z.object({ ...obligationsSearch, positionAsOf: z.string().optional().catch(undefined), saved: z.union([z.string(),z.number()]).transform(String).optional().catch(undefined) }),
 staleTime:0,
 loaderDeps: ({ search }) => ({ query: detailQuery(search) }),
 loader: async ({ deps, params, context}) => {
  const workspaceId=Number(params.workspaceId); if(!Number.isSafeInteger(workspaceId)||workspaceId<1) return {status:'denied' as const}
  const result=await context.queryClient.query(debtOptions({workspaceId,id:params.debtId}))
  if(result.status==='signed-out') throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/${encodeURIComponent(params.debtId)}${deps.query}`})
  return result
 }, component:DebtPage,
})
function DebtPage() {
 const {workspaceId,debtId}=Route.useParams(); const workspaceIdNum=Number(workspaceId); const back=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`
 if (!Number.isSafeInteger(workspaceIdNum)||workspaceIdNum<1) return <div><h1>Debt unavailable</h1><p>You cannot view this debt or its related records, or it does not exist.</p><Link href={back}>Back to debts</Link></div>
 return <DebtDetailContent key={workspaceId+"/"+debtId} workspaceId={workspaceIdNum} workspaceParam={workspaceId} debtId={debtId}/>
}
function DebtDetailContent({ workspaceId, workspaceParam, debtId }: { workspaceId: number; workspaceParam: string; debtId: string }) {
 const locale = useLocale()
 const { data: queryData } = useSuspenseQuery(debtOptions({ workspaceId, id: debtId }))
 const queryClient = useQueryClient(); const navigate = useNavigate()
 const result = queryData
 const search = Route.useSearch()
 const back=`/workspaces/${encodeURIComponent(workspaceParam)}/finance/debts`
 const debtRevision = result.status === 'ok' ? result.data.debt.revision : 0
 const [revision,setRevision]=useState(debtRevision)
 useEffect(()=>{ setRevision(debtRevision) },[debtRevision])
 const handoff = useLocation({ select: location => location.state.savedPrincipal })
 const [saved, setSaved] = useState(handoff)
 const returnedId = saved?.workspaceId === workspaceParam && saved.debtId === debtId ? saved.movementId : undefined
 const receiptRef = useRef<HTMLParagraphElement>(null)
 useEffect(() => {
  if (!returnedId) return
  // Consume the handoff once so refresh and Back cannot select an old movement.
  if (handoff) {
   void navigate({ to: '.', search: true, replace: true, resetScroll: false, state: previous => ({ ...previous, savedPrincipal: undefined }) })
   return
  }
  receiptRef.current?.focus()
 }, [returnedId, handoff, navigate])
 if (result.status !== 'ok') return <div><h1>Debt unavailable</h1><p>You cannot view this debt or its related records, or it does not exist.</p>{!search.obligationsKind && <Link href={back}>Back to debts</Link>}<ObligationsReturn workspaceId={workspaceParam} search={search} locale={locale}/></div>
 const {debt,history,movements,canRepay}=result.data; const es=locale==='es'; const csrf=result.csrf ?? ''; const operationKey=result.operationKey
 const eligible=movements.filter(m=>m.currency===debt.currency && m.effectiveOn>=debt.startOn && m.direction===(debt.direction==='owe'?'out':'in'))
 const savedMovement = eligible.find(m => m.movementId === returnedId)
 const detailPath=`${back}/${encodeURIComponent(debtId)}`
 const loginPath=detailPath + detailQuery(search)
 const movementQuery = new URLSearchParams(detailQuery(search))
 movementQuery.set('returnTo', String(debt.id))
 const savedHref=() => detailPath + detailQuery(search, '1')
 async function refresh(saved:boolean) {
  setSaved(undefined)
  await queryClient.invalidateQueries({ queryKey: ['finance-debt', { workspaceId, id: debtId }] })
  if (saved) await navigate({ href: savedHref() })
 }
 return <div className="max-w-2xl space-y-6">{!search.obligationsKind && <Link href={back}>{es?'Volver a deudas':'Back to debts'}</Link>}<ObligationsReturn workspaceId={workspaceParam} search={search} locale={locale}/>{search.positionAsOf && <p><Link href={`/workspaces/${encodeURIComponent(workspaceParam)}/finance/position?${new URLSearchParams({ asOf: search.positionAsOf })}`}>{es ? 'Volver a situación financiera' : 'Back to financial position'}</Link></p>}<h1 className="text-2xl font-bold">{debt.counterparty}</h1>{search.saved==='1' && <p role="status">{es?'Deuda guardada.':'Debt saved.'}</p>}
  <dl className="space-y-2"><dt>{es?'Dirección':'Direction'}</dt><dd>{debt.direction==='owe'?(es?'Debemos':'We owe'):(es?'Nos deben':'Owed to us')}</dd><dt>{es?'Estado':'Status'}</dt><dd>{debt.outstandingMinor==='0'?(es?'Saldada':'Settled'):(es?'Activa':'Active')}</dd><dt>{es?'Principal original':'Original principal'}</dt><dd>{debt.principal}</dd><dt>{es?'Principal pendiente':'Principal outstanding'}</dt><dd>{debt.outstanding}</dd><dt>{es?'Fecha de inicio':'Start date'}</dt><dd>{debt.startOn}</dd>{debt.movementId && <><dt>{es?'Movimiento del préstamo':'Loan movement'}</dt><dd>{debt.movementId}</dd></>}</dl>
  <FinanceEvidence workspaceId={String(workspaceId)} locale={locale}/>
  <p>{es?'El principal no es ingreso ni gasto. Los intereses y cargos se registran por separado.':'Principal is not income or expense. Interest and fees are recorded separately.'}</p>
  <section className="space-y-3"><h2 className="text-xl font-semibold">{es?'Cuotas previstas':'Planned installments'}</h2><p>{es?'Una cuota prevista no es un pago.':'A planned installment is not a payment.'}</p>
   {result.data.installments.length===0?<p>{es?'No hay cuotas previstas.':'No installments planned.'}</p>:<ul className="space-y-4">{result.data.installments.map(installment=><li key={installment.id} className="space-y-2 border-b pb-4"><p>{es?'Vencimiento':'Due'}: {installment.dueOn} · {es?'Principal previsto':'Planned principal'}: {installment.principal} · {es?'Pagado':'Paid'}: {installment.paid} · {es?'Estado':'Status'}: {installment.status}</p>{canRepay && csrf && <details><summary>{es?'Cambiar cuota':'Change installment'}</summary><InstallmentForm key={`installment-${installment.id}-${operationKey}`} workspaceId={workspaceId} debtId={debtId} csrf={csrf} operationKey={operationKey} revision={revision} currency={debt.currency} startOn={debt.startOn} enrollment={installment} locale={locale} loginPath={loginPath} onSaved={()=>refresh(true)}/></details>}</li>)}</ul>}
   {canRepay && csrf && <details><summary>{es?'Añadir cuota':'Add installment'}</summary><InstallmentForm key={`installment-new-${operationKey}`} workspaceId={workspaceId} debtId={debtId} csrf={csrf} operationKey={operationKey} revision={revision} currency={debt.currency} startOn={debt.startOn} enrollment={null} locale={locale} loginPath={loginPath} onSaved={()=>refresh(true)}/></details>}
  </section>
  <section className="space-y-3"><h2 className="text-xl font-semibold">{es?'Historial de pagos del principal':'Principal repayment history'}</h2>{history.length===0?<p>{es?'No hay pagos registrados.':'No repayments recorded.'}</p>:<ul className="space-y-4">{history.map(payment=><li key={payment.id}><p>{payment.effectiveOn} · {payment.amount} · {es?'Movimiento':'Movement'} {payment.movementId}{payment.reversed && (es?' · Revertido':' · Reversed')}</p>{canRepay && !payment.reversed && csrf && result.data.installments.length>0 && <details><summary>{es?'Corregir asignaciones':'Correct allocations'}</summary><AllocationForm key={`allocation-${payment.id}-${operationKey}`} workspaceId={workspaceId} debtId={debtId} csrf={csrf} operationKey={operationKey} revision={revision} payment={payment} moneyLocale={result.data.locale} installments={result.data.installments} locale={locale} loginPath={loginPath} onSaved={()=>refresh(true)}/></details>}</li>)}</ul>}</section>
  <section className="space-y-3"><h2 className="text-xl font-semibold">{es?'Historial de asignaciones':'Allocation history'}</h2>{history.every(payment=>payment.allocationHistory.length===0)?<p>{es?'No hay asignaciones registradas.':'No allocations recorded.'}</p>:<ul className="space-y-3">{history.flatMap(payment=>payment.allocationHistory.map(entry=><li key={`${payment.id}-${entry.id}`}><p>{es?'Pago':'Repayment'} {payment.id} · <time dateTime={entry.createdAt}>{formatTime(locale, entry.createdAt)}</time>{entry.reason && ` · ${entry.reason}`}</p>{entry.allocations.length===0?<p>{es?'Asignaciones eliminadas':'Allocations cleared'}</p>:<ul>{entry.allocations.map(allocation=><li key={allocation.installmentId}>{es?'Cuota':'Installment'} {allocation.installmentId}: {allocation.amount}</li>)}</ul>}</li>))}</ul>}</section>
  {canRepay && debt.outstandingMinor!=='0' && csrf && <section id="record-principal-repayment" className="space-y-3"><h2 className="text-xl font-semibold">{es?'Registrar pago del principal':'Record principal repayment'}</h2>
   <p><Link href={`${back}/movement?${movementQuery}`} state={{ repaymentDirection: debt.direction === 'owe' ? 'out' : 'in' }}>{es?'Registrar primero un movimiento de principal':'Record a principal movement first'}</Link></p>
   {returnedId && <p role="status" tabIndex={-1} ref={receiptRef}>{savedMovement
    ? (es ? 'Movimiento guardado. Revisa y confirma el pago por separado.' : 'Movement saved. Review and confirm the repayment separately.')
    : (es ? 'Movimiento guardado. No está disponible para este pago. Revisa la dirección, la fecha y la moneda.' : 'Movement saved. It is unavailable for this repayment. Check the direction, date and currency.')}</p>}
   {eligible.length===0?<p>{es?'No hay movimientos de principal elegibles disponibles.':'No eligible principal movements are available.'}</p>:<RepaymentForm initialMovement={savedMovement} key={`repayment-${operationKey}-${savedMovement?.movementId ?? ''}`} workspaceId={workspaceId} debtId={debtId} csrf={csrf} operationKey={operationKey} revision={revision} moneyLocale={result.data.locale} eligible={eligible} installments={result.data.installments} locale={locale} loginPath={loginPath} onCurrent={(current)=>{ setRevision(current.revision) }} onSaved={()=>refresh(true)}/>}
  </section>}
 </div>
}

type Translate = (en: string, spanish: string) => string
function ErrorText({ id, message, errorRef }: { id: string; message: string | null; errorRef: RefObject<HTMLParagraphElement | null> }) {
 if (!message) return null
 return <p id={id} role="alert" tabIndex={-1} ref={errorRef} className="outline-none">{message}</p>
}

function InstallmentForm({ workspaceId, debtId, csrf, operationKey, revision, currency, startOn, enrollment, locale, loginPath, onSaved }: {
 workspaceId: number; debtId: string; csrf: string; operationKey: string; revision: number; currency: string; startOn: string
 enrollment: { id: number; dueOn: string; principal: string; paid: string } | null
 locale: string; loginPath: string; onSaved: () => Promise<void>
}) {
 const es = locale === 'es'; const t: Translate = (en, spanish) => es ? spanish : en
 const initialDue = enrollment?.dueOn ?? ''
 const initialPrincipal = enrollment ? enrollment.principal.replace(`${currency} `, '') : ''
 const [dueOn,setDueOn]=useState(initialDue); const [principal,setPrincipal]=useState(initialPrincipal)
 const [review,setReview]=useState<InstallmentReview|null>(null)
 const [blocked,setBlocked]=useState(false)
 const [busy,setBusy]=useState(false); const [error,setError]=useState<string|null>(null); const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 const errorId=`installment-error-${enrollment?.id ?? 'new'}`
 const prefix=enrollment?.id ?? 'new'
 async function preview(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy) return
  setBusy(true); setError(null)
  try {
   const outcome=await previewInstallmentChange({data:{workspaceId,debtId,csrf,installmentId:enrollment?.id,dueOn,principal,revision,operationKey}})
   if (outcome.status===200&&outcome.review) { setReview(outcome.review); return }
   if (outcome.status===401) { goToLogin(loginPath); return }
   if (outcome.status===409) setError(t('The debt changed. Return to the debt and review the current schedule before retrying.','La deuda cambió. Vuelve a la deuda y revisa el plan actual antes de reintentar.'))
   else if (outcome.status===422) setError(t('Enter a principal amount and a due date on or after the debt start.','Introduce el importe y una fecha de vencimiento igual o posterior al inicio de la deuda.'))
   else if (outcome.status===502) setError(t('The review is unavailable. Keep your draft and try again.','La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.'))
   else setError(t('The debt is unavailable.','La deuda no está disponible.'))
  } catch { setError(t('The review is unavailable. Keep your draft and try again.','La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.')) } finally { setBusy(false) }
 }
 async function confirm() {
  if (busy||blocked||!review) return
  setBusy(true); setError(null)
  try {
   const outcome=await saveDebtInstallment({data:{workspaceId,debtId,csrf,installmentId:enrollment?.id,dueOn,principal,revision,operationKey}})
   if (outcome.status>=200&&outcome.status<300) { setReview(null); await onSaved(); return }
   if (outcome.status===401) { goToLogin(loginPath); return }
   if (uncertainWrite(outcome.status)) throw new Error()
   setReview(null)
   setError(outcome.status===409?t('The debt or schedule changed. Return to the debt and review current records.','La deuda o el plan cambió. Vuelve a la deuda y revisa los datos actuales.')
    :outcome.status===403?t('You cannot access this debt or its related records.','No tienes acceso a esta deuda o sus registros relacionados.')
    :outcome.status===422?t('Check the date, amount and allocation limits.','Revisa la fecha, el importe y los límites de asignación.')
    :t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.'))
  } catch { setBlocked(true); setError(t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.')) } finally { setBusy(false) }
 }
 if (review) return <section className="space-y-3"><h2 className="text-lg font-semibold">{t('Review installment','Revisar cuota')}</h2><ErrorText id={errorId} message={error} errorRef={errorRef}/>
  {enrollment && <p>{t('Current plan','Plan actual')}: {enrollment.dueOn} · {enrollment.principal} · {t('Paid','Pagado')}: {enrollment.paid}</p>}
  <p>{t('Due date (workspace local)','Fecha de vencimiento (local del espacio)')}: {review.dueOn}</p><p>{t('Planned principal','Principal previsto')}: {review.principal} {review.currency}</p><p>{t('This plan does not record a payment or money movement.','Este plan no registra un pago ni un movimiento de dinero.')}</p>
  <div className="flex flex-wrap gap-2"><button type="button" value="save" disabled={busy || blocked} onClick={()=>void confirm()} className={buttonVariants()}>{t('Confirm','Confirmar')}</button><button type="button" disabled={busy || blocked} onClick={()=>{setError(null);setReview(null)}} className={buttonVariants({variant:'secondary'})}>{t('Edit draft','Editar borrador')}</button></div>
 </section>
 return <form onSubmit={(event)=>void preview(event)} className="space-y-3" aria-busy={busy}>
  <ErrorText id={errorId} message={error} errorRef={errorRef}/>
  <input type="hidden" name="formKind" value="installment"/><input type="hidden" name="revision" value={revision}/><input type="hidden" name="operationKey" value={operationKey}/>{enrollment&&<input type="hidden" name="installmentId" value={enrollment.id}/>}
  <div><label htmlFor={`due-${prefix}`}>{t('Due date','Fecha de vencimiento')}</label><Input id={`due-${prefix}`} name="dueOn" type="date" min={startOn} required disabled={busy} value={dueOn} aria-describedby={error?errorId:undefined} onChange={event=>setDueOn(event.target.value)}/></div>
  <div><label htmlFor={`principal-${prefix}`}>{t('Planned principal','Principal previsto')}</label><Input id={`principal-${prefix}`} name="principal" inputMode="decimal" required disabled={busy} value={principal} aria-describedby={error?errorId:undefined} onChange={event=>setPrincipal(event.target.value)}/></div>
  <button className={buttonVariants()} type="submit" name="action" value="review" disabled={busy}>{t('Review installment','Revisar cuota')}</button>
 </form>
}

function AllocationForm({ workspaceId, debtId, csrf, operationKey, revision, payment, moneyLocale, installments, locale, loginPath, onSaved }: {
 workspaceId: number; debtId: string; csrf: string; operationKey: string; revision: number; payment: DebtDetail['history'][number]; moneyLocale: string
 installments: DebtDetail['installments']; locale: string; loginPath: string; onSaved: () => Promise<void>
}) {
 const es = locale === 'es'; const t: Translate = (en, spanish) => es ? spanish : en
 const repaymentId=payment.id
 const previous=payment.allocationHistory.at(-1)?.allocations ?? []
 const [values,setValues]=useState<Record<number,string>>(()=>Object.fromEntries(previous.map(item=>[item.installmentId,item.amount.replace(/^[A-Z]{3} /,'')])))
 const [reason,setReason]=useState('')
 const [review,setReview]=useState<AllocationReview|null>(null)
 const [blocked,setBlocked]=useState(false)
 const [busy,setBusy]=useState(false); const [error,setError]=useState<string|null>(null); const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 const errorId=`allocation-error-${repaymentId}`
 const allocations=()=>installments.map(item=>({installmentId:item.id,amount:values[item.id]??''})).filter(item=>item.amount.trim()!=='')
 async function preview(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy) return
  setBusy(true); setError(null)
  try {
   const remainder=accountPreview(payment.amount,allocations().map(item=>item.amount),moneyLocale)
   if (!remainder || remainder.startsWith('-')) {
    setError(t('Check allocation amounts and the payment total.','Revisa los importes asignados y el total del pago.'))
    return
   }
   const outcome=await previewAllocationCorrection({data:{workspaceId,debtId,csrf,repaymentId,reason,revision,operationKey,allocations:allocations()}})
   if (outcome.status===200&&outcome.review) { setReview(outcome.review); return }
   if (outcome.status===401) { goToLogin(loginPath); return }
   if (outcome.status===409) setError(t('The debt changed. Return to the debt and review the current schedule before retrying.','La deuda cambió. Vuelve a la deuda y revisa el plan actual antes de reintentar.'))
   else if (outcome.status===422) setError(t('Enter a reason for the correction.','Introduce un motivo para la corrección.'))
   else if (outcome.status===502) setError(t('The review is unavailable. Keep your draft and try again.','La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.'))
   else setError(t('The debt is unavailable.','La deuda no está disponible.'))
  } catch { setError(t('The review is unavailable. Keep your draft and try again.','La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.')) } finally { setBusy(false) }
 }
 async function confirm() {
  if (busy||blocked||!review) return
  setBusy(true); setError(null)
  try {
   const outcome=await saveAllocationCorrection({data:{workspaceId,debtId,csrf,repaymentId,reason,revision,operationKey,allocations:allocations()}})
   if (outcome.status>=200&&outcome.status<300) { setReview(null); await onSaved(); return }
   if (outcome.status===401) { goToLogin(loginPath); return }
   if (uncertainWrite(outcome.status)) throw new Error()
   setReview(null)
   setError(outcome.status===409?t('The debt or schedule changed. Return to the debt and review current records.','La deuda o el plan cambió. Vuelve a la deuda y revisa los datos actuales.')
    :outcome.status===403?t('You cannot access this debt or its related records.','No tienes acceso a esta deuda o sus registros relacionados.')
    :outcome.status===422?t('Check the date, amount and allocation limits.','Revisa la fecha, el importe y los límites de asignación.')
    :t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.'))
  } catch { setBlocked(true); setError(t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.')) } finally { setBusy(false) }
 }
 if (review) return <section className="space-y-3"><h2 className="text-lg font-semibold">{t('Review allocation correction','Revisar corrección de asignación')}</h2><ErrorText id={errorId} message={error} errorRef={errorRef}/>
  <p>{t('This changes only the allocation. The bank balance and principal remain unchanged.','Solo cambia el reparto. Se mantienen el saldo bancario y el principal.')}</p>
  {installments.map(item=><p key={item.id}>{item.dueOn} · {t('Before','Antes')}: {previous.find(a=>a.installmentId===item.id)?.amount ?? '0'} · {t('After','Después')}: {review.allocations.find(a=>a.installmentId===item.id)?.amount ?? '0'}</p>)}
  <p>{t('Unallocated','Sin asignar')}: {accountPreview(payment.amount,previous.map(a=>a.amount),moneyLocale)} → {accountPreview(payment.amount,review.allocations.map(a=>a.amount),moneyLocale)}</p>
  <p>{t('Reason','Motivo')}: {review.reason}</p>
  <div className="flex flex-wrap gap-2"><button type="button" value="save" disabled={busy || blocked} onClick={()=>void confirm()} className={buttonVariants()}>{t('Confirm','Confirmar')}</button><button type="button" disabled={busy || blocked} onClick={()=>{setError(null);setReview(null)}} className={buttonVariants({variant:'secondary'})}>{t('Edit draft','Editar borrador')}</button></div>
 </section>
 return <form onSubmit={(event)=>void preview(event)} className="space-y-3" aria-busy={busy}>
  <ErrorText id={errorId} message={error} errorRef={errorRef}/>
  <input type="hidden" name="formKind" value="allocation"/><input type="hidden" name="revision" value={revision}/><input type="hidden" name="operationKey" value={operationKey}/><input type="hidden" name="repaymentId" value={repaymentId}/>
  <p>{t('Enter the complete allocations replacing the previous ones. Leave all blank to remove allocations.','Introduce las asignaciones completas que sustituyen a las anteriores. Deja todo vacío para quitar las asignaciones.')}</p>
  {installments.map(installment=><div key={installment.id}><label htmlFor={`correction-${repaymentId}-${installment.id}`}>{installment.dueOn} · {installment.principal}</label><Input id={`correction-${repaymentId}-${installment.id}`} name={`allocation-${installment.id}`} inputMode="decimal" disabled={busy} value={values[installment.id]??''} aria-describedby={error?errorId:undefined} onChange={event=>setValues(current=>({...current,[installment.id]:event.target.value}))}/></div>)}
  <div><label htmlFor={`reason-${repaymentId}`}>{t('Reason','Motivo')}</label><Input id={`reason-${repaymentId}`} name="reason" required disabled={busy} value={reason} aria-describedby={error?errorId:undefined} onChange={event=>setReason(event.target.value)}/></div>
  <button className={buttonVariants()} type="submit" name="action" value="review" disabled={busy}>{t('Review correction','Revisar corrección')}</button>
 </form>
}

function RepaymentForm({ workspaceId, debtId, csrf, operationKey, revision, moneyLocale, eligible, initialMovement, installments, locale, loginPath, onCurrent, onSaved }: {
 initialMovement?: DebtDetail['movements'][number]
 workspaceId: number; debtId: string; csrf: string; operationKey: string; revision: number
 moneyLocale: string; eligible: DebtDetail['movements']; installments: DebtDetail['installments']; locale: string; loginPath: string
 onCurrent: (current: DebtCurrent) => void; onSaved: () => Promise<void>
}) {
 const es = locale === 'es'; const t: Translate = (en, spanish) => es ? spanish : en
 const [movementId,setMovementId]=useState(initialMovement?.movementId ?? '')
 const [amount,setAmount]=useState(initialMovement?.amount.replace(initialMovement.currency+' ','') ?? '')
 const [values,setValues]=useState<Record<number,string>>(()=>Object.fromEntries(installments.map(item=>[item.id,''])))
 const [review,setReview]=useState<DebtRepaymentPreview|null>(null); const [current,setCurrent]=useState<DebtCurrent|null>(null)
 const [blocked,setBlocked]=useState(false)
 const [busy,setBusy]=useState(false); const [error,setError]=useState<string|null>(null); const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 const errorId='repayment-error'
 const allocations=()=>installments.map(item=>({installmentId:item.id,amount:values[item.id]??''})).filter(item=>item.amount.trim()!=='')
 function applyCurrent(next: DebtCurrent | undefined) { if(!next) return; setCurrent(next); onCurrent(next) }
 async function preview(event: FormEvent<HTMLFormElement>) {
  event.preventDefault(); if (busy) return
  setBusy(true); setError(null)
  try {
   const outcome=await previewDebtRepayment({data:{workspaceId,debtId,csrf,body:{movementId,amount,revision,operationKey,allocations:allocations()}}})
   if (outcome.status===200&&outcome.review) { setReview(outcome.review); return }
   if (outcome.status===401) { goToLogin(loginPath); return }
   if (outcome.current) applyCurrent(outcome.current)
   setError(outcome.status===409?t('The debt or movement changed. Review current records and your draft before trying again.','La deuda o el movimiento cambió. Revisa los datos actuales y tu borrador antes de reintentar.')
    :outcome.status===403?t('You cannot access this debt or its related records.','No tienes acceso a esta deuda o sus registros relacionados.')
    :outcome.status===422?t('Check the counterparty, movement, amount, currency and dates.','Revisa la contraparte, el movimiento, el importe, la moneda y las fechas.')
    :outcome.status>=500?t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.')
    :t('The request could not be completed.','No se pudo completar la solicitud.'))
  } catch { setError(t('The review is unavailable. Keep your draft and try again.','La revisión no está disponible. Conserva el borrador e inténtalo de nuevo.')) } finally { setBusy(false) }
 }
 async function confirm() {
  if (busy||blocked||!review) return
  setBusy(true); setError(null)
  try {
   const outcome=await recordDebtRepayment({data:{workspaceId,debtId,csrf,body:{movementId,amount,revision,operationKey,allocations:allocations()}}})
   if (outcome.status>=200&&outcome.status<300) { setReview(null); await onSaved(); return }
   if (outcome.status===401) { goToLogin(loginPath); return }
   if (outcome.current) applyCurrent(outcome.current)
   if (uncertainWrite(outcome.status)) throw new Error()
   setReview(null)
   setError(outcome.status===409?t('The debt or movement changed. Review current records and your draft before trying again.','La deuda o el movimiento cambió. Revisa los datos actuales y tu borrador antes de reintentar.')
    :outcome.status===403?t('You cannot access this debt or its related records.','No tienes acceso a esta deuda o sus registros relacionados.')
    :outcome.status===422?t('Check the counterparty, movement, amount, currency and dates.','Revisa la contraparte, el movimiento, el importe, la moneda y las fechas.')
    :outcome.status>=500?t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.')
    :t('The request could not be completed.','No se pudo completar la solicitud.'))
  } catch { setBlocked(true); setError(t('The result is unknown. Check the debt history before continuing.','Se desconoce el resultado. Revisa el historial antes de continuar.')) } finally { setBusy(false) }
 }
 if (review) return <section className="space-y-3"><h2 className="text-lg font-semibold">{t('Review principal repayment','Revisar pago del principal')}</h2><ErrorText id={errorId} message={error} errorRef={errorRef}/>{current&&<p>{t('Current principal outstanding','Principal pendiente actual')}: {current.outstanding}</p>}
  <dl className="space-y-2"><dt>{t('Principal outstanding before repayment on this date','Principal pendiente antes del pago en esta fecha')}</dt><dd>{review.outstanding}</dd><dt>{t('Principal repayment','Pago del principal')}</dt><dd>{review.amount}</dd><dt>{t('Principal outstanding after repayment on this date','Principal pendiente después del pago en esta fecha')}</dt><dd>{review.remaining}</dd><dt>{t('Money movement and effective date','Movimiento de dinero y fecha efectiva')}</dt><dd>{review.movement.movementId} · {review.movement.effectiveOn}</dd></dl>
  <p>{t('Unallocated','Sin asignar')}: {accountPreview(review.amount,allocations().map(item=>item.amount),moneyLocale) ?? '—'}</p>
  <h3 className="font-semibold">{t('Allocations','Asignaciones')}</h3>{allocations().length>0?allocations().map(item=><p key={item.installmentId}>{t('Installment','Cuota')} {item.installmentId}: {item.amount}</p>):<p>{t('Unallocated','Sin asignar')}</p>}<p>{t('Interest and fees are recorded separately.','Los intereses y cargos se registran por separado.')}</p>
  <div className="flex flex-wrap gap-2"><button type="button" value="save" disabled={busy || blocked} onClick={()=>void confirm()} className={buttonVariants()}>{t('Confirm repayment','Confirmar pago')}</button><button type="button" disabled={busy || blocked} onClick={()=>{setError(null);setReview(null)}} className={buttonVariants({variant:'secondary'})}>{t('Edit draft','Editar borrador')}</button></div>
 </section>
 return <form onSubmit={(event)=>void preview(event)} className="space-y-4" aria-busy={busy}>
  <ErrorText id={errorId} message={error} errorRef={errorRef}/>{current&&<p>{t('Current principal outstanding','Principal pendiente actual')}: {current.outstanding}</p>}
  <input type="hidden" name="revision" value={revision}/><input type="hidden" name="operationKey" value={operationKey}/>
  <div><label htmlFor="movementId">{t('Money movement','Movimiento de dinero')}</label><select id="movementId" name="movementId" required disabled={busy} aria-describedby={error?errorId:undefined} value={movementId} onChange={event=>{
   const movement=eligible.find(item=>item.movementId===event.target.value)
   setMovementId(event.target.value)
   setAmount(movement?.amount.replace(movement.currency+' ','')??'')
  }} className="block w-full rounded border bg-background p-2"><option value="" disabled>{t('Select a movement','Selecciona un movimiento')}</option>{eligible.map(m=><option key={m.movementId} value={m.movementId}>{m.effectiveOn} · {m.amount} · {m.movementId}</option>)}</select></div>
  <div><label htmlFor="amount">{t('Principal repayment','Pago del principal')}</label><Input id="amount" name="amount" inputMode="decimal" required disabled={busy} value={amount} aria-describedby={error?errorId:undefined} onChange={event=>setAmount(event.target.value)}/></div>
  {installments.length>0&&<fieldset className="space-y-2"><legend>{t('Optional allocations','Asignaciones opcionales')}</legend><p>{t('Leaving an amount blank does not mark that installment paid.','Dejar vacío no marca la cuota como pagada.')}</p>{installments.map(installment=><div key={installment.id}><label htmlFor={`allocation-${installment.id}`}>{installment.dueOn} · {t('Planned','Previsto')} {installment.principal} · {t('Paid','Pagado')} {installment.paid}</label><Input id={`allocation-${installment.id}`} name={`allocation-${installment.id}`} inputMode="decimal" disabled={busy} value={values[installment.id]??''} aria-describedby={error?errorId:undefined} onChange={event=>setValues(current=>({...current,[installment.id]:event.target.value}))}/></div>)}</fieldset>}
  <button className={buttonVariants()} type="submit" name="action" value="review" disabled={busy}>{t('Review repayment','Revisar pago')}</button>
 </form>
}

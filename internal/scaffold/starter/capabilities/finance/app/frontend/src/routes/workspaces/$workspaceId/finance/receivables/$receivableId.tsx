import { receivableClientLabel } from '../../../../../lib/receivable-client-label'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import {
 loadReceivable,
 previewReceivableCorrection,
 resolveReceivableCorrectionDate,
 submitReceivableCorrection,
 updateCollectionSchedule,
 type CollectionSchedule,
 type Receivable,
 type ReceivableDraft,
} from '../../../../../server/finance-receivables'
import {
 previewReceipt,
 submitReceipt,
 type ReceiptContext,
 type ReceiptDraft,
 type ReceiptPreviewOutcome,
} from '../../../../../server/finance-receipts'
import { ProviderCollectionsSection } from '../../../../../components/finance-provider-collections'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { ReceivableReminderSection } from '../../../../../components/finance-receivable-reminder'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { useLocale } from '../../../../../lib/locale'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { ClosingReturn, closingSearch } from "../../../../../components/finance-closing-return"

const numericQuery = z.union([z.string(), z.number().int().nonnegative().safe()]).transform(String)
const queryId = numericQuery.optional().catch(undefined)
const schema=z.object({...closingSearch,clientList:z.string().optional().catch(undefined),positionAsOf:z.string().optional().catch(undefined),asOf:z.string().optional().catch(undefined),clientId:queryId,engagementId:queryId,status:z.string().optional().catch(undefined),page:z.coerce.number().int().min(1).max(10000).optional().catch(undefined),saved:queryId,receipt:z.enum(['select','record']).optional().catch(undefined),provider:z.enum(['identify','accounts','settle']).optional().catch(undefined),accountPage:z.coerce.number().int().min(1).max(10000).optional().catch(undefined),accountId:z.string().optional().catch(undefined),collectionAfter:numericQuery.pipe(z.string().regex(/^\d+$/)).optional().catch(undefined),reviewId:numericQuery.pipe(z.string().regex(/^[1-9]\d*$/)).optional().catch(undefined)})
export const Route=createFileRoute('/workspaces/$workspaceId/finance/receivables/$receivableId')({validateSearch:schema,loaderDeps:({search})=>({asOf:search.asOf??'',receiptMode:search.receipt??'',providerMode:search.provider??'',accountPage:search.accountPage??1,accountId:search.accountId??'',collectionAfter:search.collectionAfter??'',reviewId:search.reviewId??'',saved:search.saved??''}),loader:async({params,deps})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadReceivable({data:{workspaceId,id:params.receivableId,...deps}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/receivables/${encodeURIComponent(params.receivableId)}`});return result},component:Page})

function appendSaved(href: string, saved: string): string {
 const url = new URL(href, 'http://local.invalid')
 url.searchParams.set('saved', saved)
 return `${url.pathname}${url.search}${url.hash}`
}

type PreviewOk = Extract<ReceiptPreviewOutcome, { kind: 'ok' }>

function personalError(locale: string, kind: 'load' | 'invalid-correction' | 'invalid-record' | 'unavailable' | 'reconciliation') {
 const t = (en:string,es:string) => locale === 'es' ? es : en
 switch (kind) {
  case 'load': return t('Could not load current balances. Keep your draft and try again.','No se pudieron cargar los saldos actuales. Conserva el borrador e inténtalo de nuevo.')
  case 'invalid-correction': return t('The correction date cannot precede the original receipt.','La fecha de corrección no puede preceder el recibo original.')
  case 'invalid-record': return t('Check the amount and effective date; the date cannot precede the receivable.','Revisa el importe y la fecha efectiva; la fecha no puede preceder la cuenta por cobrar.')
  case 'unavailable': return t('This receipt or account is no longer available for this action.','Este recibo o cuenta ya no está disponible para esta acción.')
  case 'reconciliation': return t('Reconciliation is required before recording or correcting receipts. Keep your draft until reconciliation is complete.','Se requiere conciliación antes de registrar o corregir recibos. Conserva el borrador hasta completar la conciliación.')
 }
}

function ReceiptCorrectionForm({ receipt, workspaceId, receivableId, csrf, locale, operationKey, detail }: { receipt: ReceiptContext['receipts'][number]; workspaceId: number; receivableId: string; csrf: string; locale: string; operationKey: string; detail: string }) {
 const t = (en:string,es:string) => locale==='es'?es:en
 const router = useRouter()
 const navigate = useNavigate()
 const [draft, setDraft] = useState<{ effectiveOn:string; reason:string }>({ effectiveOn:'', reason:'' })
 const [stage, setStage] = useState<'edit'|'review'|'uncertain'>('edit')
 const [preview, setPreview] = useState<PreviewOk | null>(null)
 const [held, setHeld] = useState(false)
 const [error, setError] = useState<string | null>(null)
 const [busy, setBusy] = useState(false)
 const errorRef = useRef<HTMLParagraphElement>(null)
 useEffect(() => { if (error) errorRef.current?.focus() }, [error])
 const labels = { accountId: t('Account ID','ID de cuenta'), effectiveOn: t('Effective date','Fecha efectiva'), reason: t('Reason','Motivo') }
 function requestDraft(): ReceiptDraft {
  return { accountId: receipt.accountId, amount: '', effectiveOn: draft.effectiveOn, paymentMethod: '', reference: '', reason: draft.reason }
 }
 async function runPreview(event?: FormEvent<HTMLFormElement>) {
  event?.preventDefault()
  if (busy) return
  setError(null); setBusy(true)
  try {
   const outcome = await previewReceipt({ data: { workspaceId, receivableId, csrf, correction: true, receiptId: receipt.id, draft: requestDraft() } })
   if (outcome.kind === 'ok') { setPreview(outcome); setHeld(false); setStage('review'); return }
   setHeld(outcome.kind === 'reconciliation')
   setError(outcome.kind === 'reconciliation' ? personalError(locale, 'reconciliation') : outcome.kind === 'invalid' ? personalError(locale, 'invalid-correction') : outcome.kind === 'unavailable' ? personalError(locale, 'unavailable') : personalError(locale, 'load'))
   setStage('edit')
  } catch { setError(personalError(locale, 'load')); setStage('edit') } finally { setBusy(false) }
 }
 async function runSubmit() {
  if (busy || !preview) return
  setError(null); setBusy(true)
  try {
   const outcome = await submitReceipt({ data: { workspaceId, receivableId, csrf, correction: true, receiptId: receipt.id, draft: requestDraft(), expectedOutstandingMinor: preview.expectedOutstandingMinor, expectedBalanceMinor: preview.expectedBalanceMinor, expectedRevision: preview.expectedRevision, operationKey: `${operationKey}-correction-${receipt.id}` } })
   if (outcome.kind === 'saved') { await router.invalidate(); void navigate({ href: appendSaved(detail, 'receipt-corrected') }); return }
   if (outcome.kind === 'uncertain') { setError(t('The result is unknown. Retry the same confirmation to avoid duplicates.','Se desconoce el resultado. Reintenta la misma confirmación para evitar duplicados.')); setStage('uncertain'); return }
   setStage('edit'); setHeld(false)
   setError(outcome.kind === 'conflict' ? t('The balance or receivable changed. Review the current values before confirming.','El saldo o la cuenta por cobrar cambió. Revisa los valores actuales antes de confirmar.') : t('The receipt could not be saved. Check the details and your permissions.','No se pudo guardar el recibo. Revisa los datos y tus permisos.'))
  } catch { setError(t('The result is unknown. Retry the same confirmation to avoid duplicates.','Se desconoce el resultado. Reintenta la misma confirmación para evitar duplicados.')); setStage('uncertain') } finally { setBusy(false) }
 }
 if (stage === 'review' && preview) return <div className="space-y-2">
  <h3>{t('Review receipt correction','Revisar corrección del recibo')}</h3>
  <dl>
   <dt>{labels.accountId}</dt><dd>{receipt.accountId}</dd>
   <dt>{labels.effectiveOn}</dt><dd>{draft.effectiveOn || '—'}</dd>
   <dt>{labels.reason}</dt><dd>{draft.reason || '—'}</dd>
   {preview.original ? <><dt>{t('Original receipt','Recibo original')}</dt><dd>{preview.original.amount}; {preview.original.effectiveOn}</dd></> : null}
   <dt>{t('Account','Cuenta')}</dt><dd>{preview.data.account?.name}</dd>
   <dt>{t('Current account balance','Saldo actual de la cuenta')}</dt><dd>{preview.data.account?.balance}</dd>
   <dt>{t('Outstanding','Pendiente')}</dt><dd>{preview.data.outstanding}</dd>
   <dt>{t('Outstanding after this action as of today','Pendiente tras esta acción a fecha de hoy')}</dt><dd>{preview.data.resultingOutstanding ?? ''}</dd>
  </dl>
  <p>{t('This records a financial movement.','Esto registra un movimiento financiero.')}</p>
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <form className="space-y-2" noValidate onSubmit={(event) => { event.preventDefault(); void runSubmit() }}>
   <input type="hidden" name="receiptAction" value="correct" />
   <input type="hidden" name="expectedRevision" value={preview.expectedRevision} />
   <input type="hidden" name="expectedOutstandingMinor" value={preview.expectedOutstandingMinor} />
   <input type="hidden" name="expectedBalanceMinor" value={preview.expectedBalanceMinor} />
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Confirm correction','Confirmar corrección')}</button>
  </form>
  <a href={detail} onClick={(event) => { event.preventDefault(); setError(null); setStage('edit') }}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a>
 </div>
 if (stage === 'uncertain' && preview) return <div className="space-y-2">
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <dl>
   <dt>{labels.accountId}</dt><dd>{receipt.accountId}</dd>
   <dt>{labels.effectiveOn}</dt><dd>{draft.effectiveOn}</dd>
   <dt>{labels.reason}</dt><dd>{draft.reason}</dd>
  </dl>
  <form className="space-y-2" noValidate onSubmit={(event) => { event.preventDefault(); void runSubmit() }}>
   <input type="hidden" name="receiptAction" value="correct" />
   <input type="hidden" name="expectedRevision" value={preview.expectedRevision} />
   <input type="hidden" name="expectedOutstandingMinor" value={preview.expectedOutstandingMinor} />
   <input type="hidden" name="expectedBalanceMinor" value={preview.expectedBalanceMinor} />
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Retry confirmation','Reintentar confirmación')}</button>
  </form>
 </div>
 return <form className="space-y-2" noValidate onSubmit={(event) => void runPreview(event)}>
  <input type="hidden" name="receiptAction" value="correct" />
  <input type="hidden" name="receiptReview" value="1" />
  {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
  <label className="block">{t('Correction date','Fecha de corrección')} <Input name="effectiveOn" type="date" value={draft.effectiveOn} onChange={event => setDraft({ ...draft, effectiveOn: event.target.value })} required /></label>
  <label className="block">{t('Reason','Motivo')} <Input name="reason" value={draft.reason} onChange={event => setDraft({ ...draft, reason: event.target.value })} required /></label>
  <button className={buttonVariants()} type="submit" disabled={busy}>{held ? t('Check reconciliation','Comprobar conciliación') : t('Review correction','Revisar corrección')}</button>
 </form>
}

function ReceiptSection({data,csrf,operationKey,locale,recordHref,workspaceId,receivableId,detail,positionAsOf}:{data:ReceiptContext|null;csrf:string|null|undefined;operationKey:string;locale:string;recordHref:string;workspaceId:string;receivableId:string;detail:string;positionAsOf?:string}){
 const t=(en:string,es:string)=>locale==='es'?es:en
 const positionQuery=positionAsOf?`?${new URLSearchParams({positionAsOf})}`:''
 const accountHref=(accountId:string,movementId?:string)=>`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(accountId)}${positionQuery}${movementId?`#movement-${encodeURIComponent(movementId)}`:''}`
 if(!data)return <section><h2>{t('Receipts','Recibos')}</h2><p>{t('Receipt history is unavailable.','El historial de recibos no está disponible.')}</p></section>
 const corrected=new Set(data.receipts.filter(r=>r.correctionOf!==null).map(r=>String(r.correctionOf)))
 return <section className="space-y-3 border-t pt-4"><h2>{t('Receipts','Recibos')}</h2>{data.reconciliationRequired?<p role="status">{t('Reconciliation is required before the outstanding balance is available or receipts can be recorded or corrected.','Se requiere conciliación antes de conocer el saldo pendiente o registrar o corregir recibos.')}</p>:<p>{t('Outstanding','Pendiente')}: {data.outstanding||t('Unavailable','No disponible')}</p>}
 {data.canRecord&&!data.reconciliationRequired&&data.outstandingMinor!==null&&BigInt(data.outstandingMinor)>0n&&csrf&&<a className={buttonVariants()} href={recordHref}>{t('Record receipt','Registrar recibo')}</a>}
 <p className="text-sm text-muted-foreground">{t('Receipt references are text references and do not verify an original document.','Las referencias de recibo son referencias de texto y no verifican un documento original.')}</p>
 {data.receipts.length===0?<p>{t('No receipts recorded.','No hay recibos registrados.')}</p>:<ul>{data.receipts.map(r=><li key={r.id}><p>{r.amount} · {r.effectiveOn} · {t('Account','Cuenta')} <a className="underline underline-offset-2" href={accountHref(r.accountId,r.movementId)}>{r.accountId}</a> · {r.paymentMethod} · {t('Reference (text only)','Referencia (solo texto)')}: {r.reference} {r.correctionOf!==null?`${t('Correction of receipt','Corrección del recibo')} ${r.correctionOf}: ${r.reason}`:corrected.has(r.id)?t('Corrected','Corregido'):''}{r.transactionId&&<> · <a className="underline underline-offset-2" href={`/workspaces/${encodeURIComponent(workspaceId)}/transactions?details=${encodeURIComponent(r.transactionId)}`}>{t('View transaction','Ver transacción')}</a></>}</p>
 {data.canCorrect&&csrf&&r.correctionOf===null&&!corrected.has(r.id)&&<ReceiptCorrectionForm receipt={r} workspaceId={Number(workspaceId)} receivableId={receivableId} csrf={csrf} locale={locale} operationKey={operationKey} detail={detail}/>}</li>)}</ul>}
 </section>
}

function ReceiptRecordForm({workspaceId,receivableId,csrf,operationKey,locale,draftAccountId,account,methods,detail}:{workspaceId:number;receivableId:string;csrf:string;operationKey:string;locale:string;draftAccountId:string;account:{id:string;name:string;currency:string};methods:{id:string;name:string;enabled:boolean}[];detail:string}){
 const t=(en:string,es:string)=>locale==='es'?es:en
 const router=useRouter();const navigate=useNavigate()
 const [draft,setDraft]=useState<ReceiptDraft>({accountId:draftAccountId,amount:'',effectiveOn:'',paymentMethod:'',reference:'',reason:''})
 const [stage,setStage]=useState<'edit'|'review'|'uncertain'>('edit')
 const [preview,setPreview]=useState<PreviewOk|null>(null)
 const [held,setHeld]=useState(false)
 const [error,setError]=useState<string|null>(null)
 const [busy,setBusy]=useState(false)
 const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 const labels:Record<keyof ReceiptDraft,string>={accountId:t('Account ID','ID de cuenta'),amount:t('Amount','Importe'),effectiveOn:t('Effective date','Fecha efectiva'),paymentMethod:t('Payment method','Método de pago'),reference:t('Reference','Referencia'),reason:t('Reason','Motivo')}
 async function runPreview(event?:FormEvent<HTMLFormElement>){
  event?.preventDefault()
  if(busy)return
  setError(null);setBusy(true)
  try{
   const outcome=await previewReceipt({data:{workspaceId,receivableId,csrf,correction:false,draft}})
   if(outcome.kind==='ok'){setPreview(outcome);setHeld(false);setStage('review');return}
   setHeld(outcome.kind==='reconciliation')
   setError(outcome.kind==='reconciliation'?personalError(locale,'reconciliation'):outcome.kind==='invalid'?personalError(locale,'invalid-record'):outcome.kind==='unavailable'?personalError(locale,'unavailable'):personalError(locale,'load'))
   setStage('edit')
  }catch{setError(personalError(locale,'load'));setStage('edit')}finally{setBusy(false)}
 }
 async function runSubmit(){
  if(busy||!preview)return
  setError(null);setBusy(true)
  try{
   const outcome=await submitReceipt({data:{workspaceId,receivableId,csrf,correction:false,draft,expectedOutstandingMinor:preview.expectedOutstandingMinor,expectedBalanceMinor:preview.expectedBalanceMinor,expectedRevision:preview.expectedRevision,operationKey}})
   if(outcome.kind==='saved'){await router.invalidate();void navigate({href:appendSaved(detail,'receipt')});return}
   if(outcome.kind==='uncertain'){setError(t('The result is unknown. Retry the same confirmation to avoid duplicates.','Se desconoce el resultado. Reintenta la misma confirmación para evitar duplicados.'));setStage('uncertain');return}
   setStage('edit');setHeld(false)
   setError(outcome.kind==='conflict'?t('The balance or receivable changed. Review the current values before confirming.','El saldo o la cuenta por cobrar cambió. Revisa los valores actuales antes de confirmar.'):t('The receipt could not be saved. Check the details and your permissions.','No se pudo guardar el recibo. Revisa los datos y tus permisos.'))
  }catch{setError(t('The result is unknown. Retry the same confirmation to avoid duplicates.','Se desconoce el resultado. Reintenta la misma confirmación para evitar duplicados.'));setStage('uncertain')}finally{setBusy(false)}
 }
 if(stage==='review'&&preview)return <div className="space-y-2">
  <h3>{t('Review receipt','Revisar recibo')}</h3>
  <dl>
   {(['accountId','amount','effectiveOn','paymentMethod','reference','reason'] as (keyof ReceiptDraft)[]).map(key=><div key={key}><dt>{labels[key]}</dt><dd>{key==='accountId'?account.id:draft[key]||'—'}</dd></div>)}
   <dt>{t('Account','Cuenta')}</dt><dd>{preview.data.account?.name}</dd>
   <dt>{t('Current account balance','Saldo actual de la cuenta')}</dt><dd>{preview.data.account?.balance}</dd>
   <dt>{t('Outstanding','Pendiente')}</dt><dd>{preview.data.outstanding}</dd>
   <dt>{t('Outstanding after this action as of today','Pendiente tras esta acción a fecha de hoy')}</dt><dd>{preview.data.resultingOutstanding??''}</dd>
  </dl>
  <p>{t('This records a financial movement.','Esto registra un movimiento financiero.')}</p>
  {error?<p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>:null}
  <form className="space-y-2" noValidate onSubmit={(event)=>{event.preventDefault();void runSubmit()}}>
   <input type="hidden" name="receiptAction" value="record"/>
   <input type="hidden" name="expectedRevision" value={preview.expectedRevision}/>
   <input type="hidden" name="expectedOutstandingMinor" value={preview.expectedOutstandingMinor}/>
   <input type="hidden" name="expectedBalanceMinor" value={preview.expectedBalanceMinor}/>
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Confirm receipt','Confirmar recibo')}</button>
  </form>
  <a href={detail}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a>
 </div>
 if(stage==='uncertain'&&preview)return <div className="space-y-2">
  {error?<p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>:null}
  <dl>{(['accountId','amount','effectiveOn','paymentMethod','reference','reason'] as (keyof ReceiptDraft)[]).map(key=><div key={key}><dt>{labels[key]}</dt><dd>{key==='accountId'?account.id:draft[key]||'—'}</dd></div>)}</dl>
  <form className="space-y-2" noValidate onSubmit={(event)=>{event.preventDefault();void runSubmit()}}>
   <input type="hidden" name="receiptAction" value="record"/>
   <input type="hidden" name="expectedRevision" value={preview.expectedRevision}/>
   <input type="hidden" name="expectedOutstandingMinor" value={preview.expectedOutstandingMinor}/>
   <input type="hidden" name="expectedBalanceMinor" value={preview.expectedBalanceMinor}/>
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Retry confirmation','Reintentar confirmación')}</button>
  </form>
 </div>
 return <form className="space-y-4" noValidate onSubmit={(event)=>void runPreview(event)}>
  <input type="hidden" name="receiptAction" value="record"/>
  <input type="hidden" name="receiptReview" value="1"/>
  {error?<p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>:null}
  <div><label>{t('Amount','Importe')} <Input name="amount" value={draft.amount} onChange={event=>setDraft({...draft,amount:event.target.value})} required inputMode="decimal"/></label></div>
  <div><label>{t('Effective date','Fecha efectiva')} <Input name="effectiveOn" type="date" value={draft.effectiveOn} onChange={event=>setDraft({...draft,effectiveOn:event.target.value})} required/></label></div>
  <div><label>{t('Payment method','Método de pago')} <select className="block h-10 w-full rounded-md border bg-background px-3" name="paymentMethod" required value={draft.paymentMethod} onChange={event=>setDraft({...draft,paymentMethod:event.target.value})}><option value="" disabled>{t('Select a method','Selecciona un método')}</option>{methods.filter(m=>m.enabled).map(m=><option key={m.id} value={m.id}>{m.name}</option>)}</select></label></div>
  <div><label>{t('Reference','Referencia')} <Input name="reference" value={draft.reference} onChange={event=>setDraft({...draft,reference:event.target.value})}/></label></div>
  <div><label>{t('Reason for a past date','Motivo para fecha pasada')} <Input name="reason" value={draft.reason} onChange={event=>setDraft({...draft,reason:event.target.value})}/></label></div>
  <button className={buttonVariants()} type="submit" disabled={busy}>{held?t('Check reconciliation','Comprobar conciliación'):t('Review receipt','Revisar recibo')}</button>
 </form>
}

function CollectionScheduleForm({ collection, workspaceId, receivableId, csrf, operationKey, locale, detail }: { collection: CollectionSchedule; workspaceId: number; receivableId: string; csrf: string; operationKey: string; locale: string; detail: string }) {
 const t=(en:string,es:string)=>locale==='es'?es:en
 const router=useRouter();const navigate=useNavigate()
 const [expectedOn,setExpectedOn]=useState(collection.expectedOn)
 const [revision,setRevision]=useState(collection.revision)
 const [currentKey,setCurrentKey]=useState(operationKey)
 const [editable,setEditable]=useState(true)
 const [uncertain,setUncertain]=useState(false)
 const [latest,setLatest]=useState<string|null>(null)
 const [error,setError]=useState<string|null>(null)
 const [busy,setBusy]=useState(false)
 const errorRef=useRef<HTMLParagraphElement>(null)
 const inputRef=useRef<HTMLInputElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 useEffect(()=>{if(latest!==null&&editable&&!uncertain)inputRef.current?.focus()},[latest,editable,uncertain])
 async function submit(event:FormEvent<HTMLFormElement>){
  event.preventDefault()
  if(busy)return
  setError(null);setBusy(true)
  try{
   const outcome=await updateCollectionSchedule({data:{workspaceId,id:receivableId,csrf,expectedOn,revision,operationKey:currentKey}})
   if(outcome.kind==='saved'){await router.invalidate();void navigate({href:appendSaved(detail,'collection')});return}
   if(outcome.kind==='conflict'){
    if(outcome.schedule){setLatest(outcome.schedule.expectedOn);setRevision(outcome.schedule.revision);setEditable(outcome.schedule.canUpdate);setUncertain(false);setCurrentKey(crypto.randomUUID());setError(t('The schedule changed or the operation conflicts. Review the latest date and your draft before saving again.','El calendario cambió o la operación está en conflicto. Revisa la fecha actual y tu borrador antes de volver a guardar.'))}
    else{setLatest(null);setEditable(false);setUncertain(false);setError(outcome.fetchFailed?t('The schedule changed or the operation conflicts. Your draft is preserved; return to the receivable to load the latest date.','El calendario cambió o la operación está en conflicto. Se conserva tu borrador; vuelve a la cuenta por cobrar para cargar la fecha actual.'):t('The schedule changed or the operation conflicts. Your draft is preserved, but the latest date is unavailable.','El calendario cambió o la operación está en conflicto. Se conserva tu borrador, pero la fecha actual no está disponible.'))}
    return
   }
   if(outcome.kind==='uncertain'){setUncertain(true);setEditable(true);setError(t('The result is unknown. Retry the same save to avoid duplicates.','Se desconoce el resultado. Reintenta el mismo guardado para evitar duplicados.'));return}
   setUncertain(false)
   if(outcome.kind==='denied'){setEditable(false);setError(t('You cannot update this collection schedule. Your draft is preserved.','No puedes actualizar este calendario de cobro. Se conserva tu borrador.'));return}
   setEditable(true);setCurrentKey(crypto.randomUUID())
   setError(outcome.kind==='invalid'?t('Enter a valid expected collection date.','Introduce una fecha prevista de cobro válida.'):t('The date could not be saved. Your draft is preserved.','No se pudo guardar la fecha. Se conserva tu borrador.'))
  }catch{setUncertain(true);setError(t('The result is unknown. Retry the same save to avoid duplicates.','Se desconoce el resultado. Reintenta el mismo guardado para evitar duplicados.'))}finally{setBusy(false)}
 }
 if(collection.canUpdate&&csrf)return <div className="space-y-3">
  {error?<p ref={errorRef} tabIndex={-1} id="collection-error" role="alert" className="outline-none">{error}</p>:null}
  {latest!==null?<p id="collection-latest">{t('Latest expected date','Última fecha prevista')}: {latest||t('Not set','Sin fecha')}</p>:null}
  {uncertain?<form className="grid gap-4" noValidate onSubmit={(event)=>void submit(event)}>
   <input type="hidden" name="collectionAction" value="update"/>
   <input type="hidden" name="operationKey" value={currentKey}/>
   <input type="hidden" name="revision" value={revision}/>
   <input type="hidden" name="expectedOn" value={expectedOn}/>
   <p id="collection-draft">{t('Your proposed date','Tu fecha propuesta')}: {expectedOn}</p>
   <button className={buttonVariants()} type="submit" disabled={busy} autoFocus aria-describedby="collection-error collection-draft">{t('Retry save','Reintentar guardado')}</button>
  </form>:!editable?<div className="grid gap-4"><input type="hidden" name="expectedOn" value={expectedOn}/><p id="collection-draft">{t('Your proposed date','Tu fecha propuesta')}: {expectedOn}</p></div>:<form className="space-y-4" noValidate onSubmit={(event)=>void submit(event)}>
   <input type="hidden" name="collectionAction" value="update"/>
   <input type="hidden" name="operationKey" value={currentKey}/>
   <input type="hidden" name="revision" value={revision}/>
   <div><label htmlFor="expectedOn" className="block font-medium">{t('Expected collection date','Fecha prevista de cobro')}</label><Input ref={inputRef} id="expectedOn" name="expectedOn" type="date" value={expectedOn} onChange={event=>setExpectedOn(event.target.value)} required aria-describedby={[error?'collection-error':null,latest!==null?'collection-latest':null].filter(Boolean).join(' ')||undefined}/></div>
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Save expected date','Guardar fecha prevista')}</button>
  </form>}
  {error?<p><a id="collection-return" href={detail}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a></p>:null}
 </div>
 return null
}

function ResolveDateForm({ workspaceId, receivableId, revision, csrf, locale, detail }: { workspaceId: number; receivableId: string; revision: number; csrf: string; locale: string; detail: string }) {
 const t=(en:string,es:string)=>locale==='es'?es:en
 const router=useRouter();const navigate=useNavigate()
 const [correctionOn,setCorrectionOn]=useState('')
 const [reason,setReason]=useState('')
 const [error,setError]=useState<string|null>(null)
 const [uncertain,setUncertain]=useState(false)
 const [busy,setBusy]=useState(false)
 const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 async function submit(event:FormEvent<HTMLFormElement>){
  event.preventDefault()
  if(busy)return
  setError(null);setBusy(true)
  try{
   const outcome=await resolveReceivableCorrectionDate({data:{workspaceId,id:receivableId,csrf,revision,correctionOn,reason}})
   if(outcome.status>=200&&outcome.status<300){await router.invalidate();void navigate({href:appendSaved(detail,'1')});return}
   if(outcome.status>=500){setUncertain(true);setError(t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'));return}
   setUncertain(false)
   setError(outcome.status===409?t('This receivable changed. Review the current record before retrying.','La cuenta por cobrar cambió. Revisa el registro actual antes de reintentar.'):outcome.status===403?t('You do not have permission to save this receivable.','No tienes permiso para guardar esta cuenta por cobrar.'):outcome.status===422?t('Check the client, engagement, amount, currency and dates.','Revisa el cliente, la gestión, el importe, la moneda y las fechas.'):t('The receivable could not be saved. Keep your draft and try again.','No se pudo guardar la cuenta por cobrar. Conserva el borrador e inténtalo de nuevo.'))
  }catch{setUncertain(true);setError(t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'))}finally{setBusy(false)}
 }
 return <form className="space-y-2" noValidate onSubmit={(event)=>void submit(event)}>
  {error?<p ref={errorRef} tabIndex={-1} id="receivable-error" role="alert" className="outline-none">{error}</p>:null}
  {uncertain?<><input type="hidden" name="correctionOn" value={correctionOn}/><input type="hidden" name="reason" value={reason}/><dl><dt>{t('Verified correction date','Fecha de corrección verificada')}</dt><dd>{correctionOn}</dd><dt>{t('Resolution reason','Motivo de resolución')}</dt><dd>{reason}</dd></dl><button className={buttonVariants()} type="submit" disabled={busy}>{t('Retry save','Reintentar guardado')}</button></>:<><label>{t('Verified correction date','Fecha de corrección verificada')} <Input name="correctionOn" type="date" value={correctionOn} onChange={event=>setCorrectionOn(event.target.value)} required/></label><label>{t('Resolution reason','Motivo de resolución')} <Input name="reason" value={reason} onChange={event=>setReason(event.target.value)} required/></label><button className={buttonVariants()} type="submit" disabled={busy}>{t('Resolve date','Resolver fecha')}</button></>}
 </form>
}

function ReceivableCorrectionSection({ workspaceId, receivable, canCancel, statuses, csrf, operationKey, locale, detail }: { workspaceId: number; receivable: Receivable; canCancel: boolean; statuses: Record<string,string>; csrf: string; operationKey: string; locale: string; detail: string }) {
 const t=(en:string,es:string)=>locale==='es'?es:en
 const router=useRouter();const navigate=useNavigate()
 const [draft,setDraft]=useState<ReceivableDraft>({clientId:'',engagementId:'',amount:receivable.amount.replace(/^\S+\s+/,''),currency:receivable.currency,issueOn:receivable.issueOn,dueOn:receivable.dueOn,correctionOn:'',reason:'',cancel:false,revision:String(receivable.revision),operationKey})
 const [stage,setStage]=useState<'edit'|'review'|'uncertain'>('edit')
 const [current,setCurrent]=useState<Receivable|null>(null)
 const [error,setError]=useState<string|null>(null)
 const [busy,setBusy]=useState(false)
 const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 const reviewRef=useRef<HTMLHeadingElement>(null)
 useEffect(()=>{
  if(stage!=='review')return
  reviewRef.current?.focus({preventScroll:true})
  reviewRef.current?.scrollIntoView({block:'center'})
 },[stage])
 const labels:Record<string,string>={amount:t('Amount','Importe'),currency:t('Currency','Moneda'),issueOn:t('Issue date','Fecha de emisión'),dueOn:t('Due date','Vencimiento'),correctionOn:t('Correction effective date','Fecha efectiva de corrección'),reason:t('Reason','Motivo'),cancel:t('Cancel receivable','Cancelar cuenta por cobrar')}
 function setField<K extends keyof ReceivableDraft>(key:K,value:ReceivableDraft[K]){setDraft(currentDraft=>({...currentDraft,[key]:value}))}
 async function runPreview(event:FormEvent<HTMLFormElement>){
  event.preventDefault()
  if(busy)return
  setError(null);setBusy(true)
  try{
   const outcome=await previewReceivableCorrection({data:{workspaceId,id:receivable.id,csrf,revision:String(receivable.revision)}})
   if(outcome.kind==='ok'){setCurrent(outcome.current);setStage('review');return}
   if(outcome.kind==='stale'){setError(t('This receivable changed. Keep your draft and review the current values before retrying.','La cuenta por cobrar cambió. Conserva el borrador y revisa los valores actuales antes de reintentar.'));return}
   setError(t('The current receivable is unavailable. Keep your draft and try again.','La cuenta por cobrar actual no está disponible. Conserva el borrador e inténtalo de nuevo.'))
  }catch{setError(t('The current receivable is unavailable. Keep your draft and try again.','La cuenta por cobrar actual no está disponible. Conserva el borrador e inténtalo de nuevo.'))}finally{setBusy(false)}
 }
 async function runSubmit(){
  if(busy)return
  setError(null);setBusy(true)
  try{
   const outcome=await submitReceivableCorrection({data:{workspaceId,id:receivable.id,csrf,draft}})
   if(outcome.status>=200&&outcome.status<300){await router.invalidate();void navigate({href:appendSaved(detail,'1')});return}
   if(outcome.status>=500){setError(t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'));setStage('uncertain');return}
   setStage('edit')
   setError(outcome.status===409?t('This receivable changed. Review the current record before retrying.','La cuenta por cobrar cambió. Revisa el registro actual antes de reintentar.'):outcome.status===403?t('You do not have permission to save this receivable.','No tienes permiso para guardar esta cuenta por cobrar.'):outcome.status===422?t('Check the client, engagement, amount, currency and dates.','Revisa el cliente, la gestión, el importe, la moneda y las fechas.'):t('The receivable could not be saved. Keep your draft and try again.','No se pudo guardar la cuenta por cobrar. Conserva el borrador e inténtalo de nuevo.'))
  }catch{setError(t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'));setStage('uncertain')}finally{setBusy(false)}
 }
 const fields=['amount','currency','issueOn','dueOn','correctionOn','reason','cancel'].filter(key=>key!=='cancel'||canCancel)
 if(stage==='review'&&current){
  return <section className="space-y-3"><h2>{t('Correct receivable','Corregir cuenta por cobrar')}</h2>
   {error?<p ref={errorRef} tabIndex={-1} id="receivable-error" role="alert" className="outline-none">{error}</p>:null}
   <h3 ref={reviewRef} tabIndex={-1} className="text-lg font-semibold">{draft.cancel?t('Review cancellation','Revisar cancelación'):t('Review correction','Revisar corrección')}</h3>
   <div className="grid gap-3 md:grid-cols-2">
    <div className="space-y-2 rounded-lg border p-3">
     <h4 className="font-semibold">{t('Current receivable','Cuenta por cobrar actual')}</h4>
     <dl className={facts}><div><dt>{labels.amount}</dt><dd>{current.amount}</dd></div><div><dt>{labels.issueOn}</dt><dd>{current.issueOn}</dd></div><div><dt>{labels.dueOn}</dt><dd>{current.dueOn||t('No due date','Sin vencimiento')}</dd></div><div><dt>{t('Status','Estado')}</dt><dd>{statuses[current.status]??current.status}</dd></div></dl>
    </div>
    <div className="space-y-2 rounded-lg border border-primary p-3">
     <h4 className="font-semibold">{draft.cancel?t('Proposed cancellation','Cancelación propuesta'):t('Proposed correction','Corrección propuesta')}</h4>
     <dl className={facts}>{fields.map(key=><div key={key} className={key==='amount'||key==='reason'?'col-span-full':undefined}><dt>{labels[key]}</dt><dd>{key==='cancel'?(draft.cancel?t('Yes','Sí'):t('No','No')):(draft[key as keyof ReceivableDraft] as string||'—')}</dd></div>)}</dl>
    </div>
   </div>
   <p>{t('This change preserves the prior revision.','Este cambio conserva la revisión anterior.')}</p>
   {error?<p ref={errorRef} tabIndex={-1} id="receivable-error" role="alert" className="outline-none">{error}</p>:null}
   <form className="flex flex-wrap items-start gap-2" noValidate onSubmit={(event)=>{event.preventDefault();void runSubmit()}}>
    <input type="hidden" name="operationKey" value={operationKey}/>
    <input type="hidden" name="revision" value={receivable.revision}/>
    <input type="hidden" name="review" value="1"/>
    <input type="hidden" name="amount" value={draft.amount}/>
    <input type="hidden" name="currency" value={draft.currency}/>
    <input type="hidden" name="issueOn" value={draft.issueOn}/>
    <input type="hidden" name="dueOn" value={draft.dueOn}/>
    <input type="hidden" name="correctionOn" value={draft.correctionOn??''}/>
    <input type="hidden" name="reason" value={draft.reason}/>
    <input type="hidden" name="cancel" value={draft.cancel?'1':''}/>
    <button className={buttonVariants()} type="submit" disabled={busy}>{draft.cancel?t('Confirm cancellation','Confirmar cancelación'):t('Confirm correction','Confirmar corrección')}</button>
    <a href={detail} onClick={(event)=>{event.preventDefault();setError(null);setStage('edit')}}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a>
   </form>
  </section>
 }
 if(stage==='uncertain')return <section className="space-y-3"><h2>{t('Correct receivable','Corregir cuenta por cobrar')}</h2>
  {error?<p ref={errorRef} tabIndex={-1} id="receivable-error" role="alert" className="outline-none">{error}</p>:null}
  <dl>{fields.map(key=><div key={key}><dt>{labels[key]}</dt><dd>{key==='cancel'?(draft.cancel?t('Yes','Sí'):t('No','No')):(draft[key as keyof ReceivableDraft] as string||'—')}</dd></div>)}</dl>
  <form className="flex flex-wrap gap-2" noValidate onSubmit={(event)=>{event.preventDefault();void runSubmit()}}>
   <input type="hidden" name="operationKey" value={operationKey}/>
   <input type="hidden" name="revision" value={receivable.revision}/>
   <input type="hidden" name="review" value="1"/>
   <input type="hidden" name="amount" value={draft.amount}/>
   <input type="hidden" name="currency" value={draft.currency}/>
   <input type="hidden" name="issueOn" value={draft.issueOn}/>
   <input type="hidden" name="dueOn" value={draft.dueOn}/>
   <input type="hidden" name="correctionOn" value={draft.correctionOn??''}/>
   <input type="hidden" name="reason" value={draft.reason}/>
   <input type="hidden" name="cancel" value={draft.cancel?'1':''}/>
   <button className={buttonVariants()} type="submit" disabled={busy}>{t('Retry save','Reintentar guardado')}</button>
  </form>
 </section>
 return <section className="space-y-3"><h2>{t('Correct receivable','Corregir cuenta por cobrar')}</h2><p>{t('Review the proposed change before confirming it. A correction keeps the previous revision.','Revisa el cambio propuesto antes de confirmarlo. La corrección conserva la revisión anterior.')}</p>
  {error?<p ref={errorRef} tabIndex={-1} id="receivable-error" role="alert" className="outline-none">{error}</p>:null}
  <form className="space-y-4" noValidate onSubmit={(event)=>void runPreview(event)}>
   <input type="hidden" name="operationKey" value={operationKey}/>
   <input type="hidden" name="revision" value={receivable.revision}/>
   <input type="hidden" name="review" value="1"/>
   <input type="hidden" name="asOf" value=""/>
   <input type="hidden" name="page" value="1"/>
   {canCancel?<fieldset className="grid gap-2">
    <legend>{t('Action','Acción')}</legend>
    <label><input type="radio" name="action" checked={!draft.cancel} onChange={()=>setField('cancel',false)}/> {t('Correct amount or date','Corregir importe o fecha')}</label>
    <label><input type="radio" name="action" checked={!!draft.cancel} onChange={()=>setDraft({...draft,cancel:true,amount:receivable.amount.replace(/^\S+\s+/,''),currency:receivable.currency,issueOn:receivable.issueOn,dueOn:receivable.dueOn})}/> {t('Cancel receivable','Cancelar cuenta por cobrar')}</label>
    <p>{t('Applied payments are preserved. You cannot cancel with payments applied or reduce the amount below them.','Se conservan los abonos. Si hay abonos aplicados, no puedes cancelar ni reducir el importe por debajo de lo abonado.')}</p>
   </fieldset>:<p>{t('The amount cannot be lower than the applied payments.','El importe no puede ser inferior a los abonos aplicados.')}</p>}
   {!draft.cancel&&<>
   <div><label htmlFor="amount">{t('Corrected amount','Importe corregido')}</label><Input id="amount" name="amount" value={draft.amount} onChange={event=>setField('amount',event.target.value)} inputMode="decimal" required/></div>
   <div><label htmlFor="currency">{t('Currency','Moneda')}</label><Input id="currency" name="currency" value={draft.currency} onChange={event=>setField('currency',event.target.value)} required/></div>
   <div><label htmlFor="issue">{t('Issue date','Fecha de emisión')}</label><Input id="issue" name="issueOn" type="date" value={draft.issueOn} onChange={event=>setField('issueOn',event.target.value)} required/></div>
   <div><label htmlFor="due">{t('Due date','Vencimiento')}</label><Input id="due" name="dueOn" type="date" value={draft.dueOn} onChange={event=>setField('dueOn',event.target.value)}/></div></>}
   <div><label htmlFor="correctionOn">{t('Correction effective date','Fecha efectiva de corrección')}</label><Input id="correctionOn" name="correctionOn" type="date" value={draft.correctionOn??''} onChange={event=>setField('correctionOn',event.target.value)} required/></div>
   <div><label htmlFor="reason">{t('Reason for correction','Motivo de la corrección')}</label><Input id="reason" name="reason" value={draft.reason} onChange={event=>setField('reason',event.target.value)} required/></div>
   <button className={buttonVariants()} type="submit" disabled={busy}>{draft.cancel?t('Review cancellation','Revisar cancelación'):t('Review correction','Revisar corrección')}</button>
  </form>
 </section>
}

const facts="grid grid-cols-2 gap-3 text-sm tabular-nums [&_dt]:text-muted-foreground [&_dd]:font-medium"

function Page(){
 const result=Route.useLoaderData();const {workspaceId,receivableId}=Route.useParams();const search=Route.useSearch();const locale=useLocale();const t=(en:string,es:string)=>locale==='es'?es:en
 const base=`/workspaces/${encodeURIComponent(workspaceId)}`;const params=new URLSearchParams();for(const key of ['asOf','clientId','engagementId','status','page'] as const){const value=search[key];if(value)params.set(key,String(value))};const back=`${base}/finance/receivables${params.toString()?`?${params}`:''}`
 const detailPath=`${base}/finance/receivables/${encodeURIComponent(receivableId)}`;const detailParams=new URLSearchParams(params);if(search.clientList)detailParams.set('clientList',search.clientList);if(search.positionAsOf)detailParams.set('positionAsOf',search.positionAsOf);if(search.collectionAfter)detailParams.set('collectionAfter',JSON.stringify(search.collectionAfter));const detail=`${detailPath}${detailParams.size?`?${detailParams}`:''}`
 const clientQuery=search.clientList?`?${new URLSearchParams({list:search.clientList})}`:''
 const receiptLink=(mode:string,accountId='',accountPage=1)=>{const q=new URLSearchParams(detailParams);q.set('receipt',mode);if(accountId)q.set('accountId',accountId);if(accountPage>1)q.set('accountPage',String(accountPage));return `${detailPath}?${q}`}
 const providerLink=(mode:string,accountId='',accountPage=1)=>{const q=new URLSearchParams(detailParams);q.set('provider',mode);if(accountId)q.set('accountId',accountId);if(accountPage>1)q.set('accountPage',String(accountPage));return `${detailPath}?${q}`}
 if(result.status!=='ok')return <div><h1>{t('Receivable unavailable','Cuenta por cobrar no disponible')}</h1><p>{t('You cannot view this receivable, or it does not exist.','No puedes ver esta cuenta por cobrar o no existe.')}</p><a href={back}>{t('Back to receivables','Volver a cuentas por cobrar')}</a><ClosingReturn workspaceId={workspaceId} search={search} locale={locale}/></div>
 const {receivable:v,history,canUpdate}=result.data
 if(search.provider==='accounts'){
  const accounts=result.accounts?.accounts.filter(a=>a.currency===v.currency)??[]
  return <div className="space-y-4"><a href={detail}>{t('Cancel','Cancelar')}</a><h1>{t('Select a bank account','Selecciona una cuenta bancaria')}</h1><p>{t('Choose an account in','Elige una cuenta en')} {v.currency}.</p>{!result.accounts?<p role="alert">{t('Accounts are unavailable.','Las cuentas no están disponibles.')}</p>:accounts.length===0?<p>{t('No eligible accounts on this page.','No hay cuentas elegibles en esta página.')}</p>:<ul>{accounts.map(a=><li key={a.id}><a href={providerLink('settle',a.id)}>{a.name} ({a.currency})</a></li>)}</ul>}<nav aria-label={t('Account pages','Páginas de cuentas')}>{(search.accountPage??1)>1&&<a href={providerLink('accounts','',(search.accountPage??1)-1)}>{t('Previous','Anterior')}</a>} {result.accounts?.hasNext&&<a href={providerLink('accounts','',(search.accountPage??1)+1)}>{t('Next','Siguiente')}</a>}</nav></div>
 }
 if(search.provider==='identify'||search.provider==='settle')return <div className="space-y-4"><h1>{search.provider==='identify'?t('Identify collection','Identificar cobro'):t('Settle collections','Liquidar cobros')}</h1><ProviderCollectionsSection history={result.providerHistory} pending={result.providerPending} categories={result.providerCategories} canReadStripe={result.canReadStripe} csrf={result.csrf} operationKey={result.operationKey} locale={locale} currency={v.currency} workspaceId={workspaceId} receivableId={receivableId} saved={search.saved} mode={search.provider} account={result.receipts?.account} identifyHref={providerLink('identify')} settleHref={providerLink('accounts')} returnHref={detail} positionAsOf={search.positionAsOf}/></div>
 if(search.receipt&&result.receipts?.reconciliationRequired)return <div><h1>{t('Receipt unavailable','Recibo no disponible')}</h1><p role="status">{t('Reconciliation is required before receipts can be recorded or corrected.','Se requiere conciliación antes de registrar o corregir recibos.')}</p><a href={detail}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a></div>
 if(search.receipt==='select'){
  const accounts=result.accounts?.accounts.filter(a=>a.currency===v.currency)??[]
  return <div className="space-y-4"><a href={detail}>{t('Cancel','Cancelar')}</a><h1>{t('Select a cash account','Selecciona una cuenta de efectivo')}</h1><p>{t('Choose an account in','Elige una cuenta en')} {v.currency}.</p>{!result.accounts?<p role="alert">{t('Accounts are unavailable.','Las cuentas no están disponibles.')}</p>:accounts.length===0?<p>{t('No eligible accounts on this page.','No hay cuentas elegibles en esta página.')}</p>:<ul>{accounts.map(a=><li key={a.id}><a href={receiptLink('record',a.id)}>{a.name} ({a.currency})</a></li>)}</ul>}<nav aria-label={t('Account pages','Páginas de cuentas')}>{(search.accountPage??1)>1&&<a href={receiptLink('select','',(search.accountPage??1)-1)}>{t('Previous','Anterior')}</a>} {result.accounts?.hasNext&&<a href={receiptLink('select','',(search.accountPage??1)+1)}>{t('Next','Siguiente')}</a>}</nav></div>
 }
 if(search.receipt==='record'){
  const receipt=result.receipts;const account=receipt?.account
  if(!receipt?.canRecord||!account||account.archived||account.currency!==v.currency||!result.csrf||!result.methods)return <div><h1>{t('Receipt unavailable','Recibo no disponible')}</h1><p>{t('The account or payment methods are unavailable.','La cuenta o los métodos de pago no están disponibles.')}</p><a href={detail}>{t('Return to receivable','Volver a la cuenta por cobrar')}</a></div>
  return <div className="max-w-xl space-y-4 [overflow-wrap:anywhere] [&_dt]:text-muted-foreground [&_dd]:font-medium"><a href={detail}>{t('Cancel','Cancelar')}</a><h1 className="text-2xl font-bold">{t('Record receipt','Registrar recibo')}</h1>
    <dl className={facts+' rounded-lg border p-3'}>
     <div className="col-span-full"><dt>{t('Outstanding','Pendiente')}</dt><dd className="text-xl">{receipt.outstanding}</dd></div>
     <div><dt>{t('Client','Cliente')}</dt><dd>{receivableClientLabel(v, locale === 'es')}</dd></div>
     <div><dt>{t('Account','Cuenta')}</dt><dd>{account.name} ({account.currency})</dd></div>
    </dl>
    <ReceiptRecordForm workspaceId={Number(workspaceId)} receivableId={receivableId} csrf={result.csrf} operationKey={result.operationKey} locale={locale} draftAccountId={account.id} account={{id:account.id,name:account.name,currency:account.currency}} methods={result.methods} detail={detail}/></div>
 }
 const status:Record<string,string>={open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),partial:t('Partially paid','Pago parcial'),paid:t('Paid','Pagada'),canceled:t('Canceled','Cancelada'),unknown:t('Unknown — reconciliation required','Desconocido — requiere conciliación')}
 const canCancel=['open','due','overdue'].includes(v.status)
 return <div className="space-y-4 [overflow-wrap:anywhere] [&_h2]:text-lg [&_h2]:font-semibold [&_:focus]:scroll-my-52"><a className="underline underline-offset-4" href={back}>{t('Back to receivables','Volver a cuentas por cobrar')}</a><ClosingReturn workspaceId={workspaceId} search={search} locale={locale}/>{search.positionAsOf&&<a href={`${base}/finance/position?${new URLSearchParams({asOf:search.positionAsOf})}`}>{t('Back to financial position','Volver a la situación financiera')}</a>}<h1 className="text-2xl font-bold">{t('Receivable','Cuenta por cobrar')}</h1>{search.saved==='1'&&<p role="status">{t('Receivable saved.','Cuenta por cobrar guardada.')}</p>}{search.saved==='receipt'&&<p role="status">{t('Receipt recorded.','Recibo registrado.')}</p>}{search.saved==='receipt-corrected'&&<p role="status">{t('Receipt corrected.','Recibo corregido.')}</p>}
 <dl className={facts+' sm:grid-cols-4'}>
  <div className="col-span-full"><dt>{t('Outstanding','Pendiente')}</dt><dd className="text-2xl">{v.outstanding||t('Unavailable','No disponible')}</dd></div>
  <div><dt>{t('Amount','Importe')}</dt><dd>{v.amount}</dd></div>
  <div><dt>{t('Status','Estado')}</dt><dd>{status[v.status]??v.status}</dd></div>
  <div><dt>{t('Issue date','Fecha de emisión')}</dt><dd>{v.issueOn}</dd></div>
  <div><dt>{t('Due date','Vencimiento')}</dt><dd>{v.dueOn||t('No due date','Sin vencimiento')}</dd></div>
  <div><dt>{t('Client','Cliente')}</dt><dd><a href={`${base}/clients/${v.clientId}${clientQuery}`} className="underline">{receivableClientLabel(v, locale === 'es')}</a></dd></div>
  <div><dt>{t('As of','A fecha de')}</dt><dd>{v.asOf}</dd></div>
  {v.engagementId&&<div><dt>{t('Engagement','Gestión')}</dt><dd><a href={`${base}/engagements/${v.engagementId}`}>{v.engagementId}</a></dd></div>}
 </dl>
 {canUpdate&&result.csrf&&(canCancel||v.status==='partial'||v.status==='paid')&&<details className="space-y-3">
  <summary className="min-h-11 cursor-pointer py-2 font-medium">{canCancel?t('Correct or cancel receivable','Corregir o cancelar cuenta por cobrar'):t('Correct receivable','Corregir cuenta por cobrar')}</summary>
  <ReceivableCorrectionSection workspaceId={Number(workspaceId)} receivable={v} canCancel={canCancel} statuses={status} csrf={result.csrf} operationKey={result.operationKey} locale={locale} detail={detail}/>
 </details>}
 <ReceiptSection data={result.receipts} csrf={result.csrf} operationKey={result.operationKey} locale={locale} recordHref={receiptLink('select')} workspaceId={workspaceId} receivableId={receivableId} detail={detail} positionAsOf={search.positionAsOf}/>
 <section className="space-y-4 border-t pt-4"><h2>{t('Expected collection','Cobro previsto')}</h2><p>{t('This date is informational only. It does not record a receipt, settle the receivable, initiate a charge, change balances or reschedule reminders.','Esta fecha es solo informativa. No registra un recibo, liquida la cuenta, realiza un cargo, cambia los saldos ni modifica los recordatorios.')}</p>
 {!result.collection?<p role="alert">{t('Collection schedule is unavailable.','El calendario de cobro no está disponible.')}</p>:<><p>{t('Expected collection date','Fecha prevista de cobro')}: {result.collection.expectedOn||t('Not set','Sin fecha')}</p>
 {search.saved==='collection'&&<p role="status">{t('Expected collection date saved.','Fecha prevista de cobro guardada.')}</p>}
 <h3>{t('Schedule history','Historial del calendario')}</h3>{result.collection.history.length===0?<p>{t('No schedule changes.','Sin cambios en el calendario.')}</p>:<ul>{result.collection.history.map(entry=><li key={entry.revision}>{t('Revision','Revisión')} {entry.revision}: {entry.expectedOn} · {entry.createdAt}</li>)}</ul>}
 {result.collection.canUpdate&&result.csrf&&<CollectionScheduleForm collection={result.collection} workspaceId={Number(workspaceId)} receivableId={receivableId} csrf={result.csrf} operationKey={result.operationKey} locale={locale} detail={detail}/>}</>}</section>
 <ProviderCollectionsSection history={result.providerHistory} pending={result.providerPending} categories={result.providerCategories} canReadStripe={result.canReadStripe} csrf={result.csrf} operationKey={result.operationKey} locale={locale} currency={v.currency} workspaceId={workspaceId} receivableId={receivableId} saved={search.saved} identifyHref={providerLink('identify')} settleHref={providerLink('accounts')} returnHref={detail} positionAsOf={search.positionAsOf}/>
 {result.providerHistory?.nextCursor&&<a href={`${detailPath}?${new URLSearchParams({...Object.fromEntries(detailParams),collectionAfter:JSON.stringify(result.providerHistory.nextCursor)})}`}>{t('More collection history','Más historial de cobros')}</a>}
 {search.collectionAfter&&<a href={`${detailPath}?${new URLSearchParams([...detailParams].filter(([key])=>key!=='collectionAfter'))}`}>{t('First collection history page','Primera página del historial de cobros')}</a>}
 {result.providerHistory?.collections.filter(c=>c.provider==='stripe').map(c=><p key={c.id}><a href={`${detailPath}?${new URLSearchParams({...Object.fromEntries(detailParams),...(search.collectionAfter?{collectionAfter:JSON.stringify(search.collectionAfter)}:{}),reviewId:JSON.stringify(c.id)})}`}>{t('View provider review','Ver revisión del proveedor')} · {c.providerReference}</a></p>)}
 {search.reviewId&&<section><h3>{t('Provider review','Revisión del proveedor')}</h3>{!result.providerReview?<p role="alert">{t('Review unavailable or not authorized.','Revisión no disponible o no autorizada.')}</p>:result.providerReview.status==='matched'?<p>{t('Provider status','Estado del proveedor')}: {result.providerReview.providerStatus}; {t('Review status','Estado de revisión')}: {result.providerReview.reconciliationStatus}</p>:result.providerReview.status==='unmatched'?<p>{t('No matching provider review.','No hay una revisión coincidente del proveedor.')}</p>:<p>{t('No provider review applies.','No corresponde una revisión de proveedor.')}</p>}</section>}
 <FinanceEvidence workspaceId={workspaceId} locale={locale}/>
 <ReceivableReminderSection workspaceId={workspaceId} receivableId={receivableId} reminder={result.data.reminder} csrf={result.csrf ?? undefined} locale={locale}/>
 <section className="space-y-3 border-t pt-4">
  <h2>{t('History','Historial')}</h2>
  {history.length===0?<p>{t('No changes.','Sin cambios.')}</p>:<ul className="divide-y">{history.map(h=><li className="space-y-3 py-3" key={h.revision}>
   <h3 className="font-semibold">{t('Revision','Revisión')} {h.revision}{h.canceled&&<> · {t('Canceled','Cancelada')}</>}</h3>
   <dl className={facts+' sm:grid-cols-4'}>
    <div className="col-span-full"><dt>{t('Amount','Importe')}</dt><dd className="text-lg">{h.amount||`${h.currency} ${h.amountMinor} ${t('minor units','unidades menores')}`}</dd></div>
    <div><dt>{t('Issue date','Fecha de emisión')}</dt><dd>{h.issueOn}</dd></div>
    <div><dt>{t('Due date','Vencimiento')}</dt><dd>{h.dueOn||t('No due date','Sin vencimiento')}</dd></div>
    {h.revision>1&&<div className="col-span-full"><dt>{h.correctionOn?t('Confirmed date','Fecha confirmada'):t('Date to verify','Fecha por verificar')}</dt><dd>{h.correctionOn??t('Unknown — resolution required','Desconocida — requiere resolución')}</dd></div>}
    <div className="col-span-full"><dt>{t('Reason','Motivo')}</dt><dd>{h.reason||'—'}</dd></div>
    <div className="col-span-full"><dt>{t('Recorded','Registrada')}</dt><dd><time dateTime={h.createdAt}>{h.createdAt.slice(0,10)}</time></dd></div>
   </dl>
   {h.revision>1&&!h.correctionOn&&canUpdate&&result.csrf&&<ResolveDateForm workspaceId={Number(workspaceId)} receivableId={receivableId} revision={h.revision} csrf={result.csrf} locale={locale} detail={detail}/>}
   <div><details className="text-sm">
    <summary className="cursor-pointer py-3">{t('Audit details','Datos de auditoría')}</summary>
    <p>{h.amountMinor} {t('minor units','unidades menores')} {h.currency}</p>
    <p>{t('Recorded','Registrada')}: {h.createdAt}</p>
   </details></div>
  </li>)}</ul>}
 </section>
</div>
}

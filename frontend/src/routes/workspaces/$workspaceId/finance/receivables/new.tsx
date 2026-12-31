import { ReceivableClient } from '../../../../../components/ReceivableClient'
import { useLocale } from '../../../../../lib/locale'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { z } from 'zod'
import { createReceivable, loadReceivables } from '../../../../../server/finance-receivables'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { InternalLink as Link } from '../-internal-link'

const queryId = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
const schema=z.object({asOf:z.string().optional().catch(undefined),clientId:queryId,engagementId:queryId,age:queryId,status:z.string().optional().catch(undefined),page:z.coerce.number().int().min(1).max(10000).optional().catch(undefined)})
export const Route=createFileRoute('/workspaces/$workspaceId/finance/receivables/new')({validateSearch:schema,loader:async({params})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadReceivables({data:{workspaceId,asOf:'',page:1}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/receivables/new`});return result},component:Page})
function Page(){
 const pageLocale = useLocale()
 const result=Route.useLoaderData();const {workspaceId}=Route.useParams();const search=Route.useSearch()
 const base=`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables`;const params=new URLSearchParams();for(const [key,value] of Object.entries(search))if(value)params.set(key,String(value));const back=`${base}${params.toString()?`?${params}`:''}`
 const t=(en:string,es:string)=>pageLocale==='es'?es:en
 if(result.status!=='ok'||!result.data.canCreate||!result.csrf)return <div><h1>{t('Create receivable','Crear cuenta por cobrar')}</h1><p>{t('You do not have permission to create a receivable.','No tienes permiso para crear una cuenta por cobrar.')}</p><Link href={back}>{t('Back to receivables','Volver a cuentas por cobrar')}</Link></div>
 return <CreateReceivableForm key={workspaceId} canRead={result.data.canRead} workspaceId={Number(workspaceId)} locale={pageLocale} csrf={result.csrf} operationKey={result.operationKey} search={search} back={back} base={base} />
}
type Search = z.infer<typeof schema>
type Draft = { clientId:string; engagementId:string; amount:string; currency:string; issueOn:string; dueOn:string; reason:string }
function CreateReceivableForm({ canRead, workspaceId, locale, csrf, operationKey:initialKey, search, back, base }: { canRead:boolean; workspaceId:number; locale:string; csrf:string; operationKey:string; search:Search; back:string; base:string }) {
 const navigate=useNavigate()
 const t=(en:string,es:string)=>locale==='es'?es:en
 const [operationKey]=useState(initialKey)
 const [draft,setDraft]=useState<Draft>({clientId:search.clientId??'',engagementId:search.engagementId??'',amount:'',currency:'',issueOn:'',dueOn:'',reason:''})
 const [error,setError]=useState<string|null>(null)
 const [uncertain,setUncertain]=useState(false)
 const [attempted,setAttempted]=useState(false)
 const [busy,setBusy]=useState(false)
 const errorRef=useRef<HTMLParagraphElement>(null)
 useEffect(()=>{if(error)errorRef.current?.focus()},[error])
 function field(key:keyof Draft,value:string){setDraft(current=>({...current,[key]:value}))}
 async function submit(event:FormEvent<HTMLFormElement>){
  event.preventDefault()
  if(busy)return
  if(!draft.clientId){setError(t('Choose a client.','Elige un cliente.'));return}
  setError(null);setAttempted(true);setBusy(true)
  try{
   const outcome=await createReceivable({data:{workspaceId,csrf,draft:{...draft,correctionOn:'',cancel:false,revision:'',operationKey}}})
   if(outcome.status>=200&&outcome.status<300&&outcome.result?.id){
    const query=new URLSearchParams()
    if(search.asOf)query.set('asOf',search.asOf)
    if(search.page)query.set('page',String(search.page))
    if(search.clientId)query.set('clientId',search.clientId)
    if(search.engagementId)query.set('engagementId',search.engagementId)
    if(search.status)query.set('status',search.status)
    if(search.age)query.set('age',search.age)
    query.set('saved','1')
    void navigate({href:`${base}/${encodeURIComponent(outcome.result.id)}?${query}`})
    return
   }
   if(uncertain&&outcome.status===403){setError(t('You do not have permission to verify this save. Retry when access is restored.','No tienes permiso para verificar este guardado. Reintenta cuando recuperes el acceso.'));return}
   if(uncertain||outcome.status>=500||outcome.status<400){setUncertain(true);setError(t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'));return}
   setError(outcome.status===409?t('This receivable changed. Review the current record before retrying.','La cuenta por cobrar cambió. Revisa el registro actual antes de reintentar.'):outcome.status===403?t('You do not have permission to save this receivable.','No tienes permiso para guardar esta cuenta por cobrar.'):outcome.status===422?t('Check the client, engagement, amount, currency and dates.','Revisa el cliente, la gestión, el importe, la moneda y las fechas.'):t('The receivable could not be saved. Keep your draft and try again.','No se pudo guardar la cuenta por cobrar. Conserva el borrador e inténtalo de nuevo.'))
  }catch{setUncertain(true);setError(t('The result is unknown. Retry using the same form to avoid a duplicate.','Se desconoce el resultado. Reintenta con el mismo formulario para evitar duplicados.'))}finally{setBusy(false)}
 }
 return <div className="space-y-6 max-w-xl"><Link href={back}>{t('Back to receivables','Volver a cuentas por cobrar')}</Link><h1 className="text-2xl font-bold">{t('Create receivable','Crear cuenta por cobrar')}</h1><p>{t('Recording a receivable does not record a payment.','Registrar una cuenta por cobrar no registra un pago.')}</p>
 {error?<p ref={errorRef} tabIndex={-1} id="receivable-error" role="alert" className="outline-none">{error}</p>:null}
 {uncertain && canRead && !busy && <a className="inline-flex min-h-11 items-center underline" target="_blank" rel="noopener noreferrer"
  href={`${base}?${new URLSearchParams({clientId:draft.clientId,asOf:draft.issueOn})}`}>
  {t('Check this client’s receivables as of the issue date (new tab)','Ver las cuentas por cobrar del cliente a la fecha de emisión (otra pestaña)')}
 </a>}
 <form className="space-y-4" noValidate onSubmit={(event)=>void submit(event)}>
  <fieldset className="min-w-0 space-y-4" disabled={busy||uncertain}>
  <ReceivableClient workspaceId={workspaceId} locale={locale} clientId={draft.clientId} engagementId={draft.engagementId} change={(clientId,engagementId)=>setDraft({...draft,clientId,engagementId})}/>

  <div><label htmlFor="amount">{t('Agreed amount','Importe acordado')}</label><Input id="amount" name="amount" inputMode="decimal" value={draft.amount} onChange={event=>field('amount',event.target.value)} required /></div>
  <div><label htmlFor="currency">{t('Currency','Moneda')}</label><Input id="currency" name="currency" value={draft.currency} onChange={event=>field('currency',event.target.value)} required /></div>
  <div><label htmlFor="issue">{t('Issue date','Fecha de emisión')}</label><Input id="issue" name="issueOn" type="date" value={draft.issueOn} onChange={event=>field('issueOn',event.target.value)} required /></div>
  <div><label htmlFor="due">{t('Due date (optional)','Vencimiento (opcional)')}</label><Input id="due" name="dueOn" type="date" value={draft.dueOn} onChange={event=>field('dueOn',event.target.value)} /></div>
  <div><label htmlFor="reason">{t('Reason (required for a backdated issue date)','Motivo (obligatorio si la fecha de emisión es anterior a hoy)')}</label><Input id="reason" name="reason" value={draft.reason} onChange={event=>field('reason',event.target.value)} /></div>
  </fieldset>
  <button className={buttonVariants()} type="submit" disabled={busy||!draft.clientId}>{busy?t('Saving…','Guardando…'):uncertain?t('Retry save','Reintentar guardado'):attempted?t('Save receivable','Guardar cuenta por cobrar'):t('Create receivable','Crear cuenta por cobrar')}</button>
 </form>
 </div>
}

import { receivableClientLabel } from '../../../../../lib/receivable-client-label'
import { NATIVE_FIELD_CLASS } from '../../../../../lib/app-form'
import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { buttonVariants } from '../../../../../components/ui/button'
import { useQuery } from '@tanstack/react-query'
import { loadProviderCollectionsPage } from '../../../../../server/finance-provider-collections'
import { ReceivableClient } from '../../../../../components/ReceivableClient'
import { useEffect, useState } from 'react'
import { formatTime, useLocale, type Locale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadReceivables } from '../../../../../server/finance-receivables'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../server/list-views'
import { InternalLink as Link } from '../-internal-link'

const queryId = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
const schema = z.object({ asOf: z.string().optional().catch(undefined), clientId: queryId, engagementId: queryId, age:queryId,status: z.string().optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/finance/receivables/')({
 validateSearch: schema,
 loaderDeps: ({search}) => ({asOf:search.asOf ?? '',clientId:search.clientId,engagementId:search.engagementId,age:search.age,status:search.status,page:search.page ?? 1}),
 staleTime: 0,
 loader: async ({params,deps}) => {
  const workspaceId=Number(params.workspaceId)
  if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const, columns:null}
  const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/receivables`
  const [result, columnsResult] = await Promise.all([
   loadReceivables({data:{workspaceId,...deps}}),
   loadWorkspaceListColumns({data:{workspaceId,list:'finance.receivables'}}),
  ])
  if(result.status==='signed-out'||columnsResult.status==='signed-out')throwSignedOut({returnTo})
  if(result.status==='ok'&&columnsResult.status!=='ok')throw new Error('Unable to load column preferences')
  return {...result, columns: columnsResult.status === 'ok' ? columnsResult.columns : null}
 },
 component: Page,
})
function ProcessorExceptions({workspaceId,base,locale}:{workspaceId:number;base:string;locale:Locale}) {
 const t=(en:string,es:string)=>locale==='es'?es:en
 const [open,setOpen]=useState(false)
 const [after,setAfter]=useState('')
 const page=useQuery({
  queryKey:['processor-exceptions',workspaceId,after],
  queryFn:()=>loadProviderCollectionsPage({data:{workspaceId,after}}),
  enabled:open,
 })
 const data=page.data?.kind==='ok'?page.data.data:null
 const rows=data?.collections.filter(c=>c.reconciliationRequired)??[]
 return <details onToggle={event=>setOpen(event.currentTarget.open)}>
  <summary>{t('Unsettled processor exceptions','Cobros del procesador por revisar')}</summary>
  {open&&(page.isPending?<p role="status">{t('Loading…','Cargando…')}</p>:!data?<p role="alert">{t('Review unavailable or unauthorized.','Revisión no disponible o no autorizada.')}</p>:<>
   <p>{t('Compare the client, reference and evidence before identifying a collection.','Compara cliente, referencia y evidencia antes de identificar un cobro.')}</p>
   {!rows.length&&<p role="status">{t('No exceptions on this page.','Sin incidencias en esta página.')}</p>}
   <ul className="divide-y">{rows.map(c=><li key={c.id} className="py-3">
    <Link href={`${base}/${encodeURIComponent(c.receivableId)}?${new URLSearchParams({reviewId:JSON.stringify(c.id)})}`}>{c.clientName} · {c.providerReference} · {c.amount}</Link>
    <p>{c.provider} · {c.providerEnvironment} · {c.collectedOn} · {t('Reconciliation required','Requiere conciliación')}</p>
    {c.attestations?.map(a=><p key={a.id}>{a.evidenceReference} · <time dateTime={a.createdAt}>{formatTime(locale, a.createdAt)}</time></p>)}
   </li>)}</ul>
   {after&&<button type="button" onClick={()=>setAfter('')}>{t('First page','Primera página')}</button>}
   {data.nextCursor&&<button type="button" onClick={()=>setAfter(data.nextCursor)}>{t('Next page','Página siguiente')}</button>}
  </>)}
 </details>
}

function Page(){
 const pageLocale = useLocale()
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const search=Route.useSearch(); const base=`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables`; const query=new URLSearchParams(); for(const [key,value] of Object.entries(search)) if(value)query.set(key,String(value)); const suffix=query.toString()?`?${query}`:''
 const workspaceNumber = Number(workspaceId)
 const [columns, setColumns] = useState<ListColumnsState | null>(result.columns)
 useEffect(() => { setColumns(result.columns) }, [result.columns])
 const [scope,setScope]=useState({clientId:search.clientId??'',engagementId:search.engagementId??''})
 useEffect(() => setScope({clientId:search.clientId??'',engagementId:search.engagementId??''}), [workspaceId, search.clientId, search.engagementId])
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en
 if (result.status !== 'ok') return <div><h1>{t('Receivables','Cuentas por cobrar')}</h1><p>{t('You cannot view receivables in this workspace.','No puedes ver cuentas por cobrar en este espacio de trabajo.')}</p></div>
 const status=(s:string)=>({partial:t('Partial','Parcial'),paid:t('Paid','Pagada'),open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),canceled:t('Canceled','Cancelada'),unknown:t('Unknown — reconciliation required','Desconocido — requiere conciliación')}[s]??s); const items=result.data.receivables
 const columnOptions = [
  { key: 'client', label: t('Client', 'Cliente') },
  { key: 'amount', label: t('Outstanding / original', 'Pendiente / original') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'status', label: t('Status', 'Estado') },
  { key: 'asOf', label: t('As of', 'A fecha de') },
 ]
 const visibleColumns = visibleColumnPrefs(columnOptions, columns, columns?.fixed ?? ['client'])
 return <div className="space-y-4">
  <header className="flex flex-wrap items-center justify-between gap-3">
   <h1 className="text-2xl font-bold">{t('Receivables','Cuentas por cobrar')}</h1>
   {result.data.canCreate && <Link className={buttonVariants({ className: "h-auto min-h-11 text-center" })} href={`${base}/new${suffix}`}>{t('Create receivable','Crear cuenta por cobrar')}</Link>}
  </header>
  {result.data.canRead && <ProcessorExceptions workspaceId={workspaceNumber} base={base} locale={pageLocale}/>}
  {result.data.canRead && <form method="get" key={suffix} className="flex flex-wrap items-end gap-3 [&>label]:grid [&>label]:min-w-0 [&>label]:gap-1">
   <label>{t('As of','A fecha de')} <input className={NATIVE_FIELD_CLASS} type="date" name="asOf" defaultValue={search.asOf}/></label>
   <details className="min-w-0 max-w-full" open={!!(search.clientId||search.engagementId)}><summary className="min-h-11 cursor-pointer py-2 underline">{t('Filter by client','Filtrar por cliente')}</summary><ReceivableClient workspaceId={Number(workspaceId)} locale={pageLocale} {...scope} change={(clientId,engagementId)=>setScope({clientId,engagementId})}/></details>
   <label>{t('Days since issue','Antigüedad desde la emisión')} <select className={NATIVE_FIELD_CLASS} name="age" defaultValue={search.age??''}><option value="">{t('All','Todas')}</option>{[30,60,90].map(days=><option key={days} value={days}>{days}+ {t('days','días')}</option>)}</select></label>
   <label>{t('Status','Estado')} <select className={NATIVE_FIELD_CLASS} name="status" defaultValue={search.status ?? ''}><option value="">{t('All','Todos')}</option>{['open','due','overdue','partial','paid','canceled','unknown'].map(s=><option key={s} value={s}>{status(s)}</option>)}</select></label>
   <button className={buttonVariants({ variant: "outline" })} type="submit">{t('Apply filters','Aplicar filtros')}</button>
   {suffix && <Link className="py-3 underline" href={base}>{t('Clear filters','Quitar filtros')}</Link>}
  </form>}
  {!result.data.canRead?<p>{t('You can create receivables but cannot view them.','Puedes crear cuentas por cobrar, pero no verlas.')}</p>:items.length===0?<p>{!suffix ? t('No receivables yet.', 'Aún no hay cuentas por cobrar.') : t('No receivables match these filters.','No hay cuentas por cobrar con estos filtros.')}</p>:<>
  {columns && <div className="flex flex-wrap items-center gap-2">
   <ServerColumnSelector
    workspaceId={workspaceNumber}
    listKey="finance.receivables"
    csrf={result.csrf}
    columns={columns}
    options={columnOptions}
    fixedKeys={['client']}
    locale={result.data.locale === 'es' ? 'es' : 'en'}
    panelId="finance-receivables-columns"
    onColumnsChange={setColumns}
   />
  </div>}
  <ResponsiveTable name={t('Receivables','Cuentas por cobrar')} columns={visibleColumns}>
   {items.map(v=>{
   const cells = {
    client: <Link href={`${base}/${encodeURIComponent(v.id)}${suffix}`}>{receivableClientLabel(v, pageLocale === 'es')} · {v.issueOn}</Link>,
    amount: <div className="tabular-nums"><strong>{v.outstanding ?? t('Unavailable', 'No disponible')}</strong><div className="text-sm">Original {v.amount}</div></div>,
    dueOn: v.dueOn||t('No due date','Sin vencimiento'),
    status: status(v.status),
    asOf: v.asOf,
   }
   return <ResponsiveRow key={v.id} columns={visibleColumns} cells={cells} rowHeader="client" numeric={['amount']} />
  })}
  </ResponsiveTable>
 </>}{(result.data.page>1||result.data.hasNext)&&<nav aria-label={t('Receivable pages','Páginas de cuentas por cobrar')}>{result.data.page>1&&<Link href={`${base}?${new URLSearchParams({...Object.fromEntries(query),page:String(result.data.page-1)})}`}>{t('Previous','Anterior')}</Link>} <span>{t('Page','Página')} {result.data.page}</span> {result.data.hasNext&&<Link href={`${base}?${new URLSearchParams({...Object.fromEntries(query),page:String(result.data.page+1)})}`}>{t('Next','Siguiente')}</Link>}</nav>}</div>
}

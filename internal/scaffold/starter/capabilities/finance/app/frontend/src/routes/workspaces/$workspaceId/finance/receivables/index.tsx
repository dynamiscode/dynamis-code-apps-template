import { receivableClientLabel } from '../../../../../lib/receivable-client-label'
import { NATIVE_FIELD_CLASS } from '../../../../../lib/app-form'
import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { buttonVariants } from '../../../../../components/ui/button'
import { ReceivableClient } from '../../../../../components/ReceivableClient'
import { useState, useEffect } from 'react'
import { useLocale } from '../../../../../lib/locale'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadReceivables } from '../../../../../server/finance-receivables'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

const queryId = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
const schema = z.object({ asOf: z.string().optional().catch(undefined), clientId: queryId, engagementId: queryId, status: z.string().optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/finance/receivables/')({
 validateSearch: schema,
 loaderDeps: ({search}) => ({asOf:search.asOf ?? '',clientId:search.clientId,engagementId:search.engagementId,status:search.status,page:search.page ?? 1}),
 staleTime: 0,
 loader: async ({params,deps}) => { const workspaceId=Number(params.workspaceId); if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const}; const result=await loadReceivables({data:{workspaceId,...deps}}); if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/receivables`}); return result },
 component: Page,
})
function Page(){
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const search=Route.useSearch(); const base=`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables`; const query=new URLSearchParams(); for(const [key,value] of Object.entries(search)) if(value)query.set(key,String(value)); const suffix=query.toString()?`?${query}`:''
 const pageLocale = useLocale()
 const [scope,setScope]=useState({clientId:search.clientId??'',engagementId:search.engagementId??''})
 useEffect(() => setScope({clientId:search.clientId??'',engagementId:search.engagementId??''}), [workspaceId, search.clientId, search.engagementId])
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en
 if (result.status !== 'ok') return <div><h1>{t('Receivables','Cuentas por cobrar')}</h1><p>{t('You cannot view receivables in this workspace.','No puedes ver cuentas por cobrar en este espacio de trabajo.')}</p></div>
 const status=(s:string)=>({partial:t('Partial','Parcial'),paid:t('Paid','Pagada'),open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),canceled:t('Canceled','Cancelada'),unknown:t('Unknown — reconciliation required','Desconocido — requiere conciliación')}[s]??s); const items=result.data.receivables
 const visibleColumns = [
  { key: 'client', label: t('Client', 'Cliente') },
  { key: 'amount', label: t('Outstanding / original', 'Pendiente / original') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'status', label: t('Status', 'Estado') },
  { key: 'asOf', label: t('As of', 'A fecha de') },
 ]
 return <div className="space-y-4">
  <header className="flex flex-wrap items-center justify-between gap-3">
   <h1 className="text-2xl font-bold">{t('Receivables','Cuentas por cobrar')}</h1>
   {result.data.canCreate && <a className={buttonVariants({ className: "h-auto min-h-11 text-center" })} href={`${base}/new${suffix}`}>{t('Create receivable','Crear cuenta por cobrar')}</a>}
  </header>
  {result.data.canRead && <form method="get" key={suffix} className="flex flex-wrap items-end gap-3 [&>label]:grid [&>label]:min-w-0 [&>label]:gap-1">
   <label>{t('As of','A fecha de')} <input className={NATIVE_FIELD_CLASS} type="date" name="asOf" defaultValue={search.asOf}/></label>
   <details className="min-w-0 max-w-full" open={!!(search.clientId||search.engagementId)}><summary className="min-h-11 cursor-pointer py-2 underline">{t('Filter by client','Filtrar por cliente')}</summary><ReceivableClient workspaceId={Number(workspaceId)} locale={pageLocale} {...scope} change={(clientId,engagementId)=>setScope({clientId,engagementId})}/></details>
   <label>{t('Status','Estado')} <select className={NATIVE_FIELD_CLASS} name="status" defaultValue={search.status ?? ''}><option value="">{t('All','Todos')}</option>{['open','due','overdue','partial','paid','canceled','unknown'].map(s=><option key={s} value={s}>{status(s)}</option>)}</select></label>
   <button className={buttonVariants({ variant: "outline" })} type="submit">{t('Apply filters','Aplicar filtros')}</button>
   {suffix && <a className="py-3 underline" href={base}>{t('Clear filters','Quitar filtros')}</a>}
  </form>}
  {!result.data.canRead?<p>{t('You can create receivables but cannot view them.','Puedes crear cuentas por cobrar, pero no verlas.')}</p>:items.length===0?<p>{!suffix ? t('No receivables yet.', 'Aún no hay cuentas por cobrar.') : t('No receivables match these filters.','No hay cuentas por cobrar con estos filtros.')}</p>:<>
  <ResponsiveTable name={t('Receivables','Cuentas por cobrar')} columns={visibleColumns}>
   {items.map(v=>{
   const cells = {
    client: <a href={`${base}/${encodeURIComponent(v.id)}${suffix}`}>{receivableClientLabel(v, pageLocale === 'es')} · {v.issueOn}</a>,
    amount: <div className="tabular-nums"><strong>{v.outstanding ?? t('Unavailable', 'No disponible')}</strong><div className="text-sm">Original {v.amount}</div></div>,
    dueOn: v.dueOn||t('No due date','Sin vencimiento'),
    status: status(v.status),
    asOf: v.asOf,
   }
   return <ResponsiveRow key={v.id} columns={visibleColumns} cells={cells} rowHeader="client" numeric={['amount']} />
  })}
  </ResponsiveTable>
 </>}{(result.data.page>1||result.data.hasNext)&&<nav aria-label={t('Receivable pages','Páginas de cuentas por cobrar')}>{result.data.page>1&&<a href={`${base}?${new URLSearchParams({...Object.fromEntries(query),page:String(result.data.page-1)})}`}>{t('Previous','Anterior')}</a>} <span>{t('Page','Página')} {result.data.page}</span> {result.data.hasNext&&<a href={`${base}?${new URLSearchParams({...Object.fromEntries(query),page:String(result.data.page+1)})}`}>{t('Next','Siguiente')}</a>}</nav>}</div>
}

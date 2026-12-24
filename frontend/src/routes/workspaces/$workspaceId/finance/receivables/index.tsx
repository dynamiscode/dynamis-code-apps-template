import { useEffect, useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadReceivables } from '../../../../../server/finance-receivables'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../../server/list-views'
import { InternalLink as Link } from '../-internal-link'

const queryId = z.union([z.string(), z.number()]).transform(String).optional().catch(undefined)
const schema = z.object({ asOf: z.string().optional().catch(undefined), clientId: queryId, engagementId: queryId, status: z.string().optional().catch(undefined), page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/finance/receivables/')({
 validateSearch: schema,
 loaderDeps: ({search}) => ({asOf:search.asOf ?? '',clientId:search.clientId,engagementId:search.engagementId,status:search.status,page:search.page ?? 1}),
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
function Page(){
 const result=Route.useLoaderData(); const {workspaceId}=Route.useParams(); const search=Route.useSearch(); const base=`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables`; const query=new URLSearchParams(); for(const [key,value] of Object.entries(search)) if(value)query.set(key,String(value)); const suffix=query.toString()?`?${query}`:''
 const workspaceNumber = Number(workspaceId)
 const [columns, setColumns] = useState<ListColumnsState | null>(result.columns)
 useEffect(() => { setColumns(result.columns) }, [result.columns])
 if(result.status!=='ok')return <div><h1>Receivables unavailable</h1><p>You cannot view receivables in this workspace.</p></div>
 const t=(en:string,es:string)=>result.data.locale==='es'?es:en; const status=(s:string)=>({open:t('Open','Abierta'),due:t('Due','Vence hoy'),overdue:t('Overdue','Vencida'),canceled:t('Canceled','Cancelada'),unknown:t('Unknown — reconciliation required','Desconocido — requiere conciliación')}[s]??s); const items=result.data.receivables
 const columnOptions = [
  { key: 'client', label: t('Client', 'Cliente') },
  { key: 'amount', label: t('Amount', 'Importe') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'status', label: t('Status', 'Estado') },
  { key: 'asOf', label: t('As of', 'A fecha de') },
 ]
 const visibleColumns = visibleColumnPrefs(columnOptions, columns, columns?.fixed ?? ['client'])
 return <div className="space-y-6"><h1 className="text-2xl font-bold">{t('Receivables','Cuentas por cobrar')}</h1><p>{t('Receivables are amounts expected from clients, not payments received.','Las cuentas por cobrar son importes esperados de clientes, no pagos recibidos.')}</p>{result.data.canCreate&&<Link href={`${base}/new${suffix}`}>{t('Create receivable','Crear cuenta por cobrar')}</Link>}<form method="get" className="flex flex-wrap gap-3"><label>{t('As of','A fecha de')} <input type="date" name="asOf" defaultValue={search.asOf}/></label><label>{t('Client ID','ID de cliente')} <input name="clientId" inputMode="numeric" defaultValue={search.clientId}/></label><label>{t('Engagement ID','ID de gestión')} <input name="engagementId" inputMode="numeric" defaultValue={search.engagementId}/></label><label>{t('Status','Estado')} <select name="status" defaultValue={search.status ?? ''}><option value="">{t('All','Todos')}</option>{['open','due','overdue','canceled'].map(s=><option key={s} value={s}>{status(s)}</option>)}</select></label><button type="submit">{t('Apply filters','Aplicar filtros')}</button></form>{!result.data.canRead?<p>{t('You can create receivables but cannot view them.','Puedes crear cuentas por cobrar, pero no verlas.')}</p>:items.length===0?<p>{t('No receivables match these filters.','No hay cuentas por cobrar con estos filtros.')}</p>:<>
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
  <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr>{visibleColumns.map((column) => <th key={column.key}>{column.label}</th>)}</tr></thead><tbody>{items.map(v=>{
   const cells = {
    client: <Link href={`${base}/${encodeURIComponent(v.id)}${suffix}`}>{v.clientId}</Link>,
    amount: v.amount,
    dueOn: v.dueOn||t('No due date','Sin vencimiento'),
    status: status(v.status),
    asOf: v.asOf,
   }
   return <tr key={v.id}>{visibleColumns.map((column) => <td key={column.key}>{cells[column.key as keyof typeof cells]}</td>)}</tr>
  })}</tbody></table></div>
 </>}{(result.data.page>1||result.data.hasNext)&&<nav aria-label={t('Receivable pages','Páginas de cuentas por cobrar')}>{result.data.page>1&&<Link href={`${base}?${new URLSearchParams({...Object.fromEntries(query),page:String(result.data.page-1)})}`}>{t('Previous','Anterior')}</Link>} <span>{t('Page','Página')} {result.data.page}</span> {result.data.hasNext&&<Link href={`${base}?${new URLSearchParams({...Object.fromEntries(query),page:String(result.data.page+1)})}`}>{t('Next','Siguiente')}</Link>}</nav>}</div>
}

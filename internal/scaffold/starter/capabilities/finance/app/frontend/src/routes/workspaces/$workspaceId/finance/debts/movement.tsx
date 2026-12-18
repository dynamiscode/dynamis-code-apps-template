import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { handlePrincipalForm } from '../../../../../server/finance-principal'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/movement')({
 validateSearch:z.object({returnTo:z.union([z.string(),z.number()]).transform(String).optional().catch(undefined),page:z.coerce.number().int().min(1).max(10000).optional().catch(undefined)}),
 loaderDeps:({search})=>({page:search.page??1}), server:{handlers:{POST:({request,params})=>handlePrincipalForm(request,params.workspaceId)}}, staleTime:0,
 loader:async({params,deps})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadFinanceList({data:{workspaceId,archived:false,page:deps.page}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/movement`});return result},component:MovementPage,
})
function MovementPage(){
 const result=Route.useLoaderData();const {workspaceId}=Route.useParams();const search=Route.useSearch();const list=`/workspaces/${encodeURIComponent(workspaceId)}/finance/debts`;const returnTo=/^(new|[1-9][0-9]*)$/.test(search.returnTo??'')?search.returnTo??'':'';const back=returnTo?`${list}/${returnTo}`:list
 if(result.status!=='ok'||!result.data.canRead||!result.csrf)return <div><h1>Record principal movement</h1><p>Account information is unavailable or you do not have permission.</p><a href={back}>Back to debt</a></div>
 const es=result.data.locale==='es'; const page=search.page??1
 const pageHref=(n:number)=>`${list}/movement?${new URLSearchParams({page:String(n),...(returnTo?{returnTo}:{})})}`
 return <div className="max-w-xl space-y-6"><a href={back}>{es?'Volver a la deuda':'Back to debt'}</a><h1 className="text-2xl font-bold">{es?'Registrar movimiento de principal':'Record principal movement'}</h1><p>{es?'Registra un movimiento de dinero real antes de vincularlo a una deuda. No es ingreso ni gasto.':'Record an actual money movement before linking it to a debt. It is not income or expense.'}</p>
  {result.data.accounts.length===0?<p>{es?'No hay cuentas disponibles en esta página.':'No accounts are available on this page.'}</p>:<form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={result.data.locale}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="returnTo" value={returnTo}/><div><label htmlFor="accountId">{es?'Cuenta':'Account'}</label><select id="accountId" name="accountId" required defaultValue="" className="block w-full rounded border bg-background p-2"><option value="" disabled>{es?'Selecciona una cuenta':'Select an account'}</option>{result.data.accounts.map(account=><option key={account.id} value={account.id}>{account.name} · {account.currency}</option>)}</select></div><div><label htmlFor="direction">{es?'Dirección':'Direction'}</label><select id="direction" name="direction" className="block w-full rounded border bg-background p-2"><option value="in">{es?'Entrada de dinero':'Money in'}</option><option value="out">{es?'Salida de dinero':'Money out'}</option></select></div><div><label htmlFor="amount">{es?'Importe':'Amount'}</label><Input id="amount" name="amount" inputMode="decimal" required/></div><div><label htmlFor="effectiveOn">{es?'Fecha':'Date'}</label><Input id="effectiveOn" name="effectiveOn" type="date" required/></div><div><label htmlFor="reference">{es?'Referencia':'Reference'}</label><Input id="reference" name="reference"/></div><div><label htmlFor="reason">{es?'Motivo para fecha anterior':'Reason for backdating'}</label><Input id="reason" name="reason"/></div><button type="submit" name="action" value="review" className={buttonVariants()}>{es?'Revisar movimiento':'Review movement'}</button></form>}
  <nav aria-label={es?'Páginas de cuentas':'Account pages'} className="flex gap-4">{page>1&&<a href={pageHref(page-1)}>{es?'Anterior':'Previous'}</a>}{result.data.hasNext&&<a href={pageHref(page+1)}>{es?'Siguiente':'Next'}</a>}</nav>
 </div>
}

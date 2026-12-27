import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { PrincipalForm } from './-principal'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/debts/movement')({
 validateSearch:z.object({returnTo:z.union([z.string(),z.number()]).transform(String).optional().catch(undefined),page:z.coerce.number().int().min(1).max(10000).optional().catch(undefined)}),
 loaderDeps:({search})=>({page:search.page??1}), staleTime:0,
 loader:async({params,deps})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadFinanceList({data:{workspaceId,archived:false,page:deps.page}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/debts/movement`});return result},component:MovementPage,
})
function MovementPage(){
 const {workspaceId}=Route.useParams()
 const search=Route.useSearch()
 const returnTo=/^(new|[1-9][0-9]*)$/.test(search.returnTo??'')?search.returnTo??'':''
 return <PrincipalForm key={workspaceId} workspaceId={workspaceId} result={Route.useLoaderData()} page={search.page??1} returnTo={returnTo}/>
}

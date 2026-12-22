import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'
import type { FinanceDetail } from './finance-accounts'

export type SettlementDetail = { id:string; accountId:string; movementId:string; gross:string|null; fee:string|null; adjustment:string|null; net:string|null; currency:string; settledOn:string; reference:string; reason:string; createdAt:string; reconciliationRequired:boolean; lines:{kind:string;amount:string;category:string;categoryId:string;classification:string;reference:string}[]; collections:{id:string;receivableId:string;amount:string;currency:string;collectedOn:string;provider:string;providerReference:string;providerAccount:string;providerEnvironment:string;providerObjectType:string;reconciliationRequired:boolean}[] }
export const loadProviderSettlement = createServerFn({method:'GET'}).middleware([sessionMiddleware]).validator((input:{workspaceId:number;id:string})=>input).handler(async ({data,context})=>{
 const options={onUnauthorized:()=>clearSessionCookies()}
 const result=await loadAuthedGet<SettlementDetail>(context,{path:`/_internal/ui/v1/workspaces/${data.workspaceId}/finance/provider-settlements/${encodeURIComponent(data.id)}`,deniedStatuses:[403,404],errorMessage:'Unable to load settlement'},options)
 if(result.status!=='ok')return result
 if(result.data.reconciliationRequired)return {...result,account:null}
 const account=await loadAuthedGet<FinanceDetail>(context,{path:`/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts/${encodeURIComponent(result.data.accountId)}`,deniedStatuses:[403,404],errorMessage:'Unable to load account'},options)
 if(account.status==='signed-out')return account
 return {...result,account:account.status==='ok'?{name:account.data.account.name,movementVisible:account.data.movements.some(movement=>movement.id===result.data.movementId)}:null}
})

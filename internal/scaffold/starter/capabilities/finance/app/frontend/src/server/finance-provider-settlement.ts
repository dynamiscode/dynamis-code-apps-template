import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'

export type SettlementDetail = { id:string; accountId:string; movementId:string; gross:string; fee:string; adjustment:string; net:string; currency:string; settledOn:string; reference:string; reason:string; createdAt:string; lines:{kind:string;amount:string;category:string;categoryId:string;classification:string;reference:string}[]; collections:{id:string;receivableId:string;amount:string;currency:string;collectedOn:string;provider:string;providerReference:string;providerAccount:string;providerEnvironment:string;providerObjectType:string}[] }
export const loadProviderSettlement = createServerFn({method:'GET'}).middleware([sessionMiddleware]).validator((input:{workspaceId:number;id:string})=>input).handler(async ({data,context})=>loadAuthedGet<SettlementDetail>(context,{path:`/_internal/ui/v1/workspaces/${data.workspaceId}/finance/provider-settlements/${encodeURIComponent(data.id)}`,deniedStatuses:[403,404],errorMessage:'Unable to load settlement'},{onUnauthorized:()=>clearSessionCookies()}))

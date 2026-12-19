import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadProviderSettlement } from '../../../../../server/finance-provider-settlement'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { useLocale } from '../../../../../lib/locale'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/settlements/$settlementId')({
 validateSearch:z.object({positionAsOf:z.string().optional().catch(undefined)}),
 loader:async ({params})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadProviderSettlement({data:{workspaceId,id:params.settlementId}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/settlements/${encodeURIComponent(params.settlementId)}`});return result},
 component:SettlementPage,
})
function SettlementPage(){
 const result=Route.useLoaderData();const {workspaceId}=Route.useParams();const search=Route.useSearch();const locale=useLocale();const t=(en:string,es:string)=>locale==='es'?es:en
 const base=`/workspaces/${encodeURIComponent(workspaceId)}/finance`
 if(result.status!=='ok')return <div><h1>{t('Settlement unavailable','Liquidación no disponible')}</h1><p>{t('This settlement or its sources are unavailable.','Esta liquidación o sus fuentes no están disponibles.')}</p></div>
 const s=result.data
 return <div className="space-y-4">{search.positionAsOf&&<a href={`${base}/position?${new URLSearchParams({asOf:search.positionAsOf})}`}>{t('Back to financial position','Volver a la situación financiera')}</a>}<h1>{t('Bank settlement','Liquidación bancaria')} {s.id}</h1><dl><dt>{t('Date','Fecha')}</dt><dd>{s.settledOn}</dd><dt>{t('Reason for past date','Motivo de fecha pasada')}</dt><dd>{s.reason || '—'}</dd><dt>{t('Bank reference','Referencia bancaria')}</dt><dd>{s.reference}</dd><dt>{t('Account','Cuenta')}</dt><dd><a href={`${base}/accounts/${encodeURIComponent(s.accountId)}`}>{s.accountId}</a></dd><dt>{t('Movement','Movimiento')}</dt><dd>{s.movementId}</dd><dt>{t('Gross','Bruto')}</dt><dd>{s.gross} {s.currency}</dd><dt>{t('Fees','Comisiones')}</dt><dd>{s.fee} {s.currency}</dd><dt>{t('Adjustments','Ajustes')}</dt><dd>{s.adjustment} {s.currency}</dd><dt>{t('Deposit','Depósito')}</dt><dd>{s.net} {s.currency}</dd><dt>{t('Recorded','Registrado')}</dt><dd>{s.createdAt}</dd></dl><h2>{t('Collections','Cobros')}</h2><ul>{s.collections.map(c=><li key={c.id}><a href={`${base}/receivables/${encodeURIComponent(c.receivableId)}`}>{t('Receivable','Cuenta por cobrar')} {c.receivableId}</a> · {c.amount} {c.currency} · {c.collectedOn} · {c.provider} · {c.providerReference} {c.providerAccount && `· ${c.providerAccount} · ${c.providerEnvironment} · ${c.providerObjectType}`}</li>)}</ul><h2>{t('Fees and adjustments','Comisiones y ajustes')}</h2>{s.lines.length===0?<p>{t('None.','Ninguno.')}</p>:<ul>{s.lines.map((line,index)=><li key={index}>{line.kind} · {line.amount} {s.currency} · {line.category || line.categoryId} · {line.classification} · {line.reference}</li>)}</ul>}</div>
}

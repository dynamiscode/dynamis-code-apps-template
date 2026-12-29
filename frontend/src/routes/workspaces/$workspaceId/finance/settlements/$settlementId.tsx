import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadProviderSettlement } from '../../../../../server/finance-provider-settlement'
import { throwSignedOut } from '../../../../../lib/auth-redirects'
import { formatTime, useLocale } from '../../../../../lib/locale'
import { FinanceEvidence } from '../../../../../components/FinanceEvidence'
import { comparisonSearch, ComparisonReturn } from '../../../../../components/finance-comparison-return'
import { FinanceReportReturn } from '../../../../../components/finance-report-return'
import { InternalLink as Link } from '../-internal-link'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/settlements/$settlementId')({
 validateSearch:z.object({positionAsOf:z.string().optional().catch(undefined),reportReturn:z.string().optional().catch(undefined),...comparisonSearch}),
 loader:async ({params})=>{const workspaceId=Number(params.workspaceId);if(!Number.isSafeInteger(workspaceId)||workspaceId<1)return {status:'denied' as const};const result=await loadProviderSettlement({data:{workspaceId,id:params.settlementId}});if(result.status==='signed-out')throwSignedOut({returnTo:`/workspaces/${encodeURIComponent(params.workspaceId)}/finance/settlements/${encodeURIComponent(params.settlementId)}`});return result},
 component:SettlementPage,
})
function SettlementPage(){
 const result=Route.useLoaderData();const {workspaceId}=Route.useParams();const search=Route.useSearch();const locale=useLocale();const t=(en:string,es:string)=>locale==='es'?es:en
 const base=`/workspaces/${encodeURIComponent(workspaceId)}/finance`
 if(result.status!=='ok')return <div><h1>{t('Settlement unavailable','Liquidación no disponible')}</h1><p>{t('This settlement or its sources are unavailable.','Esta liquidación o sus fuentes no están disponibles.')}</p><FinanceReportReturn workspaceId={workspaceId} reportReturn={search.reportReturn} locale={locale}/><ComparisonReturn workspaceId={workspaceId} search={search} locale={locale}/></div>
 const s=result.data
 const reportReturnLink=<><ComparisonReturn workspaceId={workspaceId} search={search} locale={locale}/><FinanceReportReturn workspaceId={workspaceId} reportReturn={search.reportReturn} locale={locale}/></>
 const positionQuery=search.positionAsOf?`?${new URLSearchParams({positionAsOf:search.positionAsOf})}`:''
 const accountPath=`${base}/accounts/${encodeURIComponent(s.accountId)}${positionQuery}`
 const receivableHref=(receivableId:string)=>`${base}/receivables/${encodeURIComponent(receivableId)}${positionQuery}`
 if(s.reconciliationRequired)return <div className="space-y-4">{reportReturnLink}<h1>{t('Bank settlement','Liquidación bancaria')} {s.id}</h1><p role="alert">{t('Reconciliation is required. Settlement totals are unavailable until the evidence is reviewed.','Se requiere conciliación. Los totales de liquidación no están disponibles hasta revisar la evidencia.')}</p><h2>{t('Collections','Cobros')}</h2><ul>{s.collections.map(c=><li key={c.id}><Link href={receivableHref(c.receivableId)}>{t('Review receivable','Revisar cuenta por cobrar')} {c.receivableId}</Link> · {c.providerReference} {c.reconciliationRequired&&t('· Reconciliation required','· Requiere conciliación')}</li>)}</ul></div>
 return <div className="space-y-4">{search.positionAsOf&&<Link href={`${base}/position?${new URLSearchParams({asOf:search.positionAsOf})}`}>{t('Back to financial position','Volver a la situación financiera')}</Link>}{reportReturnLink}<h1>{t('Bank settlement','Liquidación bancaria')} {s.id}</h1><dl><dt>{t('Date','Fecha')}</dt><dd>{s.settledOn}</dd><dt>{t('Reason for past date','Motivo de fecha pasada')}</dt><dd>{s.reason || '—'}</dd><dt>{t('Bank reference','Referencia bancaria')}</dt><dd>{s.reference}</dd></dl>
 <FinanceEvidence workspaceId={workspaceId} locale={locale} reference={s.reference} referenceLabel={t('Bank reference (text only)','Referencia bancaria (solo texto)')}/>
 <dl><dt>{t('Account','Cuenta')}</dt><dd>{result.account?<Link href={accountPath}>{result.account.name}</Link>:t('Account unavailable','Cuenta no disponible')}</dd><dt>{t('Movement','Movimiento')}</dt><dd>{result.account?<Link href={`${accountPath}#${result.account.movementVisible?`movement-${encodeURIComponent(s.movementId)}`:'movements'}`}>{result.account.movementVisible?t('View settlement movement','Ver movimiento de liquidación'):t('View account movements','Ver movimientos de la cuenta')}</Link>:t('Movement unavailable','Movimiento no disponible')}</dd><dt>{t('Gross','Bruto')}</dt><dd>{s.gross}</dd><dt>{t('Fees','Comisiones')}</dt><dd>{s.fee}</dd><dt>{t('Adjustments','Ajustes')}</dt><dd>{s.adjustment}</dd><dt>{t('Deposit','Depósito')}</dt><dd>{s.net}</dd><dt>{t('Recorded','Registrado')}</dt><dd><time dateTime={s.createdAt}>{formatTime(locale, s.createdAt)}</time></dd></dl><h2>{t('Collections','Cobros')}</h2>
<ul>{s.collections.map(c=><li key={c.id}><Link href={receivableHref(c.receivableId)}>{t('Receivable','Cuenta por cobrar')} {c.receivableId}</Link> · {c.amount} · {c.collectedOn} · {c.provider} · {c.providerReference} {c.providerAccount && `· ${c.providerAccount} · ${c.providerEnvironment} · ${c.providerObjectType}`}</li>)}</ul><h2 id="fees">{t('Fees and adjustments','Comisiones y ajustes')}</h2>{s.lines.length===0?<p>{t('None.','Ninguno.')}</p>:<ul>{s.lines.map((line,index)=><li key={index}>{line.kind} · {line.amount} · {line.category || line.categoryId} · {line.classification} · {line.reference}</li>)}</ul>}</div>
}

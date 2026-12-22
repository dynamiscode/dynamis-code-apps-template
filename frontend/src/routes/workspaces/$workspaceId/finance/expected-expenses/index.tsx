import { createFileRoute } from '@tanstack/react-router'
import { loadExpectedExpenses } from '../../../../../server/finance-expected-expenses'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/expected-expenses/')({
 staleTime: 0,
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadExpectedExpenses({ data: { workspaceId } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/expected-expenses` })
  if (result.status !== 'ok') return result
  const suppliers = await Promise.all([false, true].map(archived => loadSupplierList({ data: { workspaceId, archived } })))
  return { ...result, suppliers: suppliers.flatMap(item => item.status === 'ok' && item.data.canRead ? item.data.suppliers : []) }
 },
 component: Page,
})
function Page() {
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams()
 const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`
 if (result.status !== 'ok') return <div><h1>Expected expenses unavailable</h1><p>You cannot view expected expenses in this workspace.</p></div>
 const t = (en: string, es: string) => result.data.locale === 'es' ? es : en
 return <div className="space-y-6"><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`}>{t('Back to payables', 'Volver a cuentas por pagar')}</a><h1 className="text-2xl font-bold">{t('Expected expenses', 'Gastos previstos')}</h1><p>{t('Forecasts do not recognize expenses or create payables until converted to a bill.', 'Las previsiones no reconocen gastos ni crean cuentas por pagar hasta convertirse en facturas.')}</p>{result.data.canCreate && <a href={`${base}/new`}>{t('Plan an expense', 'Prever un gasto')}</a>}{result.data.expectedExpenses.length === 0 ? <p>{t('No expected expenses.', 'No hay gastos previstos.')}</p> : <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th>{t('Concept', 'Concepto')}</th><th>{t('Supplier', 'Proveedor')}</th><th>{t('Due date', 'Vencimiento')}</th><th>{t('Expected amount', 'Importe previsto')}</th><th>{t('Status', 'Estado')}</th></tr></thead><tbody>{result.data.expectedExpenses.map(item => <tr key={item.id}><td><a href={`${base}/${encodeURIComponent(item.id)}`}>{item.concept}</a></td><td>{result.suppliers.find(s => s.id === item.supplierId)?.name ?? item.supplierId}</td><td>{item.dueOn}</td><td>{item.amount} {item.currency}</td><td>{item.status === 'converted' ? t('Converted', 'Convertido') : t('Expected', 'Previsto')}</td></tr>)}</tbody></table></div>}</div>
}

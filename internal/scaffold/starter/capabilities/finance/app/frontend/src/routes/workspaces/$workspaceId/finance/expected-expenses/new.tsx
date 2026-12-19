import { createFileRoute } from '@tanstack/react-router'
import { handleExpectedExpenseForm, loadExpectedExpenses } from '../../../../../server/finance-expected-expenses'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/expected-expenses/new')({
 server: { handlers: { POST: ({ request, params }) => handleExpectedExpenseForm(request, params.workspaceId) } },
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadExpectedExpenses({ data: { workspaceId } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/expected-expenses/new` })
  if (result.status !== 'ok') return result
  const [suppliers, accounts] = await Promise.all([loadSupplierList({ data: { workspaceId, archived: false } }), loadFinanceList({ data: { workspaceId, archived: false } })])
  return { ...result, suppliers: suppliers.status === 'ok' ? suppliers.data.suppliers : [], currencies: accounts.status === 'ok' ? accounts.data.currencies : [] }
 },
 component: Page,
})
function Page() {
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`
 if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Expected expense unavailable</h1><a href={back}>Back to expected expenses</a></div>
 const t = (en: string, es: string) => result.data.locale === 'es' ? es : en
 return <div className="max-w-xl space-y-6"><a href={back}>{t('Back to expected expenses', 'Volver a gastos previstos')}</a><h1>{t('Plan an expense', 'Prever un gasto')}</h1><p>{t('Planning does not recognize an expense or create a payable.', 'La previsión no reconoce un gasto ni crea una cuenta por pagar.')}</p><form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={result.data.locale}/>
 <label>{t('Supplier', 'Proveedor')} <select name="supplierId" required><option value="">{t('Select supplier', 'Selecciona proveedor')}</option>{result.suppliers.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></label>
 <label>{t('Concept', 'Concepto')} <input name="concept" required/></label><label>{t('Expected amount', 'Importe previsto')} <input name="amount" inputMode="decimal" required/></label>
 <label>{t('Currency', 'Moneda')} <select name="currency" required><option value="">{t('Select currency', 'Selecciona moneda')}</option>{result.currencies.map(c => <option key={c.Code} value={c.Code}>{c.Code}</option>)}</select></label>
 <label>{t('Expected due date', 'Vencimiento previsto')} <input name="dueOn" type="date" required/></label><button name="step" value="review">{t('Review forecast', 'Revisar previsión')}</button></form></div>
}

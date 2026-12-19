import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handleExpectedExpenseForm, loadExpectedExpense } from '../../../../../server/finance-expected-expenses'
import { loadPayableOptions } from '../../../../../server/finance-payables'
import { loadSupplierDetail } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/expected-expenses/$expenseId')({
 validateSearch: z.object({ saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
 server: { handlers: { POST: ({ request, params }) => handleExpectedExpenseForm(request, params.workspaceId, params.expenseId) } },
 loader: async ({ params }) => {
  const workspaceId = Number(params.workspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
  const result = await loadExpectedExpense({ data: { workspaceId, id: params.expenseId } })
  if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/expected-expenses/${encodeURIComponent(params.expenseId)}` })
  if (result.status !== 'ok') return result
  const [supplier, options] = await Promise.all([loadSupplierDetail({ data: { workspaceId, supplierId: result.data.expectedExpense.supplierId } }), loadPayableOptions({ data: { workspaceId } })])
  return { ...result, supplier: supplier.status === 'ok' ? supplier.data.supplier.name : result.data.expectedExpense.supplierId, categories: options.categories }
 },
 component: Page,
})
function Page() {
 const result = Route.useLoaderData(); const { workspaceId } = Route.useParams(); const search = Route.useSearch()
 const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/expected-expenses`
 if (result.status !== 'ok') return <div><h1>Expected expense unavailable</h1><p>You cannot view this forecast, or it does not exist.</p><a href={back}>Back to expected expenses</a></div>
 const { expectedExpense: expense, locale } = result.data; const t = (en: string, es: string) => locale === 'es' ? es : en
 return <div className="max-w-2xl space-y-6"><a href={back}>{t('Back to expected expenses', 'Volver a gastos previstos')}</a><h1>{expense.concept}</h1>{search.saved === '1' && <p role="status">{t('Forecast saved.', 'Previsión guardada.')}</p>}<dl><dt>{t('Supplier', 'Proveedor')}</dt><dd>{result.supplier}</dd><dt>{t('Expected amount', 'Importe previsto')}</dt><dd>{expense.amount} {expense.currency}</dd><dt>{t('Expected due date', 'Vencimiento previsto')}</dt><dd>{expense.dueOn}</dd><dt>{t('Status', 'Estado')}</dt><dd>{expense.status === 'converted' ? t('Converted', 'Convertido') : t('Expected', 'Previsto')}</dd><dt>{t('Created', 'Creado')}</dt><dd>{expense.createdAt}</dd></dl>
 {expense.payableId ? <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(expense.payableId)}`}>{t('View supplier bill', 'Ver factura del proveedor')}</a></p> : <p>{t('This forecast has not recognized an expense or created a payable.', 'Esta previsión no ha reconocido un gasto ni creado una cuenta por pagar.')}</p>}
 {result.data.canConvert && !expense.payableId && result.csrf && <section className="space-y-4"><h2>{t('Convert to supplier bill', 'Convertir en factura de proveedor')}</h2><p>{t('Review actual bill details before recognition. No payment is recorded.', 'Revisa los datos reales de la factura antes de reconocerla. No se registra ningún pago.')}</p><form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={locale}/>
 <label>{t('Actual amount', 'Importe real')} <input name="amount" inputMode="decimal" defaultValue={expense.amount} required/></label><label>{t('Currency', 'Moneda')} <input name="currency" defaultValue={expense.currency} required/></label><label>{t('Issue date', 'Fecha de emisión')} <input name="effectiveOn" type="date" required/></label><label>{t('Due date', 'Vencimiento')} <input name="dueOn" type="date" defaultValue={expense.dueOn} required/></label><label>{t('Document number', 'Número de documento')} <input name="documentNumber" required/></label><label>{t('Expense category', 'Categoría de gasto')} <select name="categoryId" required><option value="">{t('Select category', 'Selecciona categoría')}</option>{result.categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></label><label>{t('Classification', 'Clasificación')} <select name="classification" defaultValue="fixed"><option value="fixed">{t('Fixed', 'Fijo')}</option><option value="variable">{t('Variable', 'Variable')}</option></select></label><label>{t('Reason for backdating', 'Motivo de fecha anterior')} <input name="reason"/></label><button name="step" value="review">{t('Review conversion', 'Revisar conversión')}</button></form></section>}</div>
}

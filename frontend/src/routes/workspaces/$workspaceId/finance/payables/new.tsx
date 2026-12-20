import { createFileRoute } from '@tanstack/react-router'
import { handlePayableForm, loadPayables, loadPayableOptions } from '../../../../../server/finance-payables'
import { loadSupplierList } from '../../../../../server/finance-suppliers'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/new')({
  server: { handlers: { POST: ({ request, params }) => handlePayableForm(request, params.workspaceId) } },
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadPayables({ data: { workspaceId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables/new` })
    if (result.status !== 'ok') return result
    const [suppliers, accounts, options] = await Promise.all([loadSupplierList({ data: { workspaceId, archived: false } }), loadFinanceList({ data: { workspaceId, archived: false } }), loadPayableOptions({ data: { workspaceId } })])
    return { ...result, suppliers: suppliers.status === 'ok' ? suppliers.data.suppliers : [], currencies: accounts.status === 'ok' ? accounts.data.currencies : [], categories: options.categories }
  },
  component: Page,
})
function Page() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
  if (result.status !== 'ok' || !result.data.canCreate || !result.csrf) return <div><h1>Supplier bill unavailable</h1><a href={back}>Back to payables</a></div>
  const es = result.data.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  return <div className="max-w-xl space-y-6"><a href={back}>{t('Back to payables', 'Volver a cuentas por pagar')}</a><h1>{t('Record supplier bill', 'Registrar factura del proveedor')}</h1><p>{t('A bill records an expense on its effective date. It does not record a payment.', 'La factura registra un gasto en su fecha efectiva. No registra un pago.')}</p>
    <form method="post" className="space-y-4"><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="locale" value={result.data.locale}/><input type="hidden" name="kind" value="create"/>
      <label>{t('Supplier', 'Proveedor')} <select name="supplierId" required><option value="">{t('Select supplier', 'Selecciona proveedor')}</option>{result.suppliers.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}</select></label>
      <label>{t('Amount', 'Importe')} <input name="amount" inputMode="decimal" required/></label>
      <label>{t('Currency', 'Moneda')} <select name="currency" required><option value="">{t('Select currency', 'Selecciona moneda')}</option>{result.currencies.map(c => <option key={c.Code} value={c.Code}>{c.Code}</option>)}</select></label>
      <label>{t('Expense category', 'Categoría de gasto')} <select name="categoryId" required><option value="">{t('Select category', 'Selecciona categoría')}</option>{result.categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></label>
      <label>{t('Classification', 'Clasificación')} <select name="classification" defaultValue="variable"><option value="fixed">{t('Fixed', 'Fijo')}</option><option value="variable">{t('Variable', 'Variable')}</option></select></label>
      <label>{t('Effective date', 'Fecha efectiva')} <input name="effectiveOn" type="date" required/></label><label>{t('Due date', 'Vencimiento')} <input name="dueOn" type="date" required/></label><label>{t('Reason for backdating', 'Motivo de fecha anterior')} <input name="reason"/></label><button type="submit">{t('Save bill', 'Guardar factura')}</button>
    </form></div>
}

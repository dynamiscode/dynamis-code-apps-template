import { ResponsiveRow, ResponsiveTable } from '../../../../../components/ResponsiveTable'
import { buttonVariants } from '../../../../../components/ui/button'
import { useLocale } from '../../../../../lib/locale'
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
 const pageLocale = useLocale()
 const t = (en: string, es: string) => pageLocale === 'es' ? es : en
 if (result.status !== 'ok') return <div><h1>{t('Expected expenses', 'Gastos previstos')}</h1><p>{t('You cannot view expected expenses in this workspace.','No puedes ver gastos previstos en este espacio de trabajo.')}</p></div>
 const visibleColumns = [
  { key: 'concept', label: t('Concept', 'Concepto') },
  { key: 'supplier', label: t('Supplier', 'Proveedor') },
  { key: 'dueOn', label: t('Due date', 'Vencimiento') },
  { key: 'amount', label: t('Expected amount', 'Importe previsto') },
  { key: 'currency', label: t('Currency', 'Moneda') },
  { key: 'status', label: t('Status', 'Estado') },
 ]
 return <div className="space-y-4">
  <a className="inline-block py-2 underline" href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`}>{t('Back to payables', 'Volver a cuentas por pagar')}</a>
  <header className="flex flex-wrap items-center justify-between gap-3">
   <h1 className="text-2xl font-bold">{t('Expected expenses', 'Gastos previstos')}</h1>
   {result.data.canCreate && <a className={buttonVariants({ className: "h-auto min-h-11 text-center" })} href={`${base}/new`}>{t('Plan an expense', 'Prever un gasto')}</a>}
  </header>
  <p>{t('Forecasts do not recognize expenses or create payables until converted to a bill.', 'Las previsiones no reconocen gastos ni crean cuentas por pagar hasta convertirse en facturas.')}</p>
  {result.data.expectedExpenses.length === 0 ? <p>{t('No expected expenses.', 'No hay gastos previstos.')}</p> : <>
  <ResponsiveTable name={t('Expected expenses', 'Gastos previstos')} columns={visibleColumns}>
   {result.data.expectedExpenses.map(item => {
   const cells = {
    concept: <a href={`${base}/${encodeURIComponent(item.id)}`}>{item.concept}</a>,
    supplier: result.suppliers.find(s => s.id === item.supplierId)?.name ?? item.supplierId,
    dueOn: item.dueOn,
    amount: item.amount,
    currency: item.currency,
    status: item.status === 'converted' ? t('Converted', 'Convertido') : t('Expected', 'Previsto'),
   }
   return <ResponsiveRow key={item.id} columns={visibleColumns} cells={cells} rowHeader="concept" numeric={['amount']} />
  })}
  </ResponsiveTable>
 </>}</div>
}

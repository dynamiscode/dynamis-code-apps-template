import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { handlePayableForm, loadPayable, loadPayableOptions } from '../../../../../server/finance-payables'
import { loadFinanceList } from '../../../../../server/finance-accounts'
import { loadSupplierDetail } from '../../../../../server/finance-suppliers'
import { throwSignedOut } from '../../../../../lib/auth-redirects'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/payables/$payableId')({
  validateSearch: z.object({ saved: z.union([z.string(), z.number()]).transform(String).optional().catch(undefined) }),
  server: { handlers: { POST: ({ request, params }) => handlePayableForm(request, params.workspaceId, params.payableId) } },
  loader: async ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadPayable({ data: { workspaceId, id: params.payableId } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/payables/${encodeURIComponent(params.payableId)}` })
    if (result.status !== 'ok') return result
    const [accounts, supplier, options] = await Promise.all([loadFinanceList({ data: { workspaceId, archived: false } }), loadSupplierDetail({ data: { workspaceId, supplierId: result.data.payable.supplierId } }), loadPayableOptions({ data: { workspaceId } })])
    return { ...result, accounts: accounts.status === 'ok' ? accounts.data.accounts : [], supplier: supplier.status === 'ok' ? supplier.data.supplier.name : '', options }
  },
  component: Page,
})
function Page() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const back = `/workspaces/${encodeURIComponent(workspaceId)}/finance/payables`
  if (result.status !== 'ok') return <div><h1>Bill unavailable</h1><p>You cannot view this bill, or it does not exist.</p><a href={back}>Back to payables</a></div>
  const { payable, payments, locale } = result.data
  const t = (en: string, spanish: string) => locale === 'es' ? spanish : en
  const common = <><input type="hidden" name="csrf" value={result.csrf}/><input type="hidden" name="locale" value={locale}/><input type="hidden" name="operationKey" value={result.operationKey}/><input type="hidden" name="expectedOutstandingMinor" value={payable.outstandingMinor}/><input type="hidden" name="revision" value={payable.revision}/></>
  return <div className="max-w-2xl space-y-6"><a href={back}>{t('Back to payables','Volver a cuentas por pagar')}</a><h1>{t('Supplier bill','Factura del proveedor')}</h1>{search.saved === '1' && <p role="status">{t('Saved.','Guardado.')}</p>}<dl><dt>{t('Supplier','Proveedor')}</dt><dd>{result.supplier}</dd><dt>{t('Effective date','Fecha efectiva')}</dt><dd>{payable.effectiveOn}</dd><dt>{t('Due date','Vencimiento')}</dt><dd>{payable.dueOn}</dd><dt>{t('Amount due','Importe pendiente')}</dt><dd>{payable.outstanding} {payable.currency}</dd><dt>{t('Status','Estado')}</dt><dd>{payable.status}</dd></dl>
    <section><h2>{t('Payment history','Historial de pagos')}</h2>{payments.length === 0 ? <p>{t('No payments recorded.','No hay pagos registrados.')}</p> : <ul>{payments.map(payment => <li key={payment.id}>{payment.effectiveOn}: {payment.amount} {payable.currency} {payment.corrected && `— ${t('Corrected','Corregido')}: ${payment.reason}`}{result.data.canCorrect && !payment.corrected && result.csrf && <form method="post">{common}<input type="hidden" name="kind" value="paymentCorrection"/><input type="hidden" name="paymentId" value={payment.id}/><label>{t('Correction date','Fecha de corrección')} <input name="effectiveOn" type="date" required/></label><label>{t('Reason','Motivo')} <input name="reason" required/></label><button type="submit">{t('Review correction','Revisar corrección')}</button></form>}</li>)}</ul>}</section>
    <section><h2>{t('Bill history','Historial de la factura')}</h2><ul>{result.data.revisions.map(revision => <li key={revision.revision}>{revision.createdAt}: {revision.effectiveOn} {revision.reason} {revision.canceled && t('Canceled','Cancelada')}</li>)}</ul></section>
    {result.data.canPay && payable.status !== 'paid' && payable.status !== 'canceled' && result.csrf && <section><h2>{t('Record payment','Registrar pago')}</h2><form method="post" className="space-y-3">{common}<input type="hidden" name="kind" value="payment"/><input type="hidden" name="currency" value={payable.currency}/><input type="hidden" name="categoryId" value={payable.categoryId}/><label>{t('Account','Cuenta')} <select name="accountId" required><option value="">{t('Select account','Selecciona cuenta')}</option>{result.accounts.filter(a => a.currency === payable.currency).map(a => <option value={a.id} key={a.id}>{a.name} — {a.balance} {a.currency}</option>)}</select></label><label>{t('Amount','Importe')} <input name="amount" inputMode="decimal" required/></label><label>{t('Payment date','Fecha de pago')} <input name="effectiveOn" type="date" required/></label><label>{t('Payment method','Método de pago')} <select name="methodId" required><option value="">{t('Select method','Selecciona método')}</option>{result.options.methods.map(m => <option value={m.id} key={m.id}>{m.name}</option>)}</select></label><label>{t('Reason for backdating','Motivo de fecha anterior')} <input name="reason"/></label><button type="submit">{t('Review payment','Revisar pago')}</button></form></section>}
    {result.data.canCorrect && payable.status !== 'canceled' && result.csrf && <section><h2>{t('Correct bill','Corregir factura')}</h2><form method="post" className="space-y-3">{common}<input type="hidden" name="kind" value="billCorrection"/><label>{t('Amount','Importe')} <input name="amount" defaultValue={payable.amount} required/></label><label>{t('Currency','Moneda')} <input name="currency" defaultValue={payable.currency} required/></label><label>{t('Expense category','Categoría de gasto')} <select name="categoryId" defaultValue={payable.categoryId} required>{result.options.categories.map(c => <option value={c.id} key={c.id}>{c.name}</option>)}</select></label><label>{t('Effective date','Fecha efectiva')} <input type="date" name="effectiveOn" defaultValue={payable.effectiveOn} required/></label><label>{t('Due date','Vencimiento')} <input type="date" name="dueOn" defaultValue={payable.dueOn} required/></label><label>{t('Reason','Motivo')} <input name="reason" required/></label><label><input type="checkbox" name="cancel" value="1"/> {t('Cancel bill','Cancelar factura')}</label><button type="submit">{t('Review correction','Revisar corrección')}</button></form></section>}
  </div>
}

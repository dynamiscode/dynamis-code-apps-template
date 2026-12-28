import type { ReactNode } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadObligations } from '../../../../server/finance-obligations'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { ResponsiveRow, ResponsiveTable } from '../../../../components/ResponsiveTable'

const searchSchema = z.object({ cutoff: z.string().optional().catch(undefined) })

function formatExactMinor(amount: string, decimals: number, locale: string) {
  const negative = amount.startsWith('-')
  const digits = (negative ? amount.slice(1) : amount).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  const fraction = decimals ? `${locale === 'es' ? ',' : '.'}${digits.slice(-decimals)}` : ''
  return `${negative ? '-' : ''}${whole}${fraction}`
}

export const Route = createFileRoute('/workspaces/$workspaceId/finance/obligations')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({ cutoff: search.cutoff ?? '' }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadObligations({ data: { workspaceId, cutoff: deps.cutoff } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/obligations?${new URLSearchParams({ cutoff: deps.cutoff })}` })
    return result
  },
  component: ObligationsPage,
})

function ObligationsPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const locale = useLocale()
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance`
  const date = result.status === 'ok' ? result.data.cutoff : search.cutoff ?? ''
  const failureMessage = result.status === 'invalid' ? t('Enter a valid cutoff date.', 'Introduce una fecha de corte válida.')
    : result.status === 'denied' ? t('Access limited. Obligations are unavailable because complete access to their source records cannot be confirmed.', 'Acceso limitado. Las obligaciones no están disponibles porque no se puede confirmar el acceso completo a sus registros de origen.')
    : result.status === 'unresolved' ? t('Historical obligations require reconciliation or missing correction dates to be resolved by an authorized user.', 'Las obligaciones históricas requieren conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')
    : result.status === 'unavailable' ? t('Obligations are unavailable. Try again.', 'Las obligaciones no están disponibles. Inténtalo de nuevo.') : ''
  const data = result.status === 'ok' && result.data.status === 'available' ? result.data : null
  const context = data ? new URLSearchParams({ obligationsCutoff: data.cutoff }).toString() : ''
  const sourceLink = (section: 'payables' | 'cards' | 'debts', id: string, anchor: string) => `${base}/${section}/${encodeURIComponent(id)}?${context}#${anchor}`
  const laterKind = (kind: string) => kind === 'card_purchase' ? t('Card purchase', 'Compra con tarjeta') : kind === 'credit' ? t('Credit', 'Crédito') : kind === 'card_payment' ? t('Card payment', 'Pago de tarjeta') : kind === 'principal_repayment' ? t('Principal repayment', 'Pago del principal') : t('Payment', 'Pago')
  const upcomingKind = (kind: string) => kind === 'supplier_bill' ? t('Supplier bill', 'Factura del proveedor') : kind === 'card_statement' ? t('Card minimum payment', 'Pago mínimo de tarjeta') : t('Loan installment', 'Cuota préstamo')
  const totals = new Map<string, { currency: string; decimals: number; bills: bigint; cards: bigint; loans: bigint }>()
  if (data) {
    const add = (groups: { currency: string; decimals: number; amountMinor: string }[], key: 'bills' | 'cards' | 'loans') => {
      for (const group of groups) {
        const current = totals.get(group.currency) ?? { currency: group.currency, decimals: group.decimals, bills: 0n, cards: 0n, loans: 0n }
        current[key] += BigInt(group.amountMinor)
        totals.set(group.currency, current)
      }
    }
    add(data.supplierBills, 'bills')
    add(data.cardDebt, 'cards')
    add(data.loans, 'loans')
  }
  const totalRows = [...totals.values()].sort((a, b) => a.currency.localeCompare(b.currency))
  const empty = data !== null && data.supplierBills.length === 0 && data.cardDebt.length === 0 && data.loans.length === 0 && data.upcoming.length === 0
  const laterPayments = (group: { currency: string; decimals: number }, payments: { effectiveOn: string; amountMinor: string; kind: string }[]) => payments.map((payment, index) => <p key={`${payment.kind}-${payment.effectiveOn}-${index}`}>{t('Later', 'Posterior')} {laterKind(payment.kind).toLowerCase()} · {payment.effectiveOn} · {formatExactMinor(payment.amountMinor, group.decimals, locale)} {group.currency}</p>)
  const totalColumns = [
    { key: 'currency', label: t('Currency', 'Moneda') },
    { key: 'bills', label: t('Supplier bills', 'Facturas de proveedores') },
    { key: 'cards', label: t('Card debt', 'Deuda de tarjetas') },
    { key: 'loans', label: t('Loans', 'Préstamos') },
    { key: 'total', label: t('Total', 'Total') },
  ]
  const supplierBillColumns = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'effectiveOn', label: t('Effective date', 'Fecha efectiva') },
    { key: 'dueOn', label: t('Due date', 'Vencimiento') },
    { key: 'amount', label: t('Amount', 'Importe') },
    { key: 'status', label: t('Status', 'Estado') },
  ]
  const cardDebtColumns = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'effectiveOn', label: t('Effective date', 'Fecha efectiva') },
    { key: 'amount', label: t('Amount', 'Importe') },
    { key: 'status', label: t('Status', 'Estado') },
  ]
  const loanColumns = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'effectiveOn', label: t('Effective date', 'Fecha efectiva') },
    { key: 'principal', label: t('Principal outstanding', 'Principal pendiente') },
    { key: 'status', label: t('Status', 'Estado') },
  ]
  const upcomingColumns = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'dueOn', label: t('Due date', 'Vencimiento') },
    { key: 'kind', label: t('Kind', 'Tipo') },
    { key: 'scheduled', label: t('Scheduled amount', 'Importe previsto') },
    { key: 'principal', label: t('Full principal', 'Principal total') },
  ]
  return <div className="space-y-6">
    <h1 className="text-2xl font-bold">{t('Obligations at cutoff', 'Obligaciones a la fecha de corte')}</h1>
    <p>{t('Outstanding supplier bills, card debt and loans at an inclusive workspace-local cutoff. Later payments are labeled and do not change the historical amount. This report does not verify bank settlement.', 'Facturas de proveedores pendientes, deuda de tarjetas y préstamos a una fecha de corte local e inclusiva. Los pagos posteriores se etiquetan y no cambian el importe histórico. Este informe no verifica la liquidación bancaria.')}</p>
    <form method="get" className="flex flex-wrap items-end gap-3">
      <label>{t('Cutoff date', 'Fecha de corte')} <input type="date" name="cutoff" defaultValue={date} required aria-describedby={result.status === 'invalid' ? 'obligations-error' : undefined}/></label>
      <button className={buttonVariants()} type="submit">{t('Show obligations', 'Mostrar obligaciones')}</button>
    </form>
    {failureMessage && <p id="obligations-error" role="alert">{failureMessage}</p>}
    {result.status === 'ok' && result.data.status !== 'available' && <p role="alert">{result.data.status === 'restricted' ? t('Access limited. Obligations and upcoming amounts are hidden because complete access to every source record cannot be confirmed.', 'Acceso limitado. Las obligaciones y los importes próximos están ocultos porque no se puede confirmar el acceso completo a cada registro de origen.') : t('Historical obligations require reconciliation or missing correction dates to be resolved by an authorized user.', 'Las obligaciones históricas requieren conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')}</p>}
    {data && <>
      <p>{t('Cutoff', 'Fecha de corte')}: {data.cutoff}. {t('Upcoming window', 'Ventana próxima')}: {data.cutoff} – {data.upcomingThrough} ({t('inclusive, workspace-local dates', 'fechas locales del espacio, inclusivas')}). {t('Results may be stale after later entries or corrections; refresh to update.', 'Los resultados pueden quedar desactualizados tras registros o correcciones posteriores; actualiza para verlos.')}</p>
      {empty && <p role="status">{t('No outstanding obligations or upcoming amounts for this cutoff.', 'No hay obligaciones pendientes ni importes próximos para esta fecha de corte.')}</p>}
      {totalRows.length > 0 && <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Debt at cutoff by currency', 'Deuda a la fecha de corte por moneda')}</h2>
        <p>{t('Currencies are never combined or converted.', 'Las monedas nunca se combinan ni convierten.')}</p>
        <ResponsiveTable name={t('Debt at cutoff by currency', 'Deuda a la fecha de corte por moneda')} columns={totalColumns}>
          {totalRows.map(row => {
            const cells: Record<string, ReactNode> = {
              currency: row.currency,
              bills: <>{formatExactMinor(row.bills.toString(), row.decimals, locale)} {row.currency}</>,
              cards: <>{formatExactMinor(row.cards.toString(), row.decimals, locale)} {row.currency}</>,
              loans: <>{formatExactMinor(row.loans.toString(), row.decimals, locale)} {row.currency}</>,
              total: <>{formatExactMinor((row.bills + row.cards + row.loans).toString(), row.decimals, locale)} {row.currency}</>,
            }
            return <ResponsiveRow key={row.currency} columns={totalColumns} cells={cells} rowHeader="currency" numeric={['bills', 'cards', 'loans', 'total']} />
          })}
        </ResponsiveTable>
      </section>}
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Supplier bills', 'Facturas de proveedores')}</h2>
        {data.supplierBills.length === 0 ? <p>{t('No outstanding supplier bills at this cutoff.', 'No hay facturas de proveedores pendientes en esta fecha de corte.')}</p> : data.supplierBills.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <ResponsiveTable name={t('Supplier bills', 'Facturas de proveedores') + ' · ' + group.currency} columns={supplierBillColumns}>
            {group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <a href={sourceLink('payables', item.id, 'record-payment')}>{item.supplierName}{item.documentNumber ? ` · ${item.documentNumber}` : ''}</a>,
                effectiveOn: item.effectiveOn,
                dueOn: item.dueOn,
                amount: <>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</>,
                status: <><p>{item.settledAfterCutoff ? `${t('Settled after cutoff', 'Saldada después de la fecha de corte')}${item.settledOn ? ` · ${item.settledOn}` : ''}` : item.status === 'overdue' ? t('Overdue', 'Vencida') : t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</>,
              }
              return <ResponsiveRow key={item.id} columns={supplierBillColumns} cells={cells} rowHeader="source" numeric={['amount']} />
            })}
          </ResponsiveTable>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Card debt', 'Deuda de tarjetas')}</h2>
        {data.cardDebt.length === 0 ? <p>{t('No card debt at this cutoff.', 'No hay deuda de tarjetas en esta fecha de corte.')}</p> : data.cardDebt.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <ResponsiveTable name={t('Card debt', 'Deuda de tarjetas') + ' · ' + group.currency} columns={cardDebtColumns}>
            {group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <a href={sourceLink('cards', item.id, 'record-card-payment')}>{item.name}</a>,
                effectiveOn: item.effectiveOn,
                amount: <>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</>,
                status: <><p>{t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</>,
              }
              return <ResponsiveRow key={item.id} columns={cardDebtColumns} cells={cells} rowHeader="source" numeric={['amount']} />
            })}
          </ResponsiveTable>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Loans', 'Préstamos')}</h2>
        {data.loans.length === 0 ? <p>{t('No loans at this cutoff.', 'No hay préstamos en esta fecha de corte.')}</p> : data.loans.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <ResponsiveTable name={t('Loans', 'Préstamos') + ' · ' + group.currency} columns={loanColumns}>
            {group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <a href={sourceLink('debts', item.id, 'record-principal-repayment')}>{item.counterparty}</a>,
                effectiveOn: item.effectiveOn,
                principal: <>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</>,
                status: <><p>{t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</>,
              }
              return <ResponsiveRow key={item.id} columns={loanColumns} cells={cells} rowHeader="source" numeric={['principal']} />
            })}
          </ResponsiveTable>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Upcoming amounts due', 'Importes próximos a vencer')}</h2>
        <p>{t('Due from', 'Vencen desde')} {data.cutoff} {t('through', 'hasta')} {data.upcomingThrough} ({t('inclusive', 'inclusivo')}). {t('Scheduled payments are shown separately from full principal.', 'Los pagos previstos se muestran por separado del principal total.')}</p>
        {data.upcoming.length === 0 ? <p>{t('No amounts due in this window.', 'No hay importes pendientes en esta ventana.')}</p> : data.upcoming.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <ResponsiveTable name={t('Upcoming amounts due', 'Importes próximos a vencer') + ' · ' + group.currency} columns={upcomingColumns} footer={
            <tfoot><tr><th scope="row" colSpan={3}>{t('Total scheduled', 'Total previsto')}</th><td className="text-right">{formatExactMinor(group.scheduledMinor, group.decimals, locale)} {group.currency}</td><td></td></tr></tfoot>
          }>
            {group.items.map(item => {
              const section = item.kind === 'supplier_bill' ? 'payables' : item.kind === 'card_statement' ? 'cards' : 'debts'
              const anchor = section === 'payables' ? 'record-payment' : section === 'cards' ? 'record-card-payment' : 'record-principal-repayment'
              const cells: Record<string, ReactNode> = {
                dueOn: item.dueOn,
                source: <a href={sourceLink(section, item.sourceId, anchor)}>{item.name}{item.documentNumber ? ` · ${item.documentNumber}` : ''}{item.reference ? ` · ${item.reference}` : ''}{item.installmentId ? ` · ${t('Installment', 'Cuota')} ${item.installmentId}` : ''}</a>,
                kind: upcomingKind(item.kind),
                scheduled: <>{formatExactMinor(item.scheduledMinor, group.decimals, locale)} {group.currency}</>,
                principal: <>{formatExactMinor(item.principalMinor, group.decimals, locale)} {group.currency}</>,
              }
              return <ResponsiveRow key={`${item.kind}-${item.sourceId}-${item.installmentId ?? ''}-${item.dueOn}`} columns={upcomingColumns} cells={cells} rowHeader="source" numeric={['scheduled', 'principal']} />
            })}
          </ResponsiveTable>
        </section>)}
      </section>
    </>}
  </div>
}

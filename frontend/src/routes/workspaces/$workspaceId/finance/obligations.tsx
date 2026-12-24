import { useEffect, useState, type ReactNode } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { z } from 'zod'
import { loadObligations } from '../../../../server/finance-obligations'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { InternalLink as Link } from './-internal-link'

const searchSchema = z.object({ cutoff: z.string().optional().catch(undefined) })

const rootApi = getRouteApi('__root__')

const OBLIGATION_LIST_KEYS = [
  'finance.obligations',
  'finance.obligations.supplier_bills',
  'finance.obligations.card_debt',
  'finance.obligations.loans',
  'finance.obligations.upcoming',
] as const

type ColumnPrefsByList = Record<string, ListColumnsState | null>

async function loadObligationColumns(workspaceId: number): Promise<ColumnPrefsByList> {
  const loaded = await Promise.all(OBLIGATION_LIST_KEYS.map(async (list) => {
    const res = await loadWorkspaceListColumns({ data: { workspaceId, list } })
    if (res.status !== 'ok') throw new Error(`Unable to load column preferences for ${list} (${res.status})`)
    return [list, { visible: res.columns.visible ?? {}, order: res.columns.order ?? [], fixed: res.columns.fixed }] as const
  }))
  return Object.fromEntries(loaded)
}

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
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, columns: {} as ColumnPrefsByList }
    const result = await loadObligations({ data: { workspaceId, cutoff: deps.cutoff } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/obligations?${new URLSearchParams({ cutoff: deps.cutoff })}` })
    if (result.status !== 'ok' || result.data.status !== 'available') return { ...result, columns: {} as ColumnPrefsByList }
    return { ...result, columns: await loadObligationColumns(workspaceId) }
  },
  component: ObligationsPage,
})

function ObligationsPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const locale = useLocale()
  const csrf = rootApi.useLoaderData()?.csrf ?? null
  const [columnPrefs, setColumnPrefs] = useState<ColumnPrefsByList>(result.columns)
  useEffect(() => { setColumnPrefs(result.columns) }, [result.columns])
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

  const totalColumnOptions = [
    { key: 'currency', label: t('Currency', 'Moneda') },
    { key: 'bills', label: t('Supplier bills', 'Facturas de proveedores') },
    { key: 'cards', label: t('Card debt', 'Deuda de tarjetas') },
    { key: 'loans', label: t('Loans', 'Préstamos') },
    { key: 'total', label: t('Total', 'Total') },
  ]
  const supplierBillColumnOptions = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'effectiveOn', label: t('Effective date', 'Fecha efectiva') },
    { key: 'dueOn', label: t('Due date', 'Vencimiento') },
    { key: 'amount', label: t('Amount', 'Importe') },
    { key: 'status', label: t('Status', 'Estado') },
  ]
  const cardDebtColumnOptions = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'effectiveOn', label: t('Effective date', 'Fecha efectiva') },
    { key: 'amount', label: t('Amount', 'Importe') },
    { key: 'status', label: t('Status', 'Estado') },
  ]
  const loanColumnOptions = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'effectiveOn', label: t('Effective date', 'Fecha efectiva') },
    { key: 'principal', label: t('Principal outstanding', 'Principal pendiente') },
    { key: 'status', label: t('Status', 'Estado') },
  ]
  const upcomingColumnOptions = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'dueOn', label: t('Due date', 'Vencimiento') },
    { key: 'kind', label: t('Kind', 'Tipo') },
    { key: 'scheduled', label: t('Scheduled amount', 'Importe previsto') },
    { key: 'principal', label: t('Full principal', 'Principal total') },
  ]
  const prefsFor = (listKey: string) => columnPrefs[listKey] ?? result.columns[listKey] ?? null
  const shownColumns = (listKey: string, options: typeof totalColumnOptions, fallbackFixed: string[]) => {
    const prefs = prefsFor(listKey)
    return visibleColumnPrefs(options, prefs, prefs?.fixed ?? fallbackFixed)
  }
  const updateColumns = (listKey: string) => (next: ListColumnsState) => setColumnPrefs((current) => ({ ...current, [listKey]: next }))

  const totalPrefs = prefsFor('finance.obligations')
  const supplierBillPrefs = prefsFor('finance.obligations.supplier_bills')
  const cardDebtPrefs = prefsFor('finance.obligations.card_debt')
  const loanPrefs = prefsFor('finance.obligations.loans')
  const upcomingPrefs = prefsFor('finance.obligations.upcoming')
  const totalColumns = shownColumns('finance.obligations', totalColumnOptions, ['currency'])
  const supplierBillColumns = shownColumns('finance.obligations.supplier_bills', supplierBillColumnOptions, ['source'])
  const cardDebtColumns = shownColumns('finance.obligations.card_debt', cardDebtColumnOptions, ['source'])
  const loanColumns = shownColumns('finance.obligations.loans', loanColumnOptions, ['source'])
  const upcomingColumns = shownColumns('finance.obligations.upcoming', upcomingColumnOptions, ['source'])
  const scheduledIndex = upcomingColumns.findIndex((column) => column.key === 'scheduled')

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
        {totalPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations" csrf={csrf} columns={totalPrefs} options={totalColumnOptions} fixedKeys={totalPrefs.fixed ?? ['currency']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Debt at cutoff by currency', 'Deuda a la fecha de corte por moneda')}`} panelId="obligations-totals-columns" onColumnsChange={updateColumns('finance.obligations')} />
        </div>}
        <div className="overflow-x-auto"><table className="w-full text-left">
          <thead><tr>{totalColumns.map(column => <th scope="col" key={column.key}>{column.label}</th>)}</tr></thead>
          <tbody>{totalRows.map(row => {
            const cells: Record<string, ReactNode> = {
              currency: row.currency,
              bills: <>{formatExactMinor(row.bills.toString(), row.decimals, locale)} {row.currency}</>,
              cards: <>{formatExactMinor(row.cards.toString(), row.decimals, locale)} {row.currency}</>,
              loans: <>{formatExactMinor(row.loans.toString(), row.decimals, locale)} {row.currency}</>,
              total: <>{formatExactMinor((row.bills + row.cards + row.loans).toString(), row.decimals, locale)} {row.currency}</>,
            }
            return <tr key={row.currency}>{totalColumns.map(column => column.key === 'currency'
              ? <th scope="row" key={column.key}>{cells[column.key]}</th>
              : <td key={column.key}>{cells[column.key]}</td>)}</tr>
          })}</tbody>
        </table></div>
      </section>}
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Supplier bills', 'Facturas de proveedores')}</h2>
        {supplierBillPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.supplier_bills" csrf={csrf} columns={supplierBillPrefs} options={supplierBillColumnOptions} fixedKeys={supplierBillPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Supplier bills', 'Facturas de proveedores')}`} panelId="obligations-supplier-bills-columns" onColumnsChange={updateColumns('finance.obligations.supplier_bills')} />
        </div>}
        {data.supplierBills.length === 0 ? <p>{t('No outstanding supplier bills at this cutoff.', 'No hay facturas de proveedores pendientes en esta fecha de corte.')}</p> : data.supplierBills.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr>{supplierBillColumns.map(column => <th scope="col" key={column.key}>{column.label}</th>)}</tr></thead>
            <tbody>{group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <Link href={sourceLink('payables', item.id, 'record-payment')}>{item.supplierName}{item.documentNumber ? ` · ${item.documentNumber}` : ''}</Link>,
                effectiveOn: item.effectiveOn,
                dueOn: item.dueOn,
                amount: <>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</>,
                status: <><p>{item.settledAfterCutoff ? `${t('Settled after cutoff', 'Saldada después de la fecha de corte')}${item.settledOn ? ` · ${item.settledOn}` : ''}` : item.status === 'overdue' ? t('Overdue', 'Vencida') : t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</>,
              }
              return <tr key={item.id}>{supplierBillColumns.map(column => <td key={column.key}>{cells[column.key]}</td>)}</tr>
            })}</tbody>
          </table></div>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Card debt', 'Deuda de tarjetas')}</h2>
        {cardDebtPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.card_debt" csrf={csrf} columns={cardDebtPrefs} options={cardDebtColumnOptions} fixedKeys={cardDebtPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Card debt', 'Deuda de tarjetas')}`} panelId="obligations-card-debt-columns" onColumnsChange={updateColumns('finance.obligations.card_debt')} />
        </div>}
        {data.cardDebt.length === 0 ? <p>{t('No card debt at this cutoff.', 'No hay deuda de tarjetas en esta fecha de corte.')}</p> : data.cardDebt.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr>{cardDebtColumns.map(column => <th scope="col" key={column.key}>{column.label}</th>)}</tr></thead>
            <tbody>{group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <Link href={sourceLink('cards', item.id, 'record-card-payment')}>{item.name}</Link>,
                effectiveOn: item.effectiveOn,
                amount: <>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</>,
                status: <><p>{t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</>,
              }
              return <tr key={item.id}>{cardDebtColumns.map(column => <td key={column.key}>{cells[column.key]}</td>)}</tr>
            })}</tbody>
          </table></div>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Loans', 'Préstamos')}</h2>
        {loanPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.loans" csrf={csrf} columns={loanPrefs} options={loanColumnOptions} fixedKeys={loanPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Loans', 'Préstamos')}`} panelId="obligations-loans-columns" onColumnsChange={updateColumns('finance.obligations.loans')} />
        </div>}
        {data.loans.length === 0 ? <p>{t('No loans at this cutoff.', 'No hay préstamos en esta fecha de corte.')}</p> : data.loans.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr>{loanColumns.map(column => <th scope="col" key={column.key}>{column.label}</th>)}</tr></thead>
            <tbody>{group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <Link href={sourceLink('debts', item.id, 'record-principal-repayment')}>{item.counterparty}</Link>,
                effectiveOn: item.effectiveOn,
                principal: <>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</>,
                status: <><p>{t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</>,
              }
              return <tr key={item.id}>{loanColumns.map(column => <td key={column.key}>{cells[column.key]}</td>)}</tr>
            })}</tbody>
          </table></div>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Upcoming amounts due', 'Importes próximos a vencer')}</h2>
        <p>{t('Due from', 'Vencen desde')} {data.cutoff} {t('through', 'hasta')} {data.upcomingThrough} ({t('inclusive', 'inclusivo')}). {t('Scheduled payments are shown separately from full principal.', 'Los pagos previstos se muestran por separado del principal total.')}</p>
        {upcomingPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.upcoming" csrf={csrf} columns={upcomingPrefs} options={upcomingColumnOptions} fixedKeys={upcomingPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Upcoming amounts due', 'Importes próximos a vencer')}`} panelId="obligations-upcoming-columns" onColumnsChange={updateColumns('finance.obligations.upcoming')} />
        </div>}
        {data.upcoming.length === 0 ? <p>{t('No amounts due in this window.', 'No hay importes pendientes en esta ventana.')}</p> : data.upcoming.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr>{upcomingColumns.map(column => <th scope="col" key={column.key}>{column.label}</th>)}</tr></thead>
            <tbody>{group.items.map(item => {
              const section = item.kind === 'supplier_bill' ? 'payables' : item.kind === 'card_statement' ? 'cards' : 'debts'
              const anchor = section === 'payables' ? 'record-payment' : section === 'cards' ? 'record-card-payment' : 'record-principal-repayment'
              const cells: Record<string, ReactNode> = {
                dueOn: item.dueOn,
                source: <Link href={sourceLink(section, item.sourceId, anchor)}>{item.name}{item.documentNumber ? ` · ${item.documentNumber}` : ''}{item.reference ? ` · ${item.reference}` : ''}{item.installmentId ? ` · ${t('Installment', 'Cuota')} ${item.installmentId}` : ''}</Link>,
                kind: upcomingKind(item.kind),
                scheduled: <>{formatExactMinor(item.scheduledMinor, group.decimals, locale)} {group.currency}</>,
                principal: <>{formatExactMinor(item.principalMinor, group.decimals, locale)} {group.currency}</>,
              }
              return <tr key={`${item.kind}-${item.sourceId}-${item.installmentId ?? ''}-${item.dueOn}`}>{upcomingColumns.map(column => <td key={column.key}>{cells[column.key]}</td>)}</tr>
            })}</tbody>
            {upcomingColumns.length > 0 && <tfoot><tr>{scheduledIndex > 0 ? <>
              <th scope="row" colSpan={scheduledIndex}>{t('Total scheduled', 'Total previsto')}</th>
              <td key={upcomingColumns[scheduledIndex]!.key}>{formatExactMinor(group.scheduledMinor, group.decimals, locale)} {group.currency}</td>
              {upcomingColumns.slice(scheduledIndex + 1).map(column => <td key={column.key}></td>)}
            </> : <th scope="row" colSpan={upcomingColumns.length}>{t('Total scheduled', 'Total previsto')}: {formatExactMinor(group.scheduledMinor, group.decimals, locale)} {group.currency}</th>}</tr></tfoot>}
          </table></div>
        </section>)}
      </section>
    </>}
  </div>
}

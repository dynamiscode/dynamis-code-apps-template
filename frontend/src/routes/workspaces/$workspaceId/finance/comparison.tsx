import { useEffect, useState } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { z } from 'zod'
import { loadComparison, type ComparisonRow, type ComparisonSource } from '../../../../server/finance-comparison'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { comparisonSearch } from '../../../../components/finance-comparison-return'
import { closingSearch } from '../../../../components/finance-closing-return'
import { InternalLink as Link } from './-internal-link'

const rootApi = getRouteApi('__root__')

const searchSchema = z.object({
  period: z.string().optional().catch(undefined),
  start: z.string().optional().catch(undefined),
  end: z.string().optional().catch(undefined),
  currency: z.string().optional().catch(undefined),
  ...comparisonSearch,
  ...closingSearch,
})

export const Route = createFileRoute('/workspaces/$workspaceId/finance/comparison')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({
    period: search.period ?? 'month', start: search.start ?? '', end: search.end ?? '', currency: search.currency ?? '',
    closingAccount: search.closingAccount ?? '', closingPeriod: search.closingPeriod ?? '', closingStart: search.closingStart ?? '', closingEnd: search.closingEnd ?? '',
  }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { result: { status: 'denied' as const }, currencies: [] as string[], columns: null }
    const [result, columnsResult] = await Promise.all([
      loadComparison({ data: { workspaceId, period: deps.period, start: deps.start, end: deps.end, currency: deps.currency } }),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'finance.comparison' } }),
    ])
    if (result.result.status === 'signed-out' || columnsResult.status === 'signed-out') {
      const search = new URLSearchParams({ period: deps.period, start: deps.start, end: deps.end, currency: deps.currency })
      for (const key of ['closingAccount', 'closingPeriod', 'closingStart', 'closingEnd'] as const) if (deps[key]) search.set(key, deps[key])
      throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/comparison?${search}` })
    }
    if (result.result.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    return { ...result, columns: columnsResult.status === 'ok' ? columnsResult.columns : null }
  },
  component: ComparisonPage,
})

function exactAmount(amount: string, decimals: number, locale: string) {
  const negative = amount.startsWith('-')
  const digits = (negative ? amount.slice(1) : amount).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  return `${negative ? '-' : ''}${whole}${decimals ? `${locale === 'es' ? ',' : '.'}${digits.slice(-decimals)}` : ''}`
}

function sourceKindLabel(kind: string, t: (en: string, es: string) => string) {
  switch (kind) {
    case 'inventory_sale': return t('Sale', 'Venta')
    case 'inventory_sale_correction': return t('Sale reversal', 'Reversión de venta')
    case 'inventory_sale_cost': return t('Inventory cost on sale', 'Costo de inventario al vender')
    case 'inventory_sale_cost_correction': return t('Inventory cost reversal', 'Reversión de costo de inventario')
    case 'inventory_consumption': return t('Non-sale consumption', 'Consumo sin venta')
    case 'inventory_consumption_correction': return t('Consumption correction', 'Corrección de consumo')
    case 'supplier_bill': return t('Supplier bill', 'Factura del proveedor')
    case 'supplier_credit': return t('Supplier credit', 'Crédito del proveedor')
    case 'supplier_credit_correction': return t('Supplier credit correction', 'Corrección de crédito del proveedor')
    case 'card_purchase_credit': return t('Card purchase credit', 'Crédito de compra con tarjeta')
    case 'card_fee': return t('Card fee', 'Comisión de tarjeta')
    case 'card_interest': return t('Card interest', 'Interés de tarjeta')
    case 'provider_fee': return t('Provider fee', 'Comisión del proveedor')
    case 'direct': return t('Account receipt', 'Ingreso en cuenta')
    case 'direct_correction': return t('Receipt reversal', 'Reversión de ingreso')
    case 'payable_payment': return t('Supplier payment', 'Pago a proveedor')
    case 'payable_payment_correction': return t('Payment correction', 'Corrección de pago')
    case 'card_payment': return t('Card payment', 'Pago de tarjeta')
    case 'principal': return t('Principal movement', 'Movimiento de principal')
    case 'principal_correction': return t('Principal correction', 'Corrección de principal')
    case 'provider_settlement': return t('Provider settlement deposit', 'Depósito de liquidación del proveedor')
    case 'provider_refund': return t('Provider refund', 'Reembolso del proveedor')
    default: return kind
  }
}

function ComparisonPage() {
  const { result, currencies, columns: initialColumns } = Route.useLoaderData()
  const search = Route.useSearch()
  const { workspaceId } = Route.useParams()
  const locale = useLocale()
  const workspaceNumber = Number(workspaceId)
  const csrf = rootApi.useLoaderData().csrf
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [initialColumns])
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance`
  const period = search.period ?? 'month'
  const start = search.start ?? ''
  const end = search.end ?? ''
  const currency = (search.currency ?? '').toUpperCase()
  const data = result.status === 'ok' ? result.data : null
  const closingContext = search.closingAccount ? new URLSearchParams({ accountId: search.closingAccount, period: search.closingPeriod ?? 'day', start: search.closingStart ?? '', end: search.closingEnd ?? search.end ?? '' }) : null
  const comparisonContext = new URLSearchParams({ comparisonPeriod: period, comparisonStart: data?.start ?? start, comparisonEnd: data?.end ?? end })
  if (currency) comparisonContext.set('comparisonCurrency', currency)
  if (search.closingAccount) {
    comparisonContext.set('closingAccount', search.closingAccount)
    comparisonContext.set('closingPeriod', search.closingPeriod ?? 'day')
    comparisonContext.set('closingStart', search.closingStart ?? '')
    comparisonContext.set('closingEnd', search.closingEnd ?? '')
  }
  const withComparisonContext = (path: string, anchor = '') => `${path}${path.includes('?') ? '&' : '?'}${comparisonContext}${anchor ? `#${anchor}` : ''}`
  const sourceHref = (source: ComparisonSource) => {
    if (source.kind.startsWith('inventory_sale') || source.kind.startsWith('inventory_consumption')) {
      const query = new URLSearchParams({ entry: source.entryId ?? '' })
      for (const [key, value] of comparisonContext) query.set(key, value)
      const anchor = source.kind.startsWith('inventory_consumption') ? `consumption-${source.id}` : `sale-${source.id}`
      return `/workspaces/${encodeURIComponent(workspaceId)}/catalog?${query}#${anchor}`
    }
    if (source.kind.startsWith('supplier_') || source.kind === 'card_purchase_credit') return withComparisonContext(`${base}/payables/${encodeURIComponent(source.parentId ?? source.id)}`)
    if (source.kind === 'card_fee' || source.kind === 'card_interest') return withComparisonContext(`${base}/cards/${encodeURIComponent(source.parentId ?? source.id)}`)
    if (source.kind === 'provider_fee') return withComparisonContext(`${base}/settlements/${encodeURIComponent(source.parentId ?? source.id)}`)
    if (source.accountId) return withComparisonContext(`${base}/accounts/${encodeURIComponent(source.accountId)}`, `movement-${source.movementId ?? source.id}`)
    return null
  }
  const recognizedRows: { key: 'sales' | 'fixedExpenses' | 'variableExpenses' | 'otherCosts' | 'operatingResult'; label: string }[] = [
    { key: 'sales', label: t('Sales', 'Ventas') },
    { key: 'fixedExpenses', label: t('Fixed expenses', 'Gastos fijos') },
    { key: 'variableExpenses', label: t('Variable expenses', 'Gastos variables') },
    { key: 'otherCosts', label: t('Other costs (inventory cost on sale)', 'Otros costos (costo de inventario al vender)') },
    { key: 'operatingResult', label: t('Operating result', 'Resultado operativo') },
  ]
  const cashRows: { key: 'receipts' | 'payments' | 'net'; label: string }[] = [
    { key: 'receipts', label: t('Receipts', 'Ingresos') },
    { key: 'payments', label: t('Payments (outflows)', 'Pagos (salidas)') },
    { key: 'net', label: t('Net cash flow', 'Flujo neto de efectivo') },
  ]
  const columnOptions = [
    { key: 'label', label: t('Label', 'Etiqueta') },
    { key: 'amount', label: t('Amount', 'Importe') },
    { key: 'sources', label: t('Sources', 'Orígenes') },
  ]
  const visibleColumns = visibleColumnPrefs(columnOptions, columns, columns?.fixed ?? ['label'])
  const error = result.status === 'invalid' ? t('Check the period and dates. Custom ranges require a start date not after the end date.', 'Revisa el período y las fechas. Los intervalos personalizados requieren una fecha inicial que no sea posterior a la final.')
    : result.status === 'denied' ? t('The comparison is unavailable because complete access to its source records cannot be confirmed.', 'La comparación no está disponible porque no se puede confirmar el acceso completo a sus registros de origen.')
    : result.status === 'unresolved' ? t('Historical comparison requires reconciliation or resolution of missing correction dates by an authorized user.', 'La comparación histórica requiere conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')
    : result.status === 'unavailable' ? t('The comparison is unavailable. Try again.', 'La comparación no está disponible. Inténtalo de nuevo.')
    : ''
  const sourceSection = (id: string, title: string, row: ComparisonRow, decimals: number, currencyCode: string) => row.sources.length === 0 ? null : <section key={id} id={id} className="space-y-2">
    <h3 className="font-semibold">{title}</h3>
    <ul className="space-y-2 break-words">{row.sources.map((source, index) => {
      const href = sourceHref(source)
      const label = source.name ? `${sourceKindLabel(source.kind, t)} · ${source.name}` : sourceKindLabel(source.kind, t)
      return <li key={`${source.kind}-${source.id}-${source.currency ?? ''}-${index}`}>
        {href ? <Link href={href}>{label}</Link> : label} · <time dateTime={source.effectiveOn}>{source.effectiveOn}</time> · {exactAmount(source.amountMinor, decimals, locale)} {source.currency ?? currencyCode}
        {source.classification ? ` · ${source.classification === 'fixed' ? t('Fixed', 'Fijo') : t('Variable', 'Variable')}` : ''}
        {source.corrected ? ` · ${t('Corrected or reversal', 'Corregido o reversión')}` : ''}
        {source.reference ? ` · ${source.reference}` : ''}
      </li>
    })}</ul>
  </section>
  const hasData = data?.status === 'available' && data.currencies.some(group => recognizedRows.some(row => group.recognized[row.key].sources.length > 0) || cashRows.some(row => group.cashFlow[row.key].sources.length > 0))
  return <div className="space-y-6">
    <h1 className="text-2xl font-bold">{t('Recognized results and cash flow', 'Resultados reconocidos y flujo de efectivo')}</h1>
    <p>{t('Management-recognized results use effective dates for sales, supplier bills, inventory cost and fees. Actual cash flow uses account receipts and payments on their effective dates and excludes opening balances and internal transfers. Each currency is shown separately and never combined or converted. This comparison is not a certified income statement, tax report or audited financial statement.', 'Los resultados de gestión reconocidos usan fechas efectivas para ventas, facturas de proveedores, costo de inventario y comisiones. El flujo de efectivo real usa cobros y pagos de cuentas en sus fechas efectivas y excluye saldos iniciales y transferencias internas. Cada moneda se muestra por separado y nunca se combina ni convierte. Esta comparación no es un estado de resultados certificado, una declaración fiscal ni un estado financiero auditado.')}</p>
    <p>{t('Later entries or corrections can restate this view; refresh after changes. Cash movement does not by itself verify bank settlement.', 'Los registros o correcciones posteriores pueden modificar esta vista; actualiza tras cambios. El movimiento de efectivo no verifica por sí mismo la liquidación bancaria.')}</p>
    {closingContext ? <p><Link href={`${base}/closing?${closingContext}`}>{t('Back to cash closing', 'Volver al cierre de caja')}</Link></p> : <p><Link href={`${base}/closing?${new URLSearchParams({ period, start, end: data?.end ?? end })}`}>{t('Cash closing', 'Cierre de caja')}</Link></p>}
    <form method="get" className="flex flex-wrap items-end gap-3">
      {closingContext && <><input type="hidden" name="closingAccount" value={search.closingAccount ?? ''} /><input type="hidden" name="closingPeriod" value={search.closingPeriod ?? 'day'} /><input type="hidden" name="closingStart" value={search.closingStart ?? ''} /><input type="hidden" name="closingEnd" value={search.closingEnd ?? ''} /></>}
      <label>{t('Period', 'Período')} <select name="period" defaultValue={period}><option value="day">{t('Day', 'Día')}</option><option value="seven">{t('Trailing seven days', 'Últimos siete días')}</option><option value="fifteen">{t('Trailing fifteen days', 'Últimos quince días')}</option><option value="month">{t('Month to date', 'Mes hasta la fecha')}</option><option value="custom">{t('Custom range', 'Intervalo personalizado')}</option></select></label>
      <label>{t('Start date (custom range only)', 'Fecha inicial (solo intervalo personalizado)')} <input type="date" name="start" defaultValue={start} aria-describedby={result.status === 'invalid' ? 'comparison-error' : undefined} /></label>
      <label>{t('End date', 'Fecha final')} <input type="date" name="end" defaultValue={end || data?.end || ''} aria-describedby={result.status === 'invalid' ? 'comparison-error' : undefined} /></label>
      <label>{t('Currency', 'Moneda')} <select name="currency" defaultValue={currency}><option value="">{t('All currencies', 'Todas las monedas')}</option>{currencies.map(code => <option key={code} value={code}>{code}</option>)}</select></label>
      <button className={buttonVariants()} type="submit">{t('Show comparison', 'Mostrar comparación')}</button>
    </form>
    <p>{t('Leave the end date empty to use today in the workspace time zone. For a custom range, enter a start date. Period and currency are preserved when returning from source records.', 'Deja la fecha final vacía para usar hoy en la zona horaria del espacio. Para un intervalo personalizado, introduce una fecha inicial. El período y la moneda se conservan al volver de los registros de origen.')}</p>
    {error && <p id="comparison-error" role="alert">{error}</p>}
    {data && data.status === 'restricted' && <p role="alert">{t('Access limited. Recognized results and cash flow are hidden because complete access to every source record cannot be confirmed.', 'Acceso limitado. Los resultados reconocidos y el flujo de efectivo están ocultos porque no se puede confirmar el acceso completo a cada registro de origen.')}</p>}
    {data && data.status === 'unresolved' && <p role="alert">{t('Historical comparison requires reconciliation or resolution of missing source dates by an authorized user. Totals are withheld.', 'La comparación histórica requiere conciliación o que una persona autorizada resuelva las fechas de origen faltantes. Los totales se ocultan.')}</p>}
    {data && data.status === 'available' && <>
      <p>{t('Period', 'Período')}: <time dateTime={data.start}>{data.start}</time> – <time dateTime={data.end}>{data.end}</time> ({t('inclusive, workspace-local dates', 'fechas locales del espacio, inclusivas')}){data.currency ? ` · ${data.currency}` : ''}. {t('Results may be stale after later changes; refresh to update.', 'Los resultados pueden quedar desactualizados tras cambios posteriores; actualiza para verlos.')}</p>
      {!hasData && <p role="status">{t('No recognized results or cash movement for this period and currency.', 'No hay resultados reconocidos ni movimiento de efectivo para este período y moneda.')}</p>}
      {hasData && columns ? (
        <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector
            workspaceId={workspaceNumber}
            listKey="finance.comparison"
            csrf={csrf}
            columns={columns}
            options={columnOptions}
            fixedKeys={['label']}
            locale={locale}
            panelId="finance-comparison-columns"
            onColumnsChange={setColumns}
          />
        </div>
      ) : null}
      {(data.currencies ?? []).map(group => {
        const recognizedEmpty = recognizedRows.every(row => group.recognized[row.key].sources.length === 0)
        const cashEmpty = cashRows.every(row => group.cashFlow[row.key].sources.length === 0)
        return <section key={group.currency} className="space-y-5" aria-labelledby={`comparison-${group.currency}`}>
          <h2 id={`comparison-${group.currency}`} className="text-xl font-semibold">{group.currency}</h2>
          <section className="space-y-3" aria-labelledby={`recognized-${group.currency}`}>
            <h3 id={`recognized-${group.currency}`} className="text-lg font-semibold">{t('Recognized results', 'Resultados reconocidos')}</h3>
            <p>{t('Management recognition by effective date. Inventory purchases remain assets until sale or non-sale consumption recognizes cost; card-funded expenses are recognized without an immediate bank payment.', 'Reconocimiento de gestión por fecha efectiva. Las compras de inventario permanecen como activos hasta que la venta o el consumo sin venta reconoce el costo; los gastos con tarjeta se reconocen sin un pago bancario inmediato.')}</p>
            {recognizedEmpty ? <p>{t('No recognized sales or expenses in this period.', 'No hay ventas ni gastos reconocidos en este período.')}</p> : <>
              <div className="overflow-x-auto"><table className="w-full text-left">
                <thead><tr>{visibleColumns.map((column) => <th scope="col" key={column.key}>{column.key === 'label' ? t('Recognized result', 'Resultado reconocido') : column.label}</th>)}</tr></thead>
                <tbody>{recognizedRows.map(row => {
                  const value = group.recognized[row.key]
                  return <tr key={row.key}>{visibleColumns.map((column) => column.key === 'label'
                    ? <th scope="row" key={column.key}>{row.label}</th>
                    : column.key === 'amount'
                      ? <td key={column.key}>{exactAmount(value.amountMinor, group.decimals, locale)} {group.currency}</td>
                      : <td key={column.key}>{value.sources.length > 0 ? <a href={`#recognized-${group.currency}-${row.key}-sources`}>{t('View sources', 'Ver orígenes')}</a> : t('None', 'Ninguno')}</td>)}</tr>
                })}</tbody>
              </table></div>
              {recognizedRows.map(row => sourceSection(`recognized-${group.currency}-${row.key}-sources`, `${row.label} — ${t('sources', 'orígenes')}`, group.recognized[row.key], group.decimals, group.currency))}
            </>}
          </section>
          <section className="space-y-3" aria-labelledby={`cash-${group.currency}`}>
            <h3 id={`cash-${group.currency}`} className="text-lg font-semibold">{t('Actual cash flow', 'Flujo de efectivo real')}</h3>
            <p>{t('Actual account receipts and payments by effective date. Internal transfers and opening balances are excluded; payments are shown as signed outflows. These figures are separate from recognized results.', 'Cobros y pagos reales de cuentas por fecha efectiva. Las transferencias internas y los saldos iniciales se excluyen; los pagos se muestran como salidas con signo. Estas cifras son independientes de los resultados reconocidos.')}</p>
            {cashEmpty ? <p>{t('No actual account receipts or payments in this period.', 'No hay cobros ni pagos reales de cuentas en este período.')}</p> : <>
              <div className="overflow-x-auto"><table className="w-full text-left">
                <thead><tr>{visibleColumns.map((column) => <th scope="col" key={column.key}>{column.key === 'label' ? t('Actual cash flow', 'Flujo de efectivo real') : column.label}</th>)}</tr></thead>
                <tbody>{cashRows.map(row => {
                  const value = group.cashFlow[row.key]
                  return <tr key={row.key}>{visibleColumns.map((column) => column.key === 'label'
                    ? <th scope="row" key={column.key}>{row.label}</th>
                    : column.key === 'amount'
                      ? <td key={column.key}>{exactAmount(value.amountMinor, group.decimals, locale)} {group.currency}</td>
                      : <td key={column.key}>{value.sources.length > 0 ? <a href={`#cash-${group.currency}-${row.key}-sources`}>{t('View sources', 'Ver orígenes')}</a> : t('None', 'Ninguno')}</td>)}</tr>
                })}</tbody>
              </table></div>
              {cashRows.map(row => sourceSection(`cash-${group.currency}-${row.key}-sources`, `${row.label} — ${t('sources', 'orígenes')}`, group.cashFlow[row.key], group.decimals, group.currency))}
            </>}
          </section>
        </section>
      })}
    </>}
  </div>
}

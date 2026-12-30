import { NATIVE_FIELD_CLASS } from '../../../../lib/app-form'
import { REPORT_FILTERS, ReportDates, ReportTable } from '../../../../components/FinanceReportTable'
import { useEffect, useState } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { z } from 'zod'
import { loadClosing } from '../../../../server/finance-closing'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { formatTime, useLocale } from '../../../../lib/locale'
import { sourceKindLabel } from '../../../../lib/finance-source'
import { buttonVariants } from '../../../../components/ui/button'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { InternalLink as Link } from './-internal-link'

const rootApi = getRouteApi('__root__')

const searchSchema = z.object({ accountId: z.union([z.string(), z.number().int().safe()]).transform(String).optional().catch(undefined), period: z.string().optional().catch(undefined), start: z.string().optional().catch(undefined), end: z.string().optional().catch(undefined) })
export const Route = createFileRoute('/workspaces/$workspaceId/finance/closing')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({ accountId: search.accountId ?? '', period: search.period ?? 'day', start: search.start ?? '', end: search.end ?? '' }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { accounts: { status: 'denied' as const }, report: null, columns: null }
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/closing?${new URLSearchParams(deps)}`
    const [result, columnsResult] = await Promise.all([
      loadClosing({ data: { workspaceId, ...deps } }),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'finance.closing' } }),
    ])
    if (result.accounts.status === 'signed-out' || result.report?.status === 'signed-out' || columnsResult.status === 'signed-out') throwSignedOut({ returnTo })
    if (result.report?.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    return { ...result, columns: columnsResult.status === 'ok' ? columnsResult.columns : null }
  },
  component: ClosingPage,
})

function exactAmount(amount: string, decimals: number, locale: string) {
  const negative = amount.startsWith('-')
  const digits = (negative ? amount.slice(1) : amount).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  return `${negative ? '-' : ''}${whole}${decimals ? `${locale === 'es' ? ',' : '.'}${digits.slice(-decimals)}` : ''}`
}

function ClosingPage() {
  const { accounts, report, columns: initialColumns } = Route.useLoaderData()
  const search = Route.useSearch()
  const { workspaceId } = Route.useParams()
  const locale = useLocale()
  const workspaceNumber = Number(workspaceId)
  const csrf = rootApi.useLoaderData().csrf
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [initialColumns])
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance`
  const data = report?.status === 'ok' ? report.data : null
  const accountId = search.accountId ?? ''
  const period = search.period ?? 'day'
  const start = search.start ?? ''
  const end = search.end ?? ''
  const context = new URLSearchParams({ closingAccount: accountId, closingPeriod: period, closingStart: start, closingEnd: data?.end ?? end })
  const accountLink = `${base}/accounts/${encodeURIComponent(accountId)}?${context}`
  const rows = data ? [
    { key: 'opening', label: t('Opening balance', 'Saldo inicial'), row: data.opening },
    { key: 'receipts', label: t('Receipts', 'Ingresos'), row: data.receipts },
    { key: 'payments', label: t('Payments', 'Pagos'), row: data.payments },
    { key: 'transfers', label: t('Transfers', 'Transferencias'), row: data.transfers },
    { key: 'closing', label: t('Closing balance', 'Saldo de cierre'), row: data.closing },
  ] : []
  const columnOptions = [
    { key: 'label', label: t('Cash movement', 'Movimiento de caja') },
    { key: 'amount', label: t('Amount', 'Importe') },
    { key: 'sources', label: t('Sources', 'Orígenes') },
  ]
  const visibleColumns = visibleColumnPrefs(columnOptions, columns, columns?.fixed ?? ['label'])
  const [exporting, setExporting] = useState(false)
  const [failed, setFailed] = useState(false)
  async function download() {
    if (!data || exporting) return
    setExporting(true)
    setFailed(false)
    try {
      const fresh = await loadClosing({ data: { workspaceId: Number(workspaceId), accountId, period, start, end: data.end } })
      if (fresh.report?.status !== 'ok' || JSON.stringify(fresh.report.data) !== JSON.stringify(data)) throw new Error()
      const { default: write } = await import('write-excel-file/browser')
      const amount = (minor: string) => exactAmount(minor, data.decimals, locale)
      await write([{
        sheet: t('Cash closing', 'Cierre de caja'),
        columns: [30, 18, 24, 48].map(width => ({ width })),
        data: [
          [data.account.name, data.start, data.end, data.account.currency],
          [t('Cash movement', 'Movimiento de caja'), t('Date', 'Fecha'), t('Amount', 'Importe'), t('Source', 'Origen')],
          ...rows.flatMap(({ label, row }) => [
            [label, '', amount(row.amountMinor), ''],
            ...row.sources.map(item => ['', item.effectiveOn, amount(item.amountMinor), item.description || item.sourceType]),
          ]),
        ],
      }]).toFile('cierre-' + data.end + '.xlsx')
    } catch {
      setFailed(true)
    } finally {
      setExporting(false)
    }
  }
  return <div className="min-w-0 space-y-4 [overflow-wrap:anywhere]">
    <h1 className="text-2xl font-bold">{t('Cash closing', 'Cierre de caja')}</h1>
    {data && <section>
      <h2 className="text-xl font-semibold">{data.account.name} · {data.account.currency}</h2>
      <p><time dateTime={data.start}>{data.start}</time> – <time dateTime={data.end}>{data.end}</time></p>
      {visibleColumns.some(column => column.key === 'amount') && <p className="mt-2">
        {t('Closing balance', 'Saldo de cierre')}
        <strong className="block text-xl tabular-nums">{exactAmount(data.closing.amountMinor, data.decimals, locale)} {data.account.currency}</strong>
      </p>}
    </section>}
    {accounts.status !== 'ok' ? <p role="alert">{accounts.status === 'unresolved' ? t('Account balances require reconciliation before closing is available. Ask an authorized user to review the affected collections.', 'Los saldos de las cuentas requieren conciliación antes de poder ver el cierre. Pide a una persona autorizada que revise los cobros afectados.') : t('Accounts are unavailable or you do not have access. Refresh to try again.', 'Las cuentas no están disponibles o no tienes acceso. Actualiza para reintentar.')}</p> : <>
      {accounts.data.accounts.length === 0 ? <p>{t('No accounts are available. Create an account to view a closing.', 'No hay cuentas disponibles. Crea una cuenta para ver un cierre.')} <Link href={`${base}/accounts`}>{t('View accounts', 'Ver cuentas')}</Link></p> : <form method="get" className={REPORT_FILTERS}>
        <label>{t('Account', 'Cuenta')} <select className={NATIVE_FIELD_CLASS} name="accountId" defaultValue={accountId} required aria-describedby={report?.status === 'invalid' ? 'closing-error' : undefined}><option value="">{t('Select an account', 'Selecciona una cuenta')}</option>{accounts.data.accounts.map(account => <option key={account.id} value={account.id}>{account.name} ({account.currency}){account.archived ? ` — ${t('Archived', 'Archivada')}` : ''}</option>)}</select></label>
        <ReportDates key={JSON.stringify([period, start, end, data?.end])} period={period} start={start} end={end || data?.end || ''} error={report?.status === 'invalid' ? 'closing-error' : undefined} />
        <button className={buttonVariants()} type="submit">{t('Show closing', 'Mostrar cierre')}</button>
      </form>}
      <p className="text-sm">{t('Dates are inclusive. Leave the end date blank for today in the workspace time zone.', 'Se incluyen ambas fechas. Deja la fecha final vacía para usar hoy en la zona horaria del espacio.')}</p>
    </>}
    {report?.status === 'invalid' && <p id="closing-error" role="alert">{t('Check the account and dates. The start must not be after the end or before the account opening date; custom ranges require a start date.', 'Revisa la cuenta y las fechas. El inicio no puede ser posterior al final ni anterior a la apertura de la cuenta; los intervalos personalizados requieren fecha inicial.')}</p>}
    {report?.status === 'denied' && <p role="alert">{t('The closing is unavailable because access to its account or source records cannot be confirmed.', 'El cierre no está disponible porque no se puede confirmar el acceso a la cuenta o sus registros de origen.')}</p>}
    {report?.status === 'unresolved' && <p role="alert">{t('Historical closing requires reconciliation or resolution of missing correction dates by an authorized user.', 'El cierre histórico requiere conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')}</p>}
    {report?.status === 'unavailable' && <p role="alert">{t('Cash closing is unavailable. Refresh to try again.', 'El cierre de caja no está disponible. Actualiza para reintentar.')}</p>}
    {data && <>
      <button type="button" className={buttonVariants({variant:'outline', className: 'h-auto whitespace-normal'})} disabled={exporting} onClick={() => void download()}>{t('Export cash movements to Excel', 'Exportar movimientos de caja a Excel')}</button>
      {failed && <p role="alert">{t('Unable to verify this closing. Refresh and try again.', 'No pudimos verificar este cierre. Actualiza e inténtalo de nuevo.')}</p>}
      <p><Link href={`${base}/reports?${new URLSearchParams({ report: 'ledger-movements', accountId, from: data.start, to: data.end })}&${context}`}>{t('View ledger for this period', 'Ver libro de este período')}</Link></p>
      <p><Link href={`${base}/comparison?${new URLSearchParams({ period, start: data.start, end: data.end, currency: data.account.currency, closingAccount: accountId, closingPeriod: period, closingStart: start, closingEnd: data.end })}`}>{t('Compare recognized results and cash flow', 'Comparar resultados reconocidos y flujo de efectivo')}</Link></p>
      <details className="text-sm">
        <summary className="cursor-pointer underline">{t('How to read this closing', 'Cómo leer el cierre')}</summary>
        <p>{t('This historical view uses effective dates. Later entries or corrections can restate it; refresh after changes. It does not verify bank settlement.', 'Esta vista histórica usa fechas efectivas. Los registros o correcciones posteriores pueden modificarla; actualiza tras cambios. No verifica la liquidación bancaria.')}</p>
        <p>{t('Transfers affect each account in opposite directions and are not receipts or payments in combined cash flow.', 'Las transferencias afectan las cuentas en sentidos opuestos y no son ingresos ni pagos en el flujo de caja combinado.')}</p>
      </details>
      {columns && <div className="flex flex-wrap items-center gap-2">
        <ServerColumnSelector
          workspaceId={workspaceNumber}
          listKey="finance.closing"
          csrf={csrf}
          columns={columns}
          options={columnOptions}
          fixedKeys={['label']}
          locale={locale}
          panelId="finance-closing-columns"
          onColumnsChange={setColumns}
        />
      </div>}
      <ReportTable name={t('Cash closing', 'Cierre de caja')} columns={visibleColumns}
        rows={rows.map(({ key, label, row }) => ({
          key, label, total: key === 'closing',
          amount: `${exactAmount(row.amountMinor, data.decimals, locale)} ${data.account.currency}`,
          anchor: key === 'opening' || row.sources.length ? `${key}-sources` : undefined,
        }))} />
      {rows.filter(({ key, row }) => key === 'opening' || row.sources.length > 0).map(({ key, label, row }) =>
        <section tabIndex={-1} id={`${key}-sources`} key={key} className="space-y-3">
          <h2 className="text-xl font-semibold">{label}</h2>
          {key === 'opening' && <p>{t('Account opening', 'Apertura de cuenta')}: <Link href={accountLink}>{data.account.openingOn} · {data.account.openingReference}</Link></p>}
          {row.sources.length > 0 && <ul className="space-y-2">{row.sources.map(source =>
            <li key={source.id}>
              <Link className="underline" href={`${accountLink}#movement-${encodeURIComponent(source.id)}`}>{source.description || sourceKindLabel(source.sourceType, t)}</Link>
              {' · '}{source.effectiveOn} · {exactAmount(source.amountMinor, data.decimals, locale)} {data.account.currency}
              {source.corrected && ` · ${t('Corrected', 'Corregido')}`}
              <div className="text-sm">{t('Recorded', 'Registrado')}: <time dateTime={source.createdAt}>{formatTime(locale, source.createdAt)}</time></div>
            </li>
          )}</ul>}
        </section>
      )}
      <section className="space-y-4"><h2 className="text-xl font-semibold">{t('Workspace-wide obligations at cutoff', 'Obligaciones de todo el espacio al cierre')}</h2><p>{t('These are separate from account cash movements and describe the historical cutoff, not necessarily current settlement.', 'Son independientes de los movimientos de caja de la cuenta y describen el cierre histórico, no necesariamente la liquidación actual.')}</p>
        {data.obligations.status === 'unresolved' ? <p>{t('Historical obligations require reconciliation or resolution of missing correction dates by an authorized user.', 'Las obligaciones históricas requieren conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')}</p> : data.obligations.status !== 'available' ? <p>{t('Obligations are unavailable because complete access cannot be confirmed.', 'Las obligaciones no están disponibles porque no se puede confirmar el acceso completo.')}</p> : data.obligations.currencies.length === 0 ? <p>{t('No pending records at cutoff.', 'No hay registros pendientes al cierre.')}</p> : data.obligations.currencies.map(group => <section key={group.currency} className="space-y-3"><h3 className="font-semibold">{group.currency}</h3>{([{ key: 'receivables', title: t('Pending receivables', 'Cuentas por cobrar pendientes'), row: group.receivables }, { key: 'payables', title: t('Pending supplier bills', 'Facturas de proveedores pendientes'), row: group.payables }] as const).map(({ key, title, row }) => <section key={key}><h4 className="font-semibold">{title}</h4><p>{exactAmount(row.amountMinor, group.decimals, locale)} {group.currency}</p>{row.sources.length === 0 ? <p>{t('No pending records at cutoff.', 'No hay registros pendientes al cierre.')}</p> : <ul>{row.sources.map(source => <li key={source.id}><Link href={`${base}/${key}/${encodeURIComponent(source.id)}?${context}`}>{source.name}{source.documentNumber ? ` · ${source.documentNumber}` : ''}</Link> · {source.date} · {exactAmount(source.amountMinor, group.decimals, locale)} {group.currency}</li>)}</ul>}</section>)}</section>)}
      </section>
    </>}
  </div>
}

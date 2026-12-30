import { useEffect, useState } from 'react'
import { createFileRoute, defer, getRouteApi } from '@tanstack/react-router'
import { reportLabel, reportTime, reportValue, translatedColumns } from './-report-labels'
import { z } from 'zod'
import { loadClosing } from '../../../../server/finance-closing'
import { ClosingReturn, closingSearch } from '../../../../components/finance-closing-return'
import { loadFinanceReport } from '../../../../server/finance-reports'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { normalizeDeferredRedirect } from '../../../../lib/deferred-redirect'
import { useLocale } from '../../../../lib/locale'
import { ResponsiveRow, ResponsiveTable } from '../../../../components/ResponsiveTable'
import { buttonVariants } from '../../../../components/ui/button'
import { DeferredSection } from '../../../../components/DeferredSection'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { NATIVE_FIELD_CLASS } from '../../../../lib/app-form'
import { formLabelClass } from '../../../../lib/table-classes'
import { InternalLink as Link } from './-internal-link'

const textParam = z.string().optional().catch(undefined)
const searchSchema = z.object({
  ...closingSearch,
  report: textParam,
  from: textParam,
  to: textParam,
  accountId: textParam,
  cutoff: textParam,
  period: textParam,
  start: textParam,
  end: textParam,
  support: textParam,
  order: textParam,
  page: z.coerce.number().int().min(1).max(10000).optional().catch(undefined),
  exportError: textParam,
  source: z.string().max(256).optional().catch(undefined),
})
type Search = z.infer<typeof searchSchema>
type ReportKey = 'payments' | 'expenses' | 'upcoming-obligations' | 'supplier-bills' | 'ledger-movements' | 'cash-closing' | 'current-inventory'
const REPORT_KEYS: Record<string, ReportKey> = {
  payments: 'payments', expenses: 'expenses', 'upcoming-obligations': 'upcoming-obligations', 'supplier-bills': 'supplier-bills',
  'ledger-movements': 'ledger-movements', 'cash-closing': 'cash-closing', 'current-inventory': 'current-inventory',
}
const PAGE_SIZE = 50
const rootApi = getRouteApi('__root__')
type ReportAccount = { id: string; name: string; currency: string; archived: boolean }
type ColumnPrefsByList = Record<string, ListColumnsState | null>
const REPORT_FIXED: Record<ReportKey, string[]> = {
  payments: ['sourceId'],
  expenses: ['sourceId'],
  'upcoming-obligations': ['sourceId'],
  'supplier-bills': ['sourceId'],
  'ledger-movements': ['movementId'],
  'cash-closing': ['accountId'],
  'current-inventory': ['entryId'],
}

function loadReportAccounts(workspaceId: number, returnTo: string): Promise<ReportAccount[]> {
  return loadClosing({ data: { workspaceId, accountId: '', period: 'day', start: '', end: '' } }).then(closing => {
    if (closing.accounts.status === 'signed-out') throwSignedOut({ returnTo })
    if (closing.accounts.status !== 'ok') throw new Error('Accounts unavailable')
    return closing.accounts.data.accounts.map(account => ({ id: account.id, name: account.name, currency: account.currency, archived: account.archived }))
  })
}

function reportQuery(search: Search, report: string, includePage = false): string {
  const params = new URLSearchParams()
  if (['payments', 'expenses', 'supplier-bills', 'ledger-movements'].includes(report)) {
    if (search.from) params.set('from', search.from)
    if (search.to) params.set('to', search.to)
  }
  if (report === 'upcoming-obligations' && search.cutoff) params.set('cutoff', search.cutoff)
  if (report === 'cash-closing') {
    if (search.accountId) params.set('accountId', search.accountId)
    if (search.period) params.set('period', search.period)
    if (search.start) params.set('start', search.start)
    if (search.end) params.set('end', search.end)
  }
  if (['payments', 'ledger-movements'].includes(report) && search.accountId) params.set('accountId', search.accountId)
  if (report === 'expenses' && search.support) params.set('support', search.support)
  if (report !== 'cash-closing' && search.order) params.set('order', search.order)
  if (includePage && (search.page ?? 1) > 1) params.set('page', String(search.page))
  return params.toString()
}

// Keep the original closing separate from editable filters and CSV requests.
function closingOrigin(search: Search): Record<string, string> {
  if (search.report !== 'ledger-movements' || !search.closingAccount) return {}
  return {
    closingAccount: search.closingAccount,
    closingPeriod: search.closingPeriod ?? 'day',
    closingStart: search.closingStart ?? '',
    closingEnd: search.closingEnd ?? '',
  }
}

function reportKey(search: Search): ReportKey {
  const key = search.report ?? ''
  return Object.prototype.hasOwnProperty.call(REPORT_KEYS, key) ? REPORT_KEYS[key] : 'payments'
}

export const Route = createFileRoute('/workspaces/$workspaceId/finance/reports')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => {
    const report = reportKey(search)
    const returnQuery = new URLSearchParams(reportQuery(search, report, true))
    for (const [key, value] of Object.entries(closingOrigin(search))) returnQuery.set(key, value)
    return { report, query: reportQuery(search, report), returnQuery: returnQuery.toString() }
  },
  staleTime: 0,
  loader: async ({ params, deps, context }) => {
    const workspaceId = Number(params.workspaceId)
    const fallbackLocale = context?.locale === 'es' ? 'es' : 'en'
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, accounts: defer(normalizeDeferredRedirect(Promise.resolve([] as ReportAccount[]))), locale: fallbackLocale, columns: {} as ColumnPrefsByList }
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/reports?${new URLSearchParams({ report: deps.report, ...(deps.returnQuery ? Object.fromEntries(new URLSearchParams(deps.returnQuery)) : {}) })}`
    const listKey = `finance.reports.${deps.report}`
    const [result, columnsResult] = await Promise.all([
      loadFinanceReport({ data: { workspaceId, report: deps.report, query: deps.query } }),
      loadWorkspaceListColumns({ data: { workspaceId, list: listKey } }),
    ])
    if (result.status === 'signed-out' || columnsResult.status === 'signed-out') throwSignedOut({ returnTo })
    const accounts = result.status !== 'denied' && ['payments', 'ledger-movements', 'cash-closing'].includes(deps.report)
      ? defer(normalizeDeferredRedirect(loadReportAccounts(workspaceId, returnTo)))
      : defer(normalizeDeferredRedirect(Promise.resolve([] as ReportAccount[])))
    const locale = result.status === 'ok' ? result.data.locale : fallbackLocale
    let columns: ColumnPrefsByList = {}
    if (result.status === 'ok') {
      if (columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
      columns = { [listKey]: { visible: columnsResult.columns.visible ?? {}, order: columnsResult.columns.order ?? [], fixed: columnsResult.columns.fixed } }
    }
    return { ...result, accounts, locale, columns }
  },
  component: ReportsPage,
})

function ReportsPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const locale = useLocale()
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const report = reportKey(search)
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance/reports`
  const rootData = rootApi.useLoaderData()
  const workspace = rootData?.shell?.currentWorkspace
  const csrf = rootData?.csrf ?? null
  const [columnPrefs, setColumnPrefs] = useState<ColumnPrefsByList>(result.columns)
  useEffect(() => { setColumnPrefs(result.columns) }, [result.columns])
  const permissions = new Set(workspace?.permissions ?? [])
  const canAll = (...required: string[]) => required.every((permission) => permissions.has(permission))
  const reportAllowed = (kind: ReportKey) => {
    switch (kind) {
      case 'payments': return canAll('finance_accounts:read', 'currencies:read')
      case 'expenses':
      case 'supplier-bills': return canAll('payables:read', 'suppliers:read', 'currencies:read', 'expense_categories:read')
      case 'upcoming-obligations': return canAll('finance_accounts:read', 'payables:read', 'suppliers:read', 'currencies:read', 'expense_categories:read')
      case 'ledger-movements':
      case 'cash-closing': return permissions.has('finance_accounts:read')
      case 'current-inventory': return canAll('inventory:read', 'catalog_entries:read', 'prices:read', 'currencies:read')
    }
  }
  const activeKey = report
  const allTabs: { key: string; report: ReportKey; label: string }[] = [
    { key: 'payments', report: 'payments', label: t('Payments', 'Pagos') },
    { key: 'expenses', report: 'expenses', label: t('Expenses', 'Gastos') },
    { key: 'upcoming-obligations', report: 'upcoming-obligations', label: t('Upcoming obligations', 'Obligaciones próximas') },
    { key: 'supplier-bills', report: 'supplier-bills', label: t('Supplier bills', 'Facturas de proveedores') },
    { key: 'ledger-movements', report: 'ledger-movements', label: t('Ledger movements', 'Movimientos del libro') },
    { key: 'cash-closing', report: 'cash-closing', label: t('Cash closing', 'Cierre de caja') },
    { key: 'current-inventory', report: 'current-inventory', label: t('Current inventory', 'Existencias actuales') },
  ]
  const tabs = allTabs.filter((tab) => reportAllowed(tab.report))
  const tabHref = (tab: typeof tabs[number]) => {
    const params = new URLSearchParams({ report: tab.report })
    return `${base}?${params}`
  }
  const origin = closingOrigin(search)
  const returnParams = new URLSearchParams({ report, ...origin })
  if (report === 'expenses' && search.support) returnParams.set('support', search.support)
  for (const [key, value] of new URLSearchParams(reportQuery(search, report, true))) returnParams.set(key, value)
  const returnPath = `${base}?${returnParams}`
  const downloadQuery = new URLSearchParams(reportQuery(search, report, true))
  downloadQuery.set('report', report)
  const downloadHref = `/workspaces/${encodeURIComponent(workspaceId)}/finance/reports/download?${downloadQuery}`
  const exportError = search.exportError
  const exportMessage = exportError === 'denied' ? t('The CSV export is unavailable because access changed or the source records cannot be confirmed. No file was downloaded.', 'La descarga CSV no está disponible porque cambió el acceso o no se pueden confirmar los registros de origen. No se descargó ningún archivo.')
    : exportError === 'limit' ? t('The CSV export exceeds the 10,000-row or 10 MiB limit. Narrow the filters; no partial file was returned.', 'La descarga CSV supera el límite de 10.000 filas o 10 MiB. Acota los filtros; no se devolvió un archivo parcial.')
    : exportError === 'invalid' ? t('Check the report filters before downloading CSV.', 'Revisa los filtros del informe antes de descargar el CSV.')
    : exportError === 'unresolved' ? t('The CSV export is unavailable until the report sources are resolved safely. No file was downloaded and no complete export is claimed.', 'La descarga CSV no está disponible hasta resolver los orígenes del informe de forma segura. No se descargó ningún archivo ni se afirma una exportación completa.')
    : exportError === 'conflict' ? t('The CSV export is unavailable because the report conflicts with its source records. No file was downloaded and no complete export is claimed.', 'La descarga CSV no está disponible porque el informe entra en conflicto con sus registros de origen. No se descargó ningún archivo ni se afirma una exportación completa.')
    : exportError ? t('The CSV export failed. No file was downloaded and no complete export is claimed.', 'La descarga CSV falló. No se descargó ningún archivo ni se afirma una exportación completa.') : ''
  const accounts = result.accounts
  const failureMessage = result.status === 'denied' ? t('Access limited. This report is unavailable because current access to its source records cannot be confirmed.', 'Acceso limitado. Este informe no está disponible porque no se puede confirmar el acceso actual a sus registros de origen.')
    : result.status === 'conflict' ? t('The report is unavailable until its sources are resolved safely, or the filters exceed the 10,000-row limit. Narrow the filters and try again.', 'El informe no está disponible hasta resolver sus orígenes de forma segura, o los filtros superan el límite de 10.000 filas. Acota los filtros e inténtalo de nuevo.')
    : result.status === 'invalid' ? t('Check the dates, account and ordering filters.', 'Revisa las fechas, la cuenta y los filtros de orden.')
    : result.status === 'unavailable' ? t('The report is unavailable. Try again.', 'El informe no está disponible. Inténtalo de nuevo.') : ''
  const data = result.status === 'ok' ? result.data : null
  const pageCount = data ? Math.max(1, Math.ceil(data.totalRows / PAGE_SIZE)) : 1
  const page = Math.min(pageCount, Math.max(1, search.page ?? 1))
  const start = (page - 1) * PAGE_SIZE
  const pageRows = data ? data.rows.slice(start, start + PAGE_SIZE) : []
  const listKey = `finance.reports.${report}`
  const reportPrefs = columnPrefs[listKey] ?? result.columns[listKey] ?? null
  const reportColumnOptions = data?.columns.map(({ key }) => ({ key, label: reportLabel(key, locale) })) ?? []
  const visibleReportColumns = visibleColumnPrefs(reportColumnOptions, reportPrefs, reportPrefs?.fixed ?? REPORT_FIXED[report])
  const columnIndexByKey = new Map(data ? data.columns.map((column, index) => [column.key, index] as const) : [])
  useEffect(() => {
    if (!search.source) return
    const source = document.getElementById(`report-source-${search.source}`)
    const target = source ?? document.getElementById('report-scope-heading') ?? document.getElementById('reports-heading')
    target?.focus()
  }, [search.source])

  const pageHref = (next: number) => {
    const params = new URLSearchParams(returnParams)
    params.delete('page')
    if (next > 1) params.set('page', String(next))
    return `${base}?${params}`
  }
  const field = NATIVE_FIELD_CLASS
  const orderOptions = (() => {
    switch (report) {
      case 'payments': return [['date_asc', t('Date ascending', 'Fecha ascendente')], ['date_desc', t('Date descending', 'Fecha descendente')], ['amount_desc', t('Amount descending', 'Importe descendente')], ['amount_asc', t('Amount ascending', 'Importe ascendente')], ['source_asc', t('Source ascending', 'Origen ascendente')]]
      case 'expenses': return [['date_asc', t('Date ascending', 'Fecha ascendente')], ['date_desc', t('Date descending', 'Fecha descendente')], ['amount_desc', t('Amount descending', 'Importe descendente')], ['amount_asc', t('Amount ascending', 'Importe ascendente')], ['classification_asc', t('Classification', 'Clasificación')]]
      case 'upcoming-obligations': return [['due_asc', t('Due date ascending', 'Vencimiento ascendente')], ['due_desc', t('Due date descending', 'Vencimiento descendente')], ['amount_desc', t('Scheduled amount descending', 'Importe previsto descendente')]]
      case 'supplier-bills': return [['effective_asc', t('Effective date ascending', 'Fecha efectiva ascendente')], ['effective_desc', t('Effective date descending', 'Fecha efectiva descendente')], ['due_asc', t('Due date ascending', 'Vencimiento ascendente')], ['due_desc', t('Due date descending', 'Vencimiento descendente')], ['amount_desc', t('Amount descending', 'Importe descendente')]]
      case 'ledger-movements': return [['date_asc', t('Date ascending', 'Fecha ascendente')], ['date_desc', t('Date descending', 'Fecha descendente')], ['amount_desc', t('Amount descending', 'Importe descendente')], ['amount_asc', t('Amount ascending', 'Importe ascendente')]]
      case 'current-inventory': return [['name_asc', t('Name ascending', 'Nombre ascendente')], ['name_desc', t('Name descending', 'Nombre descendente')], ['quantity_asc', t('Quantity ascending', 'Cantidad ascendente')], ['quantity_desc', t('Quantity descending', 'Cantidad descendente')], ['total_cost_asc', t('Total cost ascending', 'Costo total ascendente')], ['total_cost_desc', t('Total cost descending', 'Costo total descendente')]]
      default: return [['default', t('Report order', 'Orden del informe')]]
    }
  })()
  const title = allTabs.find(tab => tab.report === report)?.label
  const orderLabel = orderOptions.find(([key]) => key === search.order)?.[1] ?? orderOptions[0][1]
  const supportLabel = search.support === 'supported' ? t('With support', 'Con respaldo') : search.support === 'unsupported' ? t('Without support', 'Sin respaldo') : t('All expenses', 'Todos los gastos')
  const closing = report === 'cash-closing' ? data?.rows[0] : undefined
  const scope = locale !== 'es' ? data?.scope.replace(/ · Order: ([a-z_]+)$/, (suffix, key) => {
    const label = orderOptions.find(([value]) => value === key)?.[1]
    return label ? ` · ${t('Order', 'Orden')}: ${label}` : suffix
  }) : [
    report === 'expenses' && supportLabel,
    ['payments', 'expenses', 'supplier-bills', 'ledger-movements'].includes(report) && (search.from || search.to ? [search.from && `Desde ${search.from}`, search.to && `Hasta ${search.to}`].filter(Boolean).join(' · ') : 'Todas las fechas'),
    ['payments', 'ledger-movements'].includes(report) && (search.accountId ? `Cuenta ${search.accountId}` : 'Todas las cuentas'),
    report === 'upcoming-obligations' && `Corte y límite de vencimiento ${data?.scope.match(/\d{4}-\d{2}-\d{2}/g)?.join(' — ') ?? search.cutoff ?? ''}`,
    closing && `${closing[1]} · ${closing[3]} — ${closing[4]}`,
    report === 'current-inventory' && `Existencias actuales · ${data?.scope.match(/\d{4}-\d{2}-\d{2}/)?.[0] ?? ''}`,
    orderLabel,
  ].filter(Boolean).join(' · ')
  const numeric = data?.columns.filter(column => column.kind === 'number').map(column => column.key)
  const tableName = `${title} · ${t('Page', 'Página')} ${page} ${t('of', 'de')} ${pageCount}`
  const rowHeader = report === 'cash-closing' && visibleReportColumns.some(column => column.key === 'group') ? 'group' : REPORT_FIXED[report][0]
  const sourceLink = (row: string[], columnIndex: number, rowIndex: number) => {
    if (!data) return null
    const value = row[columnIndex] ?? ''
    if (!value) return null
    const source = `${report}-${start + rowIndex}-${value}`
    const sourceReturn = `${returnPath}&source=${encodeURIComponent(source)}`
    const ret = `reportReturn=${encodeURIComponent(sourceReturn)}`
    const byKey = columnIndexByKey
    const link = (href: string, label: string) => <Link id={`report-source-${source}`} className="underline underline-offset-2" href={href}>{label} #{value}</Link>
    const get = (key: string) => row[byKey.get(key) ?? -1] ?? ''
    if (data.report === 'payments' && columnIndex === byKey.get('sourceId')) return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/receivables/${encodeURIComponent(value)}?${ret}`, t('View receivable', 'Ver cuenta por cobrar'))
    if (data.report === 'upcoming-obligations' && columnIndex === byKey.get('sourceId')) {
      const kind = get('kind')
      const section = kind === 'card_statement' ? 'cards' : kind === 'debt_installment' ? 'debts' : 'payables'
      return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/${section}/${encodeURIComponent(value)}?${ret}`, section === 'cards' ? t('View card', 'Ver tarjeta') : section === 'debts' ? t('View loan', 'Ver préstamo') : t('View bill', 'Ver factura'))
    }
    if (data.report === 'supplier-bills' && columnIndex === byKey.get('sourceId')) return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(value)}?${ret}`, t('View bill', 'Ver factura'))
    if (data.report === 'expenses' && columnIndex === byKey.get('sourceId')) {
      const sourceType = get('sourceType')
      if (sourceType === 'supplier_bill') return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/payables/${encodeURIComponent(value)}?${ret}`, t('View bill', 'Ver factura'))
      if (sourceType === 'provider_fee') return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/settlements/${encodeURIComponent(value)}?${ret}`, t('View settlement', 'Ver liquidación'))
      if (sourceType === 'inventory_consumption' && permissions.has('catalog_entries:read')) return link(`/workspaces/${encodeURIComponent(workspaceId)}/catalog?${new URLSearchParams({ entry: value, reportReturn: sourceReturn })}`, t('View catalog item', 'Ver artículo del catálogo'))
      if (sourceType === 'card_interest_fee') return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/cards/${encodeURIComponent(value)}?${ret}`, t('View card', 'Ver tarjeta'))
    }
    if (data.report === 'ledger-movements' && columnIndex === byKey.get('movementId')) {
      const accountId = get('accountId')
      return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(accountId)}?${ret}#movement-${encodeURIComponent(value)}`, t('View movement', 'Ver movimiento'))
    }
    if (data.report === 'cash-closing' && columnIndex === byKey.get('accountId')) return link(`/workspaces/${encodeURIComponent(workspaceId)}/finance/accounts/${encodeURIComponent(value)}?${ret}`, t('View account', 'Ver cuenta'))
    if (data.report === 'current-inventory' && permissions.has('catalog_entries:read') && columnIndex === byKey.get('entryId')) return link(`/workspaces/${encodeURIComponent(workspaceId)}/catalog?${new URLSearchParams({ entry: value, reportReturn: sourceReturn })}`, t('View catalog item', 'Ver artículo del catálogo'))
    return null
  }
  return <div className="space-y-6">
    <h1 id="reports-heading" tabIndex={-1} className="text-2xl font-bold">{t('Finance reports', 'Informes financieros')}</h1>
    <ClosingReturn workspaceId={workspaceId} search={origin} locale={locale} />
    <p>{t('Reports use inclusive workspace-local dates where applicable.', 'Los informes usan fechas locales inclusivas del espacio cuando corresponde.')}</p>
    <nav aria-label={t('Report types', 'Tipos de informe')} className="flex flex-wrap gap-2">
      {tabs.map(tab => <Link key={tab.key} href={tabHref(tab)} activeOptions={{ exact: true }} aria-current={activeKey === tab.key ? 'page' : undefined} className={activeKey === tab.key ? buttonVariants({ variant: 'secondary' }) : 'underline underline-offset-4'}>{tab.label}</Link>)}
    </nav>
    {exportMessage && <p role="alert" className="rounded-md border border-destructive px-3 py-2">{exportMessage}</p>}
    {result.status !== 'denied' && <details key={returnPath} open={!data || Boolean(exportMessage)}>
      <summary className="min-h-11 cursor-pointer py-3 font-medium">{t('Report filters', 'Filtros del informe')}</summary>
      <form method="get" action={`/workspaces/${encodeURIComponent(workspaceId)}/finance/reports`} className="space-y-3">
      <input type="hidden" name="report" value={report} />
      {Object.entries(origin).map(([name, value]) => <input key={name} type="hidden" name={name} value={value} />)}
      <div className="flex flex-wrap items-end gap-3">
        {report !== 'upcoming-obligations' && report !== 'current-inventory' && report !== 'cash-closing' && <>
          <label className={formLabelClass}>{t('From date (inclusive)', 'Fecha inicial (inclusiva)')}<input className={field} type="date" name="from" defaultValue={search.from ?? ''} /></label>
          <label className={formLabelClass}>{t('To date (inclusive)', 'Fecha final (inclusiva)')}<input className={field} type="date" name="to" defaultValue={search.to ?? ''} /></label>
        </>}
        {report === 'upcoming-obligations' && <label className={formLabelClass}>{t('Cutoff date', 'Fecha de corte')}<input className={field} type="date" name="cutoff" defaultValue={search.cutoff ?? ''} /></label>}
        {['payments', 'ledger-movements', 'cash-closing'].includes(report) && <label className={formLabelClass}>{t('Account', 'Cuenta')}<DeferredSection promise={accounts} retry={() => loadReportAccounts(Number(workspaceId), returnPath)} loadingLabel={t('Loading accounts…', 'Cargando cuentas…')} errorMessage={t('Accounts could not be loaded.', 'No se pudieron cargar las cuentas.')} retryLabel={t('Try again', 'Volver a intentar')} fallback={<span role="status" aria-busy="true">{t('Loading accounts…', 'Cargando cuentas…')}</span>}>{(loadedAccounts) => <select className={field} name="accountId" defaultValue={search.accountId ?? ''} required={report === 'cash-closing'}><option value="">{report === 'cash-closing' ? t('Select an account', 'Selecciona una cuenta') : t('All accounts', 'Todas las cuentas')}</option>{loadedAccounts.map(account => <option key={account.id} value={account.id}>{account.name} ({account.currency}){account.archived ? ` — ${t('Archived', 'Archivada')}` : ''}</option>)}</select>}</DeferredSection></label>}
        {report === 'cash-closing' && <>
          <label className={formLabelClass}>{t('Period', 'Período')}<select className={field} name="period" defaultValue={search.period ?? 'day'}><option value="day">{t('Day', 'Día')}</option><option value="seven">{t('Trailing seven days', 'Últimos siete días')}</option><option value="fifteen">{t('Trailing fifteen days', 'Últimos quince días')}</option><option value="month">{t('Month to date', 'Mes hasta la fecha')}</option><option value="custom">{t('Custom range', 'Intervalo personalizado')}</option></select></label>
          <label className={formLabelClass}>{t('Start date (custom range only)', 'Fecha inicial (solo intervalo personalizado)')}<input className={field} type="date" name="start" defaultValue={search.start ?? ''} /></label>
          <label className={formLabelClass}>{t('End date', 'Fecha final')}<input className={field} type="date" name="end" defaultValue={search.end ?? ''} /></label>
        </>}
        {report === 'expenses' && <label className={formLabelClass}>{t('Expense support', 'Respaldo por clasificación')}<select className={field} name="support" defaultValue={search.support ?? ''}><option value="">{t('All expenses', 'Todos los gastos')}</option><option value="supported">{t('Supported', 'Con respaldo')}</option><option value="unsupported">{t('Unsupported', 'Sin respaldo')}</option></select></label>}
        {report === 'expenses' && <p>{t('Supported expenses are classified as fixed or variable. This filter does not check for attachments.', 'Con respaldo agrupa los gastos clasificados como fijos o variables. Sin respaldo reúne el resto. El filtro no comprueba si hay archivos adjuntos.')}</p>}
        {report === 'current-inventory' ? <p>{t('Current stock as of the workspace today. Variant prices are separate from inventory cost.', 'Existencias actuales a la fecha de hoy del espacio. El precio de la variante se muestra por separado del costo del inventario.')}</p> : report !== 'cash-closing' && <label className={formLabelClass}>{t('Order', 'Orden')}<select className={field} name="order" defaultValue={search.order ?? orderOptions[0][0]}>{orderOptions.map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>}
        {report === 'current-inventory' && <label className={formLabelClass}>{t('Order', 'Orden')}<select className={field} name="order" defaultValue={search.order ?? 'name_asc'}>{orderOptions.map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>}
        {report === 'cash-closing' && <input type="hidden" name="order" value="default" />}
        <button className={buttonVariants()} type="submit">{t('Apply report filters', 'Aplicar filtros del informe')}</button>
      </div>
    </form>
    </details>}
    {failureMessage && <p role="alert">{failureMessage}</p>}
    {data && <>
      <section aria-labelledby="report-scope-heading" className="space-y-2">
        <h2 id="report-scope-heading" tabIndex={-1} className="text-xl font-semibold">{title}</h2>
        {report === 'current-inventory' && <p>{t('Report generated', 'Informe generado')} <time dateTime={data.generatedAt}>{reportTime(data.generatedAt)}</time></p>}
        {closing && <Link href={`${base}?${new URLSearchParams({ report: 'ledger-movements', accountId: closing[0], from: closing[3], to: closing[4] })}`}>{t('View ledger for this period', 'Ver libro de este período')}</Link>}
        <p id="report-scope">{scope}. {t('This CSV export includes all authorized rows matching these filters and ordering, including rows on other pages.', 'Esta exportación CSV incluye todas las filas autorizadas que coinciden con estos filtros y este orden, incluidas las filas de otras páginas.')} {t('Authorized rows', 'Filas autorizadas')}: {data.totalRows}. {t('Access role', 'Rol de acceso')}: {data.role}.</p>
        <a href={downloadHref} aria-describedby="report-scope" className="underline underline-offset-4 font-medium">{t('Download CSV', 'Descargar CSV')}</a>
      </section>
      {data.totalRows > 0 && reportPrefs && <div className="flex flex-wrap items-center gap-2">
        <ServerColumnSelector workspaceId={Number(workspaceId)} listKey={listKey} csrf={csrf} columns={reportPrefs} options={reportColumnOptions} fixedKeys={reportPrefs.fixed ?? REPORT_FIXED[report]} locale={locale} panelId={`finance-report-${report}-columns`} onColumnsChange={(next) => setColumnPrefs((current) => ({ ...current, [listKey]: next }))} />
      </div>}
      {data.totalRows === 0 ? <p role="status">{t('No authorized rows match the selected report and filters.', 'Ninguna fila autorizada coincide con el informe y los filtros seleccionados.')}</p> : <section aria-label={t('Report rows', 'Filas del informe')} className="space-y-3">
        <p className="font-medium">{tableName}</p>
        <ResponsiveTable name={tableName} columns={visibleReportColumns}>
          {pageRows.map((row, rowIndex) => {
            const cells = Object.fromEntries(data.columns.map((column, index) => {
              const value = row[index] ?? ''
              if (column.kind === 'identifier' && value) return [column.key, <>
                {sourceLink(row, index, rowIndex) ?? (column.key === rowHeader && `${t('Source', 'Origen')} #${value}`)}
                <details>
                  <summary className="cursor-pointer whitespace-nowrap py-2">{t('Identifier', 'Identificador')}</summary>
                  <code className="select-all">{value}</code>
                </details>
              </>]
              if (column.key === 'createdAt' && value) return [column.key, <time dateTime={value}>{reportTime(value)}</time>]
              if (translatedColumns.has(column.key)) return [column.key, <data value={value}>{reportValue(value, locale)}</data>]
              return [column.key, value]
            }))
            return <ResponsiveRow key={`${start + rowIndex}-${row[0]}`} columns={visibleReportColumns}
              cells={cells} rowHeader={rowHeader} numeric={numeric} />
          })}
        </ResponsiveTable>
        {data.totalRows > PAGE_SIZE && <nav aria-label={t('Report pages', 'Páginas del informe')} className="flex flex-wrap items-center gap-4">
          {page > 1 && <Link href={pageHref(page - 1)}>{t('Previous page', 'Página anterior')}</Link>}
          <span>{t('Page', 'Página')} {page} {t('of', 'de')} {pageCount}</span>
          {page < pageCount && <Link href={pageHref(page + 1)}>{t('Next page', 'Página siguiente')}</Link>}
        </nav>}
      </section>}
    </>}
  </div>
}

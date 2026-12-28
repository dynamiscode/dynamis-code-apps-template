import { z } from 'zod'
import { transactionPages } from '../../../../lib/money-workbook'
import { useEffect, useState } from 'react'
import { MoneyExport } from '../../../../components/MoneyExport'
import { createFileRoute } from '@tanstack/react-router'
import { useLocale } from '../../../../lib/locale'
import { loadFinancialPosition } from '../../../../server/finance-position'
import { loadFinanceList } from '../../../../server/finance-accounts'
import { loadObligations } from '../../../../server/finance-obligations'
import { loadWorkspaceTransactions } from '../../../../server/workspace-transactions'
import { InternalLink as Link } from './-internal-link'
import { MoneyList } from './-money-list'
import { moneyLinks } from '../../../../components/MoneyNavigation'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/')({
  validateSearch: z.object({
    from: z.string().optional(),
    to: z.string().optional(),
    breakdown: z.enum(['in', 'out', 'void']).optional(),
    currency: z.string().optional(),
  }),
  loaderDeps: ({ search }) => search,
  staleTime: 0,
  loader: async ({ params, context, deps = {} }) => {
    const workspaceId = Number(params.workspaceId)
    const workspace = context.shell?.workspaces.find((item) => item.id === workspaceId)
    const features = new Set(workspace?.features ?? [])
    const permissions = new Set(workspace?.permissions ?? [])
    const { from, to, breakdown, currency } = deps
    const range = { from, to }
    const invalid = !!(from && to && from > to)
    const readFlows = !invalid && features.has('transactions') && permissions.has('transactions:read')
    const [transactions, expenses, accounts, obligations, position, entries] = await Promise.all([
      readFlows
        ? loadWorkspaceTransactions({
            data: { workspaceId, ...range, direction: 'in', limit: 5, sort: 'date', order: 'desc' },
          }).catch(() => null)
        : null,
      readFlows
        ? loadWorkspaceTransactions({
            data: { workspaceId, ...range, direction: 'out', limit: 5, sort: 'date', order: 'desc' },
          }).catch(() => null)
        : null,
      features.has('finance') && permissions.has('finance_accounts:read')
        ? loadFinanceList({ data: { workspaceId, archived: false } }).catch(() => null)
        : null,
      features.has('finance') && permissions.has('finance_accounts:read')
        ? loadObligations({ data: { workspaceId, cutoff: '' } }).catch(() => null)
        : null,
      features.has('finance') && permissions.has('finance_accounts:read')
        ? loadFinancialPosition({ data: { workspaceId, asOf: '' } }).catch(() => null)
        : null,
      breakdown && readFlows
        ? transactionPages(workspaceId, async (page) => {
            const result = await loadWorkspaceTransactions({
              data: {
                workspaceId,
                ...range,
                direction: breakdown === 'void' ? undefined : breakdown,
                page,
                limit: 100,
                sort: 'date',
                order: 'desc',
              },
            })
            if (result.status !== 'ok') throw Error('access')
            return result.transactions
          })
            .then((data) =>
              data.entries.filter((entry) =>
                breakdown === 'void'
                  ? !!entry.voidedAt
                  : !entry.voidedAt && entry.currency === currency && entry.direction === breakdown,
              ),
            )
            .catch(() => null)
        : null,
    ])
    return {
      workspace,
      transactions,
      expenses,
      accounts,
      obligations,
      position,
      entries,
      invalid,
      loadedAt: new Date().toISOString(),
    }
  },
  component: MoneyOverview,
})

function MoneyOverview() {
  const { workspace, transactions, expenses, accounts, obligations, position, entries, invalid, loadedAt } =
    Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const locale = useLocale()
  const t = (en: string, es: string) => (locale === 'es' ? es : en)
  const features = new Set(workspace?.features ?? [])
  const permissions = new Set(workspace?.permissions ?? [])
  const can = (permission: string) => permissions.has(permission)
  const finance = features.has('finance')
  const destinations = workspace ? moneyLinks(workspace, locale).more : []
  const reports = destinations.find(item => item.href.endsWith('/reports'))
  const base = `/workspaces/${encodeURIComponent(workspaceId)}`
  const { from = '', to = '', breakdown, currency } = Route.useSearch()
  const range = { from, to }
  const query = (extra: Record<string, string> = {}) => new URLSearchParams({ ...range, ...extra }).toString()
  const overview = base + '/finance?'
  const list = base + '/transactions?'
  const period = from || to ? (from || '…') + ' – ' + (to || '…') : t('All dates', 'Todo el historial')
  const upcoming =
    obligations?.status === 'ok' && obligations.data.status === 'available' ? obligations.data.upcoming : null
  const overdue =
    obligations?.status === 'ok' && obligations.data.status === 'available'
      ? obligations.data.supplierBills
          .flatMap((group) => group.items)
          .filter((item) => item.status === 'overdue' && !item.settledAfterCutoff)
      : null
  const [side, setSide] = useState(0)
  useEffect(() => {
    if (breakdown) return
    const id = sessionStorage.getItem(overview)
    if (!id) return
    sessionStorage.removeItem(overview)
    setSide(id.startsWith('out-') ? 1 : 0)
    const frame = requestAnimationFrame(() => document.getElementById(id)?.focus({ preventScroll: true }))
    return () => cancelAnimationFrame(frame)
  }, [overview, breakdown])
  const flows = [transactions, expenses].map((result, i) => ({
    label: i === 0 ? t('Income', 'Ingresos') : t('Expenses', 'Gastos'),
    direction: i === 0 ? 'in' : 'out',
    data: result?.status === 'ok' && result.transactions.canRead ? result.transactions : null,
  }))
  const accountList = accounts?.status === 'ok' && accounts.data.canRead ? accounts.data.accounts : null
  const totals =
    position?.status === 'ok' ? position.data.currencies.filter((group) => group.accounts.sources.length) : []
  const pending =
    overdue && upcoming
      ? [
          ...overdue.map((item) => ({ name: item.supplierName, date: item.dueOn, late: true, section: 'payables', id: item.id })),
          ...upcoming.flatMap((group) =>
            group.items.map((item) => ({ name: item.name, date: item.dueOn, late: false, id: item.sourceId,
              section: item.kind === 'supplier_bill' ? 'payables' : item.kind === 'card_statement' ? 'cards' : 'debts' })),
          ),
        ].sort((a, b) => Number(b.late) - Number(a.late) || a.date.localeCompare(b.date))
      : null
  if (!invalid && breakdown && features.has('transactions') && can('transactions:read'))
    return (
      <section className="space-y-4">
        <Link className="underline" href={overview + query()}>
          {t('Back to overview', 'Volver al resumen')}
        </Link>
        <h1 className="text-2xl font-semibold">
          {breakdown === 'void'
            ? t('Excluded voids', 'Anulados excluidos')
            : flows[breakdown === 'in' ? 0 : 1].label + ' · ' + currency}
        </h1>
        <p>{period}</p>
        {entries === null ? (
          <p role="alert">
            {t(
              'Unable to verify all records. Try again or narrow the dates (maximum 10,000).',
              'No pudimos verificar todos los registros. Reintenta o reduce el periodo (máximo 10 000).',
            )}
          </p>
        ) : !entries.length ? (
          <p>{t('No transactions', 'Sin movimientos')}</p>
        ) : (
          <ul>
            {entries.map((entry) => (
              <li key={entry.id}>
                <Link
                  className="flex flex-wrap justify-between gap-2 border-b py-3 underline"
                  href={list + query({ direction: entry.direction, details: entry.id })}
                >
                  <span>
                    {entry.occurredOn} · {entry.description || entry.id}
                  </span>
                  <span>{entry.amountFormatted}</span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    )
  return (
    <div className="space-y-5">
      <header className="flex flex-wrap justify-between gap-3">
        <h1 className="text-2xl font-semibold">{t('Overview', 'Resumen')}</h1>
        {reports && <Link className="py-2 text-sm underline" href={reports.href}>{reports.label}</Link>}
      </header>
      {finance && !can('finance_accounts:read') && <section className="space-y-2">
        <p className="text-sm text-muted-foreground">{t(
          'Your role does not include account balances.',
          'Tu rol no incluye acceso a los saldos de cuentas.',
        )}</p>
        <div className="flex flex-wrap gap-x-4 text-sm">
          {can('finance_accounts:create') && <Link className="py-3 underline" href={base + '/finance/accounts/new'}>{t('Create account','Crear cuenta')}</Link>}
          {destinations.filter(item => item !== reports && !item.href.endsWith('/accounts')).map(item =>
            <Link key={item.href} className="py-3 underline" href={item.href}>{item.label}</Link>)}
        </div>
      </section>}
      {finance && can('finance_accounts:read') && (
        <section className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
            <h2>{t('Account balances', 'Saldos de cuentas')}</h2>
            <div className="flex gap-4">
              <MoneyList workspaceId={workspaceId} kind="accounts" />
              {destinations.some(item => item.path === 'finance/cards') && <MoneyList workspaceId={workspaceId} kind="cards" />}
            </div>
          </div>
          <p className="text-sm text-muted-foreground">
            {t('Current balances · queried', 'Saldos actuales · consulta')}{' '}
            {position?.status === 'ok' && position.data.asOf} · {loadedAt.slice(11, 16)} UTC{' '}
            <Link className="underline" href={base + '/finance/position'}>{t('Position by date', 'Situación a fecha')}</Link>
          </p>
          {!totals.length && accountList && accounts?.status === 'ok' && accounts.data.hasNext && (
            <p role="status">
              {t('Only the first page of accounts is shown.', 'Solo se muestra la primera página de cuentas.')}{' '}
              <Link className="underline" href={base + '/finance/accounts?page=2'}>
                {t('See more accounts', 'Ver más cuentas')}
              </Link>
            </p>
          )}
          {totals.length
            ? totals.map((group) => (
                <details key={group.currency}>
                  <summary className="cursor-pointer py-2 text-xl font-semibold tabular-nums">
                    {group.accounts.amount}
                  </summary>
                  {group.accounts.sources.map((source) => (
                    <Link
                      className="block py-2 underline"
                      key={source.id}
                      href={base + '/finance/accounts/' + encodeURIComponent(source.id)}
                    >
                      {source.name} · {source.amount}
                    </Link>
                  ))}
                </details>
              ))
            : accountList
              ? accountList.length
                ? accountList.map((account) => (
                    <Link
                      key={account.id}
                      className="block underline"
                      href={base + '/finance/accounts/' + encodeURIComponent(account.id)}
                    >
                      {account.name} · {account.balance}
                    </Link>
                  ))
                : t('No accounts yet.', 'Todavía no hay cuentas.')
              : t('Balances unavailable', 'Saldos no disponibles')}
        </section>
      )}
      {finance && (can('finance_accounts:read') || can('payables:read')) && (
        <section>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2>{t('To review', 'Por atender')}</h2>
            <div className="flex gap-4">
              {destinations.some(item => item.path === 'finance/receivables') && <MoneyList workspaceId={workspaceId} kind="receivables" />}
              {destinations.some(item => item.path === 'finance/payables') && <MoneyList workspaceId={workspaceId} kind="payables" />}
            </div>
          </div>
          {!can('finance_accounts:read') ? null : pending === null ? (
            <p role="status">{t('Obligations unavailable.', 'Obligaciones no disponibles.')}</p>
          ) : (
            pending.slice(0, 3).map((item, index) => (
              <Link className="block py-2 text-sm underline even:bg-muted/50" key={index} href={base + '/finance/' + item.section + '/' + encodeURIComponent(item.id)}>
                {item.late ? t('Overdue', 'Vencida') : t('Upcoming', 'Próxima')} · {item.name} · {item.date}
              </Link>
            ))
          )}
        </section>
      )}
      {features.has('transactions') && can('transactions:read') && (
        <section className="money-flows">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-lg font-semibold">{t('Transactions', 'Movimientos')}</h2>
            {finance && can('finance_accounts:read') && <Link className="ml-auto text-sm underline"
              href={base + '/finance/comparison' + (from && to ? '?' + new URLSearchParams({ period: 'custom', start: from, end: to }) : '')}>
              {t('Compare results', 'Comparar resultados')}
            </Link>}
            <Link className="text-sm underline" href={list + query()}>
              {t('View all', 'Ver todos')}
            </Link>
          </div>
          <div className="flex flex-wrap items-end gap-3 py-2">
            <form key={query()} method="get" className="flex flex-wrap items-end gap-2">
              <label>
                {t('From', 'Desde')}{' '}
                <input className="block min-h-11 rounded-md border px-2" type="date" name="from" defaultValue={from} />
              </label>
              <label>
                {t('To', 'Hasta')}{' '}
                <input className="block min-h-11 rounded-md border px-2" type="date" name="to" defaultValue={to} />
              </label>
              <button className="min-h-11 rounded-md bg-primary px-3 text-primary-foreground">
                {t('Apply', 'Aplicar')}
              </button>
            </form>
            <Link className="py-3 underline" href={base + '/finance'}>
              {t('All dates', 'Todo el historial')}
            </Link>
            {flows.every((f) => f.data) && (
              <MoneyExport
                range={range}
                workspaceId={Number(workspaceId)}
                es={locale === 'es'}
                includeBalances={position?.status === 'ok'}
              />
            )}
          </div>
          {invalid ? (
            <p role="alert">
              {t(
                'Start date must not follow end date.',
                'La fecha inicial debe ser anterior o igual a la fecha final.',
              )}
            </p>
          ) : (
            <>
              <p className="mb-3 text-sm text-muted-foreground">
                {period} ·{' '}
                {t(
                  'Latest five per flow. Excel includes voids in Transactions. Overview excludes them',
                  'Últimos cinco por flujo. Excel incluye anulados en Movimientos. Resumen los excluye',
                )}
                {position?.status === 'ok' && t(' and shows account balances as of ', ' e incluye saldos al ')}
                {position?.status === 'ok' && position.data.asOf}.{' '}
                <Link className="underline" preload={false} href={overview + query({ breakdown: 'void' })}>
                  {t('View excluded voids', 'Ver anulados excluidos')}
                </Link>
              </p>
              <div className="money-switch mb-2 gap-1">
                {flows.map((flow, i) => (
                  <button
                    type="button"
                    key={flow.direction}
                    aria-pressed={side === i}
                    onClick={() => setSide(i)}
                    className="min-h-11 rounded-md px-4 font-medium aria-pressed:bg-muted aria-pressed:text-primary"
                  >
                    {flow.label}
                  </button>
                ))}
              </div>
              <div className="flow-columns gap-6">
                {flows.map(({ direction, label, data }, index) => (
                  <section key={direction} className={side === index ? 'min-w-0' : 'min-w-0 flow-inactive'}>
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-2 py-3">
                      <h3 className="font-semibold">{label}</h3>
                      <div className="text-right font-semibold tabular-nums">
                        {data?.summary
                          ?.filter((row) => row.direction === direction && row.amountFormatted)
                          .map((row) => (
                            <Link
                              className="block underline"
                              id={direction + '-' + row.currency}
                              onClick={(event) => sessionStorage.setItem(overview, event.currentTarget.id)}
                              key={row.currency}
                              href={overview + query({ breakdown: direction, currency: row.currency })}
                            >
                              {direction === 'in' ? '+ ' : '− '}
                              {row.amountFormatted}
                            </Link>
                          ))}
                      </div>
                    </div>
                    {!data ? (
                      <p role="status">
                        {t('Unavailable', 'No disponible')} ·{' '}
                        <a className="underline" href={overview + query()}>
                          {t('Retry', 'Reintentar')}
                        </a>
                      </p>
                    ) : data.entries.length === 0 ? (
                      <p className="p-3 text-muted-foreground">{t('No transactions yet', 'Sin movimientos')}</p>
                    ) : (
                      <ul>
                        {data.entries.slice(0, 5).map((entry) => (
                          <li key={entry.id}>
                            <Link
                              href={list + query({ direction, details: entry.id })}
                              className="flex flex-wrap items-start justify-between gap-2 px-2 py-3"
                            >
                              <span className="min-w-0 flex-1 wrap-anywhere">
                                <strong className="font-medium">{entry.description || label}</strong>
                                <span className="block text-sm text-muted-foreground">
                                  {entry.occurredOn} {entry.paymentMethodName && ' · ' + entry.paymentMethodName}
                                  {entry.voidedAt && ' · ' + t('Voided', 'Anulada')}
                                </span>
                              </span>
                              <span
                                className={
                                  'whitespace-nowrap font-semibold tabular-nums ' +
                                  (entry.voidedAt ? 'line-through' : direction === 'in' ? 'text-success' : '')
                                }
                              >
                                {direction === 'in' ? '+ ' : '− '}
                                {entry.amountFormatted}
                              </span>
                            </Link>
                          </li>
                        ))}
                      </ul>
                    )}
                    {data && data.total > 5 && (
                      <Link
                        href={list + query({ direction })}
                        className="inline-flex min-h-11 items-center px-2 text-sm underline"
                      >
                        {t('View all', 'Ver todos')} ({data.total})
                      </Link>
                    )}
                  </section>
                ))}
              </div>
            </>
          )}
        </section>
      )}
    </div>
  )
}

import { useEffect, useState, type ReactNode } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { z } from 'zod'
import { loadFinancialPosition } from '../../../../server/finance-position'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { FinanceExpenseSource } from '../../../../components/FinanceExpenseSource'
import { ResponsiveRow, ResponsiveTable } from '../../../../components/ResponsiveTable'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { InternalLink as Link } from './-internal-link'

const searchSchema = z.object({ asOf: z.string().optional().catch(undefined) })

const rootApi = getRouteApi('__root__')

const POSITION_LIST_KEYS = [
  'finance.position.accounts',
  'finance.position.receivables',
  'finance.position.payables',
  'finance.position.cards',
  'finance.position.debts',
  'finance.position.expenses',
  'finance.position.card_expenses',
] as const

type ColumnPrefsByList = Record<string, ListColumnsState | null>

async function loadPositionColumns(workspaceId: number): Promise<ColumnPrefsByList> {
  const loaded = await Promise.all(POSITION_LIST_KEYS.map(async (list) => {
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
export const Route = createFileRoute('/workspaces/$workspaceId/finance/position')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({ asOf: search.asOf ?? '' }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, columns: {} as ColumnPrefsByList }
    const result = await loadFinancialPosition({ data: { workspaceId, asOf: deps.asOf } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/position?${new URLSearchParams({ asOf: deps.asOf })}` })
    if (result.status !== 'ok') return { ...result, columns: {} as ColumnPrefsByList }
    return { ...result, columns: await loadPositionColumns(workspaceId) }
  },
  component: PositionPage,
})

function PositionPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const locale = useLocale()
  const csrf = rootApi.useLoaderData()?.csrf ?? null
  const [columnPrefs, setColumnPrefs] = useState<ColumnPrefsByList>(result.columns)
  useEffect(() => { setColumnPrefs(result.columns) }, [result.columns])
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance`
  const updateColumns = (listKey: string) => (next: ListColumnsState) => setColumnPrefs((current) => ({ ...current, [listKey]: next }))
  const prefsFor = (listKey: string) => columnPrefs[listKey] ?? result.columns[listKey] ?? null
  const showColumns = (listKey: string, options: { key: string; label: string }[], fallbackFixed: string[]) => {
    const prefs = prefsFor(listKey)
    return visibleColumnPrefs(options, prefs, prefs?.fixed ?? fallbackFixed)
  }

  const categoryColumnOptions = [
    { key: 'source', label: t('Source record', 'Registro de origen') },
    { key: 'currency', label: t('Currency', 'Moneda') },
    { key: 'amount', label: t('Amount', 'Importe') },
  ]
  const expenseColumnOptions = [
    { key: 'source', label: t('Source', 'Origen') },
    { key: 'registered', label: t('Registered', 'Registrado') },
    { key: 'paid', label: t('Paid', 'Pagado') },
    { key: 'outstanding', label: t('Outstanding', 'Pendiente') },
  ]
  const cardExpenseTitle = t('Card interest and fees (payment allocation unknown)', 'Intereses y comisiones de tarjetas (asignación del pago desconocida)')
  const expenseTitle = (currency: string, classification: 'fixed' | 'variable') =>
    `${currency} · ${classification === 'fixed' ? t('Fixed expenses', 'Gastos fijos') : t('Variable expenses', 'Gastos variables')}`
  const cardExpenseColumnOptions = [
    { key: 'date', label: t('Date', 'Fecha') },
    { key: 'card', label: t('Card', 'Tarjeta') },
    { key: 'category', label: t('Expense category', 'Categoría de gasto') },
    { key: 'classification', label: t('Classification', 'Clasificación') },
    { key: 'type', label: t('Type', 'Tipo') },
    { key: 'amount', label: t('Registered amount', 'Importe registrado') },
  ]
  const visibleCardExpenseColumns = showColumns('finance.position.card_expenses', cardExpenseColumnOptions, ['date'])
  const visibleExpenseColumns = showColumns('finance.position.expenses', expenseColumnOptions, ['source'])
  const expensePrefs = prefsFor('finance.position.expenses')
  const cardExpensePrefs = prefsFor('finance.position.card_expenses')
  const date = result.status === 'ok' ? result.data.asOf : search.asOf ?? ''
  const currencies = result.status === 'ok' ? result.data.currencies : []
  const expensesUnavailable = currencies.some(group => !group.expenses || (group.expenses.length > 0 && group.decimals === undefined))
  const hasExpenses = currencies.some(group => group.expenses?.length)
  const cardExpensesUnavailable = currencies.some(group => (group.cardExpenses?.length ?? 0) > 0 && group.decimals === undefined)
  const hasCardExpenses = currencies.some(group => group.cardExpenses?.length)
  const categories = [
    { key: 'accounts', title: t('Account balances', 'Saldos de cuentas'), path: 'accounts' },
    { key: 'receivables', title: t('Open receivables', 'Cuentas por cobrar abiertas'), path: 'receivables' },
    { key: 'payables', title: t('Open payables', 'Cuentas por pagar abiertas'), path: 'payables' },
    { key: 'cards', title: t('Card liabilities', 'Deudas de tarjetas'), path: 'cards' },
    { key: 'debts', title: t('Principal outstanding', 'Principal pendiente'), path: 'debts' },
  ] as const
  return <div className="space-y-6">
    <h1 className="text-2xl font-bold">{t('Financial position', 'Situación financiera')}</h1>
    <p>{t('Position as of a workspace-local date. This is not an audited balance sheet or a period cash-flow report.', 'Situación a una fecha local del espacio. No es un balance auditado ni un informe de flujo de caja por período.')}</p>
    <form method="get" className="flex flex-wrap items-end gap-3"><label>{t('As of date', 'Fecha de consulta')} <input type="date" name="asOf" defaultValue={date} required aria-describedby={result.status === 'invalid' ? 'date-error' : undefined}/></label><button className={buttonVariants()} type="submit">{t('Show position', 'Mostrar situación')}</button></form>
    {result.status === 'invalid' && <p id="date-error" role="alert">{t('Enter a valid date.', 'Introduce una fecha válida.')}</p>}
    {result.status === 'denied' && <p role="alert">{t('The position is unavailable because complete access to its source records cannot be confirmed.', 'La situación no está disponible porque no se puede confirmar el acceso completo a sus registros de origen.')}</p>}
    {result.status === 'unresolved' && <p role="alert">{t('Historical position is unavailable until missing correction dates are resolved by an authorized user.', 'La situación histórica no está disponible hasta que una persona autorizada resuelva las fechas de corrección faltantes.')}</p>}
    {result.status === 'unavailable' && <p role="alert">{t('Financial position is unavailable. Try again.', 'La situación financiera no está disponible. Inténtalo de nuevo.')}</p>}
    {result.status === 'ok' && <><p>{t('As of', 'A fecha de')} {result.data.asOf}. {t('Results may be stale after changes; refresh to update.', 'Los resultados pueden quedar desactualizados tras cambios; actualiza para verlos.')}</p>
      {!result.data.currencies.length && <p role="status">{t('No records for this date.', 'No hay registros para esta fecha.')}</p>}
      {categories.map(category => {
        const listKey = `finance.position.${category.key}`
        const prefs = prefsFor(listKey)
        const columns = showColumns(listKey, categoryColumnOptions, ['source'])
        const hasSources = currencies.some(group => group[category.key].sources.length > 0)
        return <section key={category.key} className="space-y-3">
          <h2 className="text-xl font-semibold">{category.title}</h2>
          {hasSources && prefs && <div className="flex flex-wrap items-center gap-2">
            <ServerColumnSelector workspaceId={Number(workspaceId)} listKey={listKey} csrf={csrf} columns={prefs} options={categoryColumnOptions} fixedKeys={prefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${category.title}`} panelId={`position-${category.key}-columns`} onColumnsChange={updateColumns(listKey)} />
          </div>}
          {!hasSources ? <p>{t('No records for this date.', 'No hay registros para esta fecha.')}</p> : <ResponsiveTable name={category.title} columns={columns}>
            {result.data.currencies.flatMap(group => group[category.key].sources.map(source => {
              const cells: Record<string, ReactNode> = {
                source: <><Link href={`${base}/${category.path}/${encodeURIComponent(source.id)}?${new URLSearchParams({ positionAsOf: result.data.asOf })}`}>{source.name}{(source.documentNumber || source.date) && ` · ${source.documentNumber || source.date}`}</Link>{source.direction && ` · ${source.direction === 'owe' ? t('We owe', 'Debemos') : t('Owed to us', 'Nos deben')}`}</>,
                currency: group.currency,
                amount: source.amount,
              }
              return <ResponsiveRow key={`${group.currency}-${source.id}`} columns={columns} cells={cells} rowHeader="source" numeric={['amount']} />
            }))}
          </ResponsiveTable>}
        </section>
      })}
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Recognized expenses', 'Gastos reconocidos')}</h2>
        <p>{t('Forecasts are excluded until converted.', 'Las previsiones se excluyen hasta su conversión.')}</p>
        {!expensesUnavailable && hasExpenses && expensePrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.position.expenses" csrf={csrf} columns={expensePrefs} options={expenseColumnOptions} fixedKeys={expensePrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Recognized expenses', 'Gastos reconocidos')}`} panelId="position-expenses-columns" onColumnsChange={updateColumns('finance.position.expenses')} />
        </div>}
        {expensesUnavailable ? <p role="alert">{t('Expense details are unavailable. Try again.', 'Los detalles de gastos no están disponibles. Inténtalo de nuevo.')}</p> : !hasExpenses ? <p>{t('No recognized expenses for this date.', 'No hay gastos reconocidos para esta fecha.')}</p> : result.data.currencies.flatMap(group => (group.expenses ?? []).map(expense => <section key={`${group.currency}-${expense.classification}`} className="space-y-3">
          <h3 className="font-semibold">{expenseTitle(group.currency, expense.classification)}</h3>
          <dl><dt>{t('Registered', 'Registrado')}</dt><dd>{formatExactMinor(expense.registeredMinor, group.decimals ?? 0, locale)}</dd><dt>{t('Paid', 'Pagado')}</dt><dd>{formatExactMinor(expense.paidMinor, group.decimals ?? 0, locale)}</dd><dt>{t('Outstanding', 'Pendiente')}</dt><dd>{formatExactMinor(expense.outstandingMinor, group.decimals ?? 0, locale)}</dd></dl>
          <ResponsiveTable name={expenseTitle(group.currency, expense.classification)} columns={visibleExpenseColumns}>
            {expense.sources.map(source => {
              const cells: Record<string, ReactNode> = {
                source: <FinanceExpenseSource source={source} workspaceId={workspaceId} asOf={result.data.asOf} locale={locale} />,
                registered: formatExactMinor(source.registeredMinor, group.decimals ?? 0, locale),
                paid: formatExactMinor(source.paidMinor, group.decimals ?? 0, locale),
                outstanding: formatExactMinor(source.outstandingMinor, group.decimals ?? 0, locale),
              }
              return <ResponsiveRow key={`${source.sourceType ?? 'payable'}-${source.id}`} columns={visibleExpenseColumns} cells={cells} rowHeader="source" numeric={['registered', 'paid', 'outstanding']} />
            })}
          </ResponsiveTable>
        </section>))}
      </section>
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-xl font-semibold">{cardExpenseTitle}</h2>
        </div>
        <p>{t('Registered amounts only. Card payments are not allocated to individual interest or fee charges.', 'Solo importes registrados. Los pagos de tarjeta no se asignan a cargos individuales de intereses o comisiones.')}</p>
        {!cardExpensesUnavailable && hasCardExpenses && cardExpensePrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.position.card_expenses" csrf={csrf} columns={cardExpensePrefs} options={cardExpenseColumnOptions} fixedKeys={cardExpensePrefs.fixed ?? ['date']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${cardExpenseTitle}`} panelId="position-card-expenses-columns" onColumnsChange={updateColumns('finance.position.card_expenses')} />
        </div>}
        {cardExpensesUnavailable ? <p role="alert">{t('Card expense details are unavailable. Try again.', 'Los detalles de gastos de tarjeta no están disponibles. Inténtalo de nuevo.')}</p> : !hasCardExpenses ? <p>{t('No card interest or fees for this date.', 'No hay intereses ni comisiones de tarjeta para esta fecha.')}</p> : (
          <ResponsiveTable name={cardExpenseTitle} columns={visibleCardExpenseColumns}>
            {result.data.currencies.flatMap((group) => (group.cardExpenses ?? []).map((expense) => {
              const cells: Record<string, ReactNode> = {
                date: expense.effectiveOn,
                card: <Link className="wrap-anywhere underline" href={`${base}/cards/${encodeURIComponent(expense.cardId)}?${new URLSearchParams({ positionAsOf: result.data.asOf })}`}>{expense.cardName}</Link>,
                category: expense.categoryName,
                classification: expense.classification === 'fixed' ? t('Fixed', 'Fijo') : t('Variable', 'Variable'),
                type: expense.adjustmentType === 'interest' ? t('Interest', 'Interés') : t('Fee', 'Comisión'),
                amount: `${group.currency} ${formatExactMinor(expense.amountMinor, group.decimals ?? 0, locale)}`,
              }
              return <ResponsiveRow key={`${group.currency}-${expense.id}`} columns={visibleCardExpenseColumns} cells={cells} rowHeader="date" numeric={['amount']} />
            }))}
          </ResponsiveTable>
        )}
      </section>
    </>}
  </div>
}

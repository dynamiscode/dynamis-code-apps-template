import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadFinancialPosition } from '../../../../server/finance-position'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { FinanceExpenseSource } from '../../../../components/FinanceExpenseSource'
import { InternalLink as Link } from './-internal-link'

const searchSchema = z.object({ asOf: z.string().optional().catch(undefined) })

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
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const }
    const result = await loadFinancialPosition({ data: { workspaceId, asOf: deps.asOf } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/position?${new URLSearchParams({ asOf: deps.asOf })}` })
    return result
  },
  component: PositionPage,
})

function PositionPage() {
  const result = Route.useLoaderData()
  const { workspaceId } = Route.useParams()
  const search = Route.useSearch()
  const locale = useLocale()
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance`
  const date = result.status === 'ok' ? result.data.asOf : search.asOf ?? ''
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
      {result.data.currencies.map(group => <div key={group.currency} className="space-y-2">
        <h2 className="text-xl font-semibold">{group.currency}</h2>
        {categories.map(category => {
          const row = group[category.key]
          return <section key={category.key}>
            {category.key==='accounts' && <h3 className="font-semibold">{t('Assets','Activos')}</h3>}
            {category.key==='payables' && <h3 className="font-semibold">{t('Commitments','Compromisos')}</h3>}
            {category.key==='debts' && <h3 className="font-semibold">{t('Loan principal','Principal de préstamos')}</h3>}
            {!row?.sources || !row.amount ? <p role="alert">{category.title} · {t('Incomplete data','Datos incompletos')}</p>
              : !row.sources.length ? <p className="text-sm text-muted-foreground">{category.title} · {t('No records for this date.', 'No hay registros para esta fecha.')}</p>
              : <details open className="border-b py-3"><summary className="cursor-pointer"><h4 className="inline">{category.title}</h4> · <strong className="tabular-nums">{row.amount}</strong></summary>
                {row.sources.map(source => <Link className="flex flex-wrap justify-between gap-2 py-3 underline" key={source.id} href={base+'/'+category.path+'/'+encodeURIComponent(source.id)+'?'+new URLSearchParams({positionAsOf:result.data.asOf})}>
                  <span>{[source.name,source.documentNumber,source.date].filter(Boolean).join(' · ')}{source.direction && ' · '+(source.direction==='owe'?t('We owe','Debemos'):t('Owed to us','Nos deben'))}</span>
                  <span>{source.amount || t('Unavailable','No disponible')}</span>
                </Link>)}
              </details>}
          </section>
        })}
      </div>)}
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Recognized expenses', 'Gastos reconocidos')}</h2>
        <p>{t('Forecasts are excluded until converted.', 'Las previsiones se excluyen hasta su conversión.')}</p>
        {result.data.currencies.some(group => !group.expenses || (group.expenses.length > 0 && group.decimals === undefined)) ? <p role="alert">{t('Expense details are unavailable. Try again.', 'Los detalles de gastos no están disponibles. Inténtalo de nuevo.')}</p> : result.data.currencies.every(group => group.expenses?.length === 0) ? <p>{t('No recognized expenses for this date.', 'No hay gastos reconocidos para esta fecha.')}</p> : result.data.currencies.flatMap(group => (group.expenses ?? []).map(expense => <section key={`${group.currency}-${expense.classification}`} className="space-y-3">
          <h3 className="font-semibold">{group.currency} · {expense.classification === 'fixed' ? t('Fixed expenses', 'Gastos fijos') : t('Variable expenses', 'Gastos variables')}</h3>
          <dl><dt>{t('Registered', 'Registrado')}</dt><dd>{formatExactMinor(expense.registeredMinor, group.decimals ?? 0, locale)}</dd><dt>{t('Paid', 'Pagado')}</dt><dd>{formatExactMinor(expense.paidMinor, group.decimals ?? 0, locale)}</dd><dt>{t('Outstanding', 'Pendiente')}</dt><dd>{formatExactMinor(expense.outstandingMinor, group.decimals ?? 0, locale)}</dd></dl>
          <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th scope="col">{t('Source', 'Origen')}</th><th scope="col">{t('Registered', 'Registrado')}</th><th scope="col">{t('Paid', 'Pagado')}</th><th scope="col">{t('Outstanding', 'Pendiente')}</th></tr></thead><tbody>{expense.sources.map(source => <tr key={`${source.sourceType ?? 'payable'}-${source.id}`}><td><FinanceExpenseSource source={source} workspaceId={workspaceId} asOf={result.data.asOf} locale={locale} /></td><td>{formatExactMinor(source.registeredMinor, group.decimals ?? 0, locale)}</td><td>{formatExactMinor(source.paidMinor, group.decimals ?? 0, locale)}</td><td>{formatExactMinor(source.outstandingMinor, group.decimals ?? 0, locale)}</td></tr>)}</tbody></table></div>
        </section>))}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Card interest and fees (payment allocation unknown)', 'Intereses y comisiones de tarjetas (asignación del pago desconocida)')}</h2>
        <p>{t('Registered amounts only. Card payments are not allocated to individual interest or fee charges.', 'Solo importes registrados. Los pagos de tarjeta no se asignan a cargos individuales de intereses o comisiones.')}</p>
        {result.data.currencies.some(group => (group.cardExpenses?.length ?? 0) > 0 && group.decimals === undefined) ? <p role="alert">{t('Card expense details are unavailable. Try again.', 'Los detalles de gastos de tarjeta no están disponibles. Inténtalo de nuevo.')}</p> : result.data.currencies.every(group => !group.cardExpenses?.length) ? <p>{t('No card interest or fees for this date.', 'No hay intereses ni comisiones de tarjeta para esta fecha.')}</p> : <div className="overflow-x-auto"><table className="w-full text-left"><thead><tr><th scope="col">{t('Date', 'Fecha')}</th><th scope="col">{t('Card', 'Tarjeta')}</th><th scope="col">{t('Expense category', 'Categoría de gasto')}</th><th scope="col">{t('Classification', 'Clasificación')}</th><th scope="col">{t('Type', 'Tipo')}</th><th scope="col">{t('Registered amount', 'Importe registrado')}</th></tr></thead><tbody>{result.data.currencies.flatMap(group => (group.cardExpenses ?? []).map(expense => <tr key={`${group.currency}-${expense.id}`}><td>{expense.effectiveOn}</td><td><Link href={`${base}/cards/${encodeURIComponent(expense.cardId)}?${new URLSearchParams({positionAsOf: result.data.asOf})}`}>{expense.cardName}</Link></td><td>{expense.categoryName}</td><td>{expense.classification === 'fixed' ? t('Fixed', 'Fijo') : t('Variable', 'Variable')}</td><td>{expense.adjustmentType === 'interest' ? t('Interest', 'Interés') : t('Fee', 'Comisión')}</td><td>{group.currency} {formatExactMinor(expense.amountMinor, group.decimals ?? 0, locale)}</td></tr>))}</tbody></table></div>}
      </section>
    </>}
  </div>
}

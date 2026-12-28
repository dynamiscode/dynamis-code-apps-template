import { useEffect, useState, type ReactNode } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { z } from 'zod'
import { loadObligations, type ObligationsReport } from '../../../../server/finance-obligations'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { InternalLink as Link } from './-internal-link'
import { ResponsiveRow, ResponsiveTable } from '../../../../components/ResponsiveTable'
import { MoneyRows } from './-money-list'
import { moneyLinks } from '../../../../components/MoneyNavigation'
import { detailQuery, pendingSource } from '../../../../components/finance-obligations-return'

export function dueItems(data: ObligationsReport) {
  const rows = data.supplierBills.flatMap(group => group.items
    .filter(item => !item.settledAfterCutoff)
    .map(item => ({
      section: 'payables' as const, id: item.id, installmentId: undefined, name: [item.supplierName,item.documentNumber].filter(Boolean).join(' · '),
      date: item.dueOn, currency: group.currency, decimals: group.decimals, amount: item.amountMinor,
    })))
  const scheduled = data.upcoming.flatMap(group => group.items.filter(item=>item.kind!=='supplier_bill').map(item=>({
    section: item.kind==='card_statement'?'cards' as const:'debts' as const, id:item.sourceId,
    installmentId: item.installmentId,
    name:[item.name,item.reference,item.installmentId].filter(Boolean).join(' · '),date:item.dueOn,
    currency:group.currency,decimals:group.decimals,amount:item.scheduledMinor,
  })))
  const known = new Set(scheduled.map(row=>row.section+row.id))
  for (const group of [...data.cardDebt,...data.loans]) {
    for(const item of group.items) {
      const section = 'name' in item ? 'cards' : 'debts'
      if(!known.has(section+item.id)) scheduled.push({section,id:item.id,name:'name' in item?item.name:item.counterparty,
        installmentId:undefined,date:'',currency:group.currency,decimals:group.decimals,amount:item.amountMinor})
    }
  }
  return [...rows,...scheduled].sort((a,b)=>a.date.localeCompare(b.date)).map(item=>({
    ...item, source: pendingSource(item.section, item.id, item.installmentId),
    when: !item.date?'unknown':item.date<data.cutoff?'late':item.date===data.cutoff?'today':'next',
  }))
}

const searchSchema = z.object({ kind: z.enum(['payables','cards','debts','receivables']).optional().catch(undefined), cutoff: z.string().optional().catch(undefined) })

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
  loaderDeps: ({ search }) => ({ cutoff: search.cutoff ?? '', kind: search.kind }),
  staleTime: 0,
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return { status: 'denied' as const, columns: {} as ColumnPrefsByList }
    const result = await loadObligations({ data: { workspaceId, cutoff: deps.cutoff } })
    if (result.status === 'signed-out') {
      const query = new URLSearchParams({ cutoff: deps.cutoff })
      if (deps.kind) query.set('kind', deps.kind)
      throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/obligations?${query}` })
    }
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
  const navigate = Route.useNavigate()
  const workspace = Route.useRouteContext().shell?.workspaces.find(w => String(w.id) === workspaceId)
  const links = workspace ? moneyLinks(workspace, locale).more : []
  const contextual = (path: 'payables' | 'suppliers' | 'expected-expenses' | 'cards' | 'debts') => {
    const item = links.find(link => link.path === `finance/${path}`)
    return item && <Link className="py-2 text-sm underline" href={item.href}>{item.label}</Link>
  }
  const collections = !search.cutoff && search.kind === 'receivables'
  useEffect(() => {
    if (search.cutoff || collections) return
    const key = location.pathname + location.search
    const frame = requestAnimationFrame(() => {
      let source
      try {
        source = sessionStorage.getItem(key)
        sessionStorage.removeItem(key)
      } catch { return }
      if (!source) return
      const target = document.querySelector<HTMLElement>(`[data-pending-source="${CSS.escape(source)}"]`) ?? document.getElementById('pending-title')
      target?.focus({ preventScroll: true })
      target?.scrollIntoView({ block: 'center' })
    })
    return () => cancelAnimationFrame(frame)
  }, [workspaceId, search.kind, search.cutoff, collections])
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/finance`
  const date = result.status === 'ok' ? result.data.cutoff : search.cutoff ?? ''
  const failureMessage = result.status === 'invalid' ? t('Enter a valid cutoff date.', 'Introduce una fecha de corte válida.')
    : result.status === 'denied' ? t('Access limited. Obligations are unavailable because complete access to their source records cannot be confirmed.', 'Acceso limitado. Las obligaciones no están disponibles porque no se puede confirmar el acceso completo a sus registros de origen.')
    : result.status === 'unresolved' ? t('Historical obligations require reconciliation or missing correction dates to be resolved by an authorized user.', 'Las obligaciones históricas requieren conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')
    : result.status === 'unavailable' ? t('Obligations are unavailable. Try again.', 'Las obligaciones no están disponibles. Inténtalo de nuevo.') : ''
  const data = result.status === 'ok' && result.data.status === 'available' ? result.data : null
  const kinds = {payables:t('Supplier bills','Facturas de proveedores'),cards:t('Cards','Tarjetas'),debts:t('Loans','Préstamos')}
  const due = data && !search.cutoff ? dueItems(data).filter(item=>!search.kind || item.section===search.kind) : []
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
    <h1 id="pending-title" tabIndex={-1} className="text-2xl font-bold">{search.cutoff?t('Obligations at cutoff', 'Obligaciones a la fecha de corte'):t('Pending','Pendientes')}</h1>
    {search.cutoff?<Link className="underline" href={base+'/obligations'}>{t('Current tasks','Pendientes actuales')}</Link>:<>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <label>{t('Show','Mostrar')}{' '}
          <select className="min-h-11 font-medium" value={search.kind ?? ''} onChange={event => {
            const kind = searchSchema.parse({kind: event.target.value}).kind
            void navigate({ search: { kind } })
          }}>
            <option value="">{t('Payments due','Pagos por vencer y vencidos')}</option>
            {links.some(link => link.path === 'finance/receivables') && <option value="receivables">{t('Receivables','Por cobrar')}</option>}
            {Object.entries(kinds).map(([key,title]) => <option key={key} value={key}>{title}</option>)}
          </select>
        </label>
        {!search.kind && contextual('expected-expenses')}
        {search.kind === 'payables' && <>{contextual('payables')}{contextual('suppliers')}</>}
        {search.kind === 'cards' && contextual('cards')}
        {search.kind === 'debts' && contextual('debts')}
      </div>
      {collections ? <MoneyRows workspaceId={workspaceId} kind="receivables" es={locale === 'es'} /> : data && <><p>{t('Bills by due date. Card minimums and loan installments through','Facturas por vencimiento. Mínimos de tarjeta y cuotas hasta')} {data.upcomingThrough}. {t('Forecasts excluded.','Se excluyen previsiones.')}</p>
      {Object.entries({late:t('Overdue','Vencido'),today:t('Today','Hoy')+' · '+date,next:t('Upcoming','Próximo'),unknown:t('No date in this window','Sin fecha en esta ventana')}).map(([key,title])=>{
        const items=due.filter(item=>item.when===key)
        if (!items.length) return null
        return <section key={key}><h2 className="text-lg font-semibold">{title} ({items.length})</h2>
          <ul>{items.map((item,i)=><li key={i}><Link data-pending-source={item.source} className="flex flex-wrap justify-between gap-2 border-b py-3 underline"
            href={base+'/'+item.section+'/'+encodeURIComponent(item.id)+detailQuery({
              obligationsKind: search.kind ? item.section : 'all', obligationsInstallment: item.installmentId,
            })}>
            <span>{item.date} · {kinds[item.section]} · {item.name}</span>
            <span className="tabular-nums">{!item.date&&t('Balance · ','Saldo · ')}{formatExactMinor(item.amount,item.decimals,locale)} {item.currency}</span>
          </Link></li>)}</ul></section>
      })}{!due.length && <p role="status">{t('No payments due in this view.', 'No hay pagos pendientes en esta vista.')}</p>}</>}
    </>}
    {!collections && <details open={!!search.cutoff || result.status === 'invalid'}>
    <summary className="cursor-pointer py-2 font-medium">{t('Historical report','Consulta histórica')}</summary>
    <p>{t('Later payments do not reduce debt at cutoff. This report does not verify bank settlement.','Los pagos posteriores no reducen la deuda al corte. Este informe no verifica la liquidación bancaria.')}</p>
    <form method="get" className="flex flex-wrap items-end gap-3">
      <label>{t('Cutoff date', 'Fecha de corte')} <input type="date" name="cutoff" defaultValue={date} required aria-describedby={result.status === 'invalid' ? 'obligations-error' : undefined}/></label>
      <button className={buttonVariants()} type="submit">{t('Show obligations', 'Mostrar obligaciones')}</button>
    </form>
    </details>}
    {!collections && failureMessage && <p id="obligations-error" role="alert">{failureMessage}</p>}
    {!collections && result.status === 'ok' && result.data.status !== 'available' && <p role="alert">{result.data.status === 'restricted' ? t('Access limited. Obligations and upcoming amounts are hidden because complete access to every source record cannot be confirmed.', 'Acceso limitado. Las obligaciones y los importes próximos están ocultos porque no se puede confirmar el acceso completo a cada registro de origen.') : t('Historical obligations require reconciliation or missing correction dates to be resolved by an authorized user.', 'Las obligaciones históricas requieren conciliación o que una persona autorizada resuelva las fechas de corrección faltantes.')}</p>}
    {data && search.cutoff && <>
      <p>{t('Cutoff', 'Fecha de corte')}: {data.cutoff}. {t('Upcoming window', 'Ventana próxima')}: {data.cutoff} – {data.upcomingThrough} ({t('inclusive, workspace-local dates', 'fechas locales del espacio, inclusivas')}). {t('Results may be stale after later entries or corrections; refresh to update.', 'Los resultados pueden quedar desactualizados tras registros o correcciones posteriores; actualiza para verlos.')}</p>
      {empty && <p role="status">{t('No outstanding obligations or upcoming amounts for this cutoff.', 'No hay obligaciones pendientes ni importes próximos para esta fecha de corte.')}</p>}
      {totalRows.length > 0 && <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Debt at cutoff by currency', 'Deuda a la fecha de corte por moneda')}</h2>
        <p>{t('Currencies are never combined or converted.', 'Las monedas nunca se combinan ni convierten.')}</p>
        {totalPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations" csrf={csrf} columns={totalPrefs} options={totalColumnOptions} fixedKeys={totalPrefs.fixed ?? ['currency']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Debt at cutoff by currency', 'Deuda a la fecha de corte por moneda')}`} panelId="obligations-totals-columns" onColumnsChange={updateColumns('finance.obligations')} />
        </div>}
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
        {data.supplierBills.length > 0 && supplierBillPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.supplier_bills" csrf={csrf} columns={supplierBillPrefs} options={supplierBillColumnOptions} fixedKeys={supplierBillPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Supplier bills', 'Facturas de proveedores')}`} panelId="obligations-supplier-bills-columns" onColumnsChange={updateColumns('finance.obligations.supplier_bills')} />
        </div>}
        {data.supplierBills.length === 0 ? <p>{t('No outstanding supplier bills at this cutoff.', 'No hay facturas de proveedores pendientes en esta fecha de corte.')}</p> : data.supplierBills.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <ResponsiveTable name={t('Supplier bills', 'Facturas de proveedores') + ' · ' + group.currency} columns={supplierBillColumns}>
            {group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <Link href={sourceLink('payables', item.id, 'record-payment')}>{item.supplierName}{item.documentNumber ? ` · ${item.documentNumber}` : ''}</Link>,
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
        {data.cardDebt.length > 0 && cardDebtPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.card_debt" csrf={csrf} columns={cardDebtPrefs} options={cardDebtColumnOptions} fixedKeys={cardDebtPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Card debt', 'Deuda de tarjetas')}`} panelId="obligations-card-debt-columns" onColumnsChange={updateColumns('finance.obligations.card_debt')} />
        </div>}
        {data.cardDebt.length === 0 ? <p>{t('No card debt at this cutoff.', 'No hay deuda de tarjetas en esta fecha de corte.')}</p> : data.cardDebt.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <ResponsiveTable name={t('Card debt', 'Deuda de tarjetas') + ' · ' + group.currency} columns={cardDebtColumns}>
            {group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <Link href={sourceLink('cards', item.id, 'record-card-payment')}>{item.name}</Link>,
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
        {data.loans.length > 0 && loanPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.loans" csrf={csrf} columns={loanPrefs} options={loanColumnOptions} fixedKeys={loanPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Loans', 'Préstamos')}`} panelId="obligations-loans-columns" onColumnsChange={updateColumns('finance.obligations.loans')} />
        </div>}
        {data.loans.length === 0 ? <p>{t('No loans at this cutoff.', 'No hay préstamos en esta fecha de corte.')}</p> : data.loans.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <ResponsiveTable name={t('Loans', 'Préstamos') + ' · ' + group.currency} columns={loanColumns}>
            {group.items.map(item => {
              const cells: Record<string, ReactNode> = {
                source: <Link href={sourceLink('debts', item.id, 'record-principal-repayment')}>{item.counterparty}</Link>,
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
        {data.upcoming.length > 0 && upcomingPrefs && <div className="flex flex-wrap items-center gap-2">
          <ServerColumnSelector workspaceId={Number(workspaceId)} listKey="finance.obligations.upcoming" csrf={csrf} columns={upcomingPrefs} options={upcomingColumnOptions} fixedKeys={upcomingPrefs.fixed ?? ['source']} locale={locale} ariaLabel={`${t('Columns', 'Columnas')}: ${t('Upcoming amounts due', 'Importes próximos a vencer')}`} panelId="obligations-upcoming-columns" onColumnsChange={updateColumns('finance.obligations.upcoming')} />
        </div>}
        {data.upcoming.length === 0 ? <p>{t('No amounts due in this window.', 'No hay importes pendientes en esta ventana.')}</p> : data.upcoming.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <ResponsiveTable name={t('Upcoming amounts due', 'Importes próximos a vencer') + ' · ' + group.currency} columns={upcomingColumns} footer={
            upcomingColumns.length > 0 && <tfoot><tr>{scheduledIndex > 0 ? <>
              <th scope="row" colSpan={scheduledIndex}>{t('Total scheduled', 'Total previsto')}</th>
              <td className="text-right">{formatExactMinor(group.scheduledMinor, group.decimals, locale)} {group.currency}</td>
              {upcomingColumns.slice(scheduledIndex + 1).map(column => <td key={column.key}></td>)}
            </> : <th scope="row" colSpan={upcomingColumns.length}>{t('Total scheduled', 'Total previsto')}: {formatExactMinor(group.scheduledMinor, group.decimals, locale)} {group.currency}</th>}</tr></tfoot>
          }>
            {group.items.map(item => {
              const section = item.kind === 'supplier_bill' ? 'payables' : item.kind === 'card_statement' ? 'cards' : 'debts'
              const anchor = section === 'payables' ? 'record-payment' : section === 'cards' ? 'record-card-payment' : 'record-principal-repayment'
              const cells: Record<string, ReactNode> = {
                dueOn: item.dueOn,
                source: <Link href={sourceLink(section, item.sourceId, anchor)}>{item.name}{item.documentNumber ? ` · ${item.documentNumber}` : ''}{item.reference ? ` · ${item.reference}` : ''}{item.installmentId ? ` · ${t('Installment', 'Cuota')} ${item.installmentId}` : ''}</Link>,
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

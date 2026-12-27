import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { loadObligations, type ObligationsReport } from '../../../../server/finance-obligations'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'
import { buttonVariants } from '../../../../components/ui/button'
import { InternalLink as Link } from './-internal-link'
import { MoneyRows } from './-money-list'
import { moneyLinks } from '../../../../components/MoneyNavigation'

export function dueItems(data: ObligationsReport) {
  const rows = data.supplierBills.flatMap(group => group.items
    .filter(item => !item.settledAfterCutoff)
    .map(item => ({
      section: 'payables' as const, id: item.id, name: [item.supplierName,item.documentNumber].filter(Boolean).join(' · '),
      date: item.dueOn, currency: group.currency, decimals: group.decimals, amount: item.amountMinor,
    })))
  const scheduled = data.upcoming.flatMap(group => group.items.filter(item=>item.kind!=='supplier_bill').map(item=>({
    section: item.kind==='card_statement'?'cards' as const:'debts' as const, id:item.sourceId,
    name:[item.name,item.reference,item.installmentId].filter(Boolean).join(' · '),date:item.dueOn,
    currency:group.currency,decimals:group.decimals,amount:item.scheduledMinor,
  })))
  const known = new Set(scheduled.map(row=>row.section+row.id))
  for (const group of [...data.cardDebt,...data.loans]) {
    for(const item of group.items) {
      const section = 'name' in item ? 'cards' : 'debts'
      if(!known.has(section+item.id)) scheduled.push({section,id:item.id,name:'name' in item?item.name:item.counterparty,
        date:'',currency:group.currency,decimals:group.decimals,amount:item.amountMinor})
    }
  }
  return [...rows,...scheduled].sort((a,b)=>a.date.localeCompare(b.date)).map(item=>({
    ...item, when: !item.date?'unknown':item.date<data.cutoff?'late':item.date===data.cutoff?'today':'next',
  }))
}

const searchSchema = z.object({ kind: z.enum(['payables','cards','debts','receivables']).optional().catch(undefined), cutoff: z.string().optional().catch(undefined) })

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
  const navigate = Route.useNavigate()
  const workspace = Route.useRouteContext().shell?.workspaces.find(w => String(w.id) === workspaceId)
  const links = workspace ? moneyLinks(workspace, locale).more : []
  const contextual = (path: string) => {
    const item = links.find(link => link.href === base + '/' + path)
    return item && <Link className="py-2 text-sm underline" href={item.href}>{item.label}</Link>
  }
  const collections = !search.cutoff && search.kind === 'receivables'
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
  return <div className="space-y-6">
    <h1 className="text-2xl font-bold">{search.cutoff?t('Obligations at cutoff', 'Obligaciones a la fecha de corte'):t('Pending','Pendientes')}</h1>
    {search.cutoff?<Link className="underline" href={base+'/obligations'}>{t('Current tasks','Pendientes actuales')}</Link>:<>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <label>{t('Show','Mostrar')}{' '}
          <select className="min-h-11 font-medium" value={search.kind ?? ''} onChange={event => {
            const kind = searchSchema.parse({kind: event.target.value}).kind
            void navigate({ search: { kind } })
          }}>
            <option value="">{t('Payments due','Pagos por vencer y vencidos')}</option>
            {links.some(item => item.href === base + '/receivables') && <option value="receivables">{t('Receivables','Por cobrar')}</option>}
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
          <ul>{items.map((item,i)=><li key={i}><Link className="flex flex-wrap justify-between gap-2 border-b py-3 underline" href={base+'/'+item.section+'/'+encodeURIComponent(item.id)}>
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
        <div className="overflow-x-auto"><table className="w-full text-left">
          <thead><tr><th scope="col">{t('Currency', 'Moneda')}</th><th scope="col">{t('Supplier bills', 'Facturas de proveedores')}</th><th scope="col">{t('Card debt', 'Deuda de tarjetas')}</th><th scope="col">{t('Loans', 'Préstamos')}</th><th scope="col">{t('Total', 'Total')}</th></tr></thead>
          <tbody>{totalRows.map(row => <tr key={row.currency}><th scope="row">{row.currency}</th><td>{formatExactMinor(row.bills.toString(), row.decimals, locale)} {row.currency}</td><td>{formatExactMinor(row.cards.toString(), row.decimals, locale)} {row.currency}</td><td>{formatExactMinor(row.loans.toString(), row.decimals, locale)} {row.currency}</td><td>{formatExactMinor((row.bills + row.cards + row.loans).toString(), row.decimals, locale)} {row.currency}</td></tr>)}</tbody>
        </table></div>
      </section>}
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Supplier bills', 'Facturas de proveedores')}</h2>
        {data.supplierBills.length === 0 ? <p>{t('No outstanding supplier bills at this cutoff.', 'No hay facturas de proveedores pendientes en esta fecha de corte.')}</p> : data.supplierBills.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr><th scope="col">{t('Source record', 'Registro de origen')}</th><th scope="col">{t('Effective date', 'Fecha efectiva')}</th><th scope="col">{t('Due date', 'Vencimiento')}</th><th scope="col">{t('Amount', 'Importe')}</th><th scope="col">{t('Status', 'Estado')}</th></tr></thead>
            <tbody>{group.items.map(item => <tr key={item.id}>
              <td><Link href={sourceLink('payables', item.id, 'record-payment')}>{item.supplierName}{item.documentNumber ? ` · ${item.documentNumber}` : ''}</Link></td>
              <td>{item.effectiveOn}</td><td>{item.dueOn}</td>
              <td>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</td>
              <td><p>{item.settledAfterCutoff ? `${t('Settled after cutoff', 'Saldada después de la fecha de corte')}${item.settledOn ? ` · ${item.settledOn}` : ''}` : item.status === 'overdue' ? t('Overdue', 'Vencida') : t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</td>
            </tr>)}</tbody>
          </table></div>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Card debt', 'Deuda de tarjetas')}</h2>
        {data.cardDebt.length === 0 ? <p>{t('No card debt at this cutoff.', 'No hay deuda de tarjetas en esta fecha de corte.')}</p> : data.cardDebt.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr><th scope="col">{t('Source record', 'Registro de origen')}</th><th scope="col">{t('Effective date', 'Fecha efectiva')}</th><th scope="col">{t('Amount', 'Importe')}</th><th scope="col">{t('Status', 'Estado')}</th></tr></thead>
            <tbody>{group.items.map(item => <tr key={item.id}>
              <td><Link href={sourceLink('cards', item.id, 'record-card-payment')}>{item.name}</Link></td>
              <td>{item.effectiveOn}</td>
              <td>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</td>
              <td><p>{t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</td>
            </tr>)}</tbody>
          </table></div>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Loans', 'Préstamos')}</h2>
        {data.loans.length === 0 ? <p>{t('No loans at this cutoff.', 'No hay préstamos en esta fecha de corte.')}</p> : data.loans.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <p>{t('Total', 'Total')}: {formatExactMinor(group.amountMinor, group.decimals, locale)} {group.currency}</p>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr><th scope="col">{t('Source record', 'Registro de origen')}</th><th scope="col">{t('Effective date', 'Fecha efectiva')}</th><th scope="col">{t('Principal outstanding', 'Principal pendiente')}</th><th scope="col">{t('Status', 'Estado')}</th></tr></thead>
            <tbody>{group.items.map(item => <tr key={item.id}>
              <td><Link href={sourceLink('debts', item.id, 'record-principal-repayment')}>{item.counterparty}</Link></td>
              <td>{item.effectiveOn}</td>
              <td>{formatExactMinor(item.amountMinor, group.decimals, locale)} {group.currency}</td>
              <td><p>{t('Outstanding', 'Pendiente')}</p>{laterPayments(group, item.laterPayments)}</td>
            </tr>)}</tbody>
          </table></div>
        </section>)}
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">{t('Upcoming amounts due', 'Importes próximos a vencer')}</h2>
        <p>{t('Due from', 'Vencen desde')} {data.cutoff} {t('through', 'hasta')} {data.upcomingThrough} ({t('inclusive', 'inclusivo')}). {t('Scheduled payments are shown separately from full principal.', 'Los pagos previstos se muestran por separado del principal total.')}</p>
        {data.upcoming.length === 0 ? <p>{t('No amounts due in this window.', 'No hay importes pendientes en esta ventana.')}</p> : data.upcoming.map(group => <section key={group.currency} className="space-y-2">
          <h3 className="font-semibold">{group.currency}</h3>
          <div className="overflow-x-auto"><table className="w-full text-left">
            <thead><tr><th scope="col">{t('Due date', 'Vencimiento')}</th><th scope="col">{t('Source record', 'Registro de origen')}</th><th scope="col">{t('Kind', 'Tipo')}</th><th scope="col">{t('Scheduled amount', 'Importe previsto')}</th><th scope="col">{t('Full principal', 'Principal total')}</th></tr></thead>
            <tbody>{group.items.map(item => {
              const section = item.kind === 'supplier_bill' ? 'payables' : item.kind === 'card_statement' ? 'cards' : 'debts'
              const anchor = section === 'payables' ? 'record-payment' : section === 'cards' ? 'record-card-payment' : 'record-principal-repayment'
              return <tr key={`${item.kind}-${item.sourceId}-${item.installmentId ?? ''}-${item.dueOn}`}>
                <td>{item.dueOn}</td>
                <td><Link href={sourceLink(section, item.sourceId, anchor)}>{item.name}{item.documentNumber ? ` · ${item.documentNumber}` : ''}{item.reference ? ` · ${item.reference}` : ''}{item.installmentId ? ` · ${t('Installment', 'Cuota')} ${item.installmentId}` : ''}</Link></td>
                <td>{upcomingKind(item.kind)}</td>
                <td>{formatExactMinor(item.scheduledMinor, group.decimals, locale)} {group.currency}</td>
                <td>{formatExactMinor(item.principalMinor, group.decimals, locale)} {group.currency}</td>
              </tr>
            })}</tbody>
            <tfoot><tr><th scope="row" colSpan={3}>{t('Total scheduled', 'Total previsto')}</th><td>{formatExactMinor(group.scheduledMinor, group.decimals, locale)} {group.currency}</td><td></td></tr></tfoot>
          </table></div>
        </section>)}
      </section>
    </>}
  </div>
}

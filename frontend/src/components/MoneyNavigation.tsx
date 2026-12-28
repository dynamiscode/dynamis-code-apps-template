import { useEffect, useRef, useState } from 'react'
import { Dialog } from './ui/dialog'
import { Collapsible } from './ui/collapsible'
import { useMatch } from '@tanstack/react-router'
import type { CommandDestination } from './CommandPalette'
import type { ShellWorkspace } from '../server/private-ui-types'
import { factsFromWorkspace, visiblePages } from '../settings/facts'

export function moneyLinks(workspace: ShellWorkspace, locale: string) {
  const permissions = new Set(workspace.permissions)
  const can = (name: string) => permissions.has(name)
  const finance = workspace.features.includes('finance')
  const read = finance && can('finance_accounts:read')
  const bills = finance && can('payables:read')
  const base = '/workspaces/' + workspace.id
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const tx = workspace.features.includes('transactions')
  const link = <Path extends string,>(path: Path, en: string, es: string, visible: boolean, keywords: string[] = []) => ({
    path,
    href: base + '/' + path,
    label: t(en, es),
    keywords,
    visible,
  })
  const tabs = [
    link('finance', 'Overview', 'Resumen', true),
    link('finance/obligations', 'Pending', 'Pendientes', read, ['vencimientos', 'due dates']),
    link('transactions', 'Transactions', 'Movimientos', tx && (can('transactions:read') || can('transactions:create')), ['transacciones']),
  ].filter(item => item.visible)
  const groups = [
    { title: t('Collections and payments', 'Cobros y pagos'), links: [
      link('finance/receivables', 'Receivables', 'Por cobrar', read, ['abono', 'recibo', 'receipt', 'cartera', 'cobranza', 'collections']),
      link('finance/payables', 'Payables', 'Por pagar', bills, ['abono', 'factura', 'payment']),
      link('finance/expected-expenses', 'Expected expenses', 'Gastos previstos', bills),
      link(
        'finance/suppliers',
        'Suppliers',
        'Proveedores',
        finance && (can('suppliers:read') || can('suppliers:create')),
      ),
    ] },
    { title: t('Balances and debt', 'Saldos y deudas'), links: [
      link('finance/accounts', 'Accounts', 'Cuentas', read || (finance && can('finance_accounts:create')), ['caja', 'banco', 'cash', 'bank', 'tesorería', 'transferencias', 'treasury']),
      link('finance/cards', 'Cards', 'Tarjetas', read && ['owner', 'admin'].includes(workspace.role), ['extracto', 'statement', 'cupo', 'credit limit']),
      link('finance/debts', 'Debts and loans', 'Deudas y préstamos', read),
      link('finance/closing', 'Cash closing', 'Cierre de caja', read),
    ] },
    { title: t('Analysis', 'Análisis'), links: [
      link('finance/position', 'Financial position', 'Situación financiera', read),
      link('finance/comparison', 'Comparison', 'Comparación', read),
      link(
        'finance/reports',
        'Reports',
        'Informes',
        read ||
          (finance &&
            can('currencies:read') &&
            ((bills && can('suppliers:read') && can('expense_categories:read')) ||
              (can('inventory:read') && can('catalog_entries:read') && can('prices:read')))),
      ),
    ] },
  ].map(group => ({ ...group, links: group.links.filter(item => item.visible) })).filter(group => group.links.length)
  const more = groups.flatMap(group => group.links)
  const settlements = [
    link('finance/obligations?kind=receivables', 'Collect a payment', 'Cobrar a un cliente',
      read && tx && ['finance_accounts:update', 'transactions:create', 'transactions:read', 'payment_methods:read', 'currencies:read'].every(can),
      ['receipt', 'cobro', 'recibo', 'customer payment']),
    link('finance/payables?filter=open', 'Pay a bill', 'Pagar una factura',
      read && bills && can('payables:create') && can('finance_accounts:update'), ['supplier payment', 'pago a proveedor']),
    link('finance/debts', 'Repay a loan', 'Abonar a un préstamo',
      read && can('finance_accounts:create'), ['repayment', 'abono', 'cuota', 'pagar deuda']),
  ].filter(item => item.visible)
  const paid = t('New transaction', 'Nuevo movimiento')
  const due = t('New receivable or bill', 'Nueva cuenta por cobrar o pagar')
  const other = t('Planned expenses, loans and accounts', 'Gastos previstos, préstamos y cuentas')
  const actions = [
    { ...link('transactions?create=in', 'Income', 'Ingreso', tx && can('transactions:create')), section: paid },
    { ...link('transactions?create=out', 'Expense', 'Gasto', tx && can('transactions:create')), section: paid },
    { ...link('finance/accounts', 'Transfer · Choose account', 'Transferencia · Elegir cuenta', read && can('finance_accounts:update')), section: paid },
    { ...link('finance/receivables/new', 'Money owed to me', 'Me deben', read && can('finance_accounts:create')), section: due },
    { ...link('finance/payables/new', 'Supplier bill', 'Factura por pagar', bills && can('payables:create')), section: due },
    { ...link('finance/expected-expenses/new', 'Forecast · Plan an expense', 'Previsión · Planear un gasto', bills && can('payables:create')), section: other },
    { ...link('finance/debts/new', 'Loan · Record a debt', 'Préstamo · Registrar una deuda', read && can('finance_accounts:create')), section: other },
    { ...link('finance/accounts/new', 'Create account', 'Crear cuenta', finance && can('finance_accounts:create')), section: other },
  ].filter(item => item.visible)
  const names: Record<string, string> = {
    currencies: t('Currencies', 'Monedas'), transactions: t('Transactions', 'Transacciones'),
    paymentMethods: t('Payment methods', 'Métodos de pago'), expenseCategories: t('Expense categories', 'Categorías de gasto'),
    receivableReminders: t('Receivable reminders', 'Recordatorios de cobro'), stripe: 'Stripe',
  }
  const settings = visiblePages(factsFromWorkspace(workspace))
    .filter(page => names[page.id])
    .map(page => ({ label: names[page.id]!, href: page.path.replace('$workspaceId', String(workspace.id)),
      category: t('Configure Money', 'Configurar Dinero'), keywords: [t('Configure Money', 'Configurar Dinero')] }))
  const tasks: ReturnType<typeof link>[] = [...tabs.slice(1), ...more, ...actions, ...settlements]
  if (tx && can('transactions:read')) tasks.push(link('finance', 'Export to Excel', 'Exportar a Excel', true))
  return { tabs, settlements, groups, more, actions, settings, tasks: tasks.map(item => ({ ...item, category: t('Money tasks', 'Tareas de Dinero') })) }
}

export function useMoneyRecords(workspace: ShellWorkspace | null, locale: string, search: string) {
  const suppliers = useMatch({ from: '/workspaces/$workspaceId/finance/suppliers/', shouldThrow: false })
  const accounts = useMatch({ from: '/workspaces/$workspaceId/finance/accounts/', shouldThrow: false })
  const bills = useMatch({ from: '/workspaces/$workspaceId/finance/payables/', shouldThrow: false })
  const tx = useMatch({ from: '/workspaces/$workspaceId/transactions', shouldThrow: false })
  const results: CommandDestination[] = []
  if (!workspace) return results
  const base = '/workspaces/' + workspace.id
  const category = locale === 'es' ? 'Registros de esta página' : 'Records on this page'
  const permissions = new Set(workspace.permissions)
  if (workspace.features.includes('finance')) {
    if (suppliers?.pathname.startsWith(base + '/') && permissions.has('suppliers:read') && suppliers.loaderData?.status === 'ok' && suppliers.loaderData.data.canRead) {
      for (const item of suppliers.loaderData.data.suppliers) results.push({
        category: locale === 'es' ? 'Personas de esta página' : 'People on this page',
        label: item.name + ' · #' + item.id, keywords: ['proveedor', 'supplier'],
        href: base + '/finance/suppliers/' + encodeURIComponent(item.id) + search,
      })
    }
    if (accounts?.pathname.startsWith(base + '/') && permissions.has('finance_accounts:read') && accounts.loaderData?.status === 'ok' && accounts.loaderData.data.canRead) {
      for (const item of accounts.loaderData.data.accounts) results.push({
        category, label: item.name + ' · ' + item.currency + ' · #' + item.id,
        href: base + '/finance/accounts/' + encodeURIComponent(item.id) + search,
      })
    }
    if (bills?.pathname.startsWith(base + '/') && permissions.has('payables:read') && bills.loaderData?.status === 'ok') {
      for (const item of bills.loaderData.data.payables) results.push({
        category, label: (item.documentNumber || item.effectiveOn) + ' · #' + item.id, keywords: ['factura', 'abono', 'bill'],
        href: base + '/finance/payables/' + encodeURIComponent(item.id),
      })
    }
  }
  const page = tx?.loaderData?.page
  if (tx?.pathname.startsWith(base + '/') && workspace.features.includes('transactions') && permissions.has('transactions:read') && page?.status === 'ok' && page.context.mode !== 'create-only') {
    for (const item of page.entries) {
      const params = new URLSearchParams(search)
      params.delete('create')
      params.set('details', item.id)
      results.push({ category, label: item.description + ' · ' + item.occurredOn + ' · #' + item.id, href: base + '/transactions?' + params })
    }
  }
  return results
}

function RecordMoney({ money, es }: { money: ReturnType<typeof moneyLinks>; es: boolean }) {
  const [open, setOpen] = useState(false)
  const label = es ? 'Registrar' : 'Record'
  const choice = (item: { href: string; label: string }) => (
    <a key={item.href} href={item.href} onClick={() => setOpen(false)}
      className="flex min-h-11 items-center rounded-md px-3 hover:bg-muted focus-visible:bg-muted">
      {item.label}
    </a>
  )
  const groups = [...new Set(money.actions.map(item => item.section))]
  return <>
    <button type="button" aria-haspopup="dialog" className="activity-link rounded-md bg-primary text-primary-foreground hover:!bg-primary"
      onClick={() => setOpen(true)}>{label}</button>
    {open && <Dialog open size="sm" title={es ? 'Registrar operación' : 'Record an operation'}
      closeLabel={es ? 'Cerrar' : 'Close'} onClose={() => setOpen(false)}>
      {money.settlements.length > 0 && <section>
        <h3 className="px-3 text-sm font-semibold text-muted-foreground">{es ? 'Cobros y pagos pendientes' : 'Existing balances'}</h3>
        {money.settlements.map(choice)}
      </section>}
      {groups.map(section => {
        const entries = money.actions.filter(item => item.section === section)
        if (entries.length > 1 && section !== groups[0]) return (
          <Collapsible key={section} className="border-t border-border" trigger={section} triggerClassName="text-sm">
            {entries.map(choice)}
          </Collapsible>
        )
        return <section key={section} className="mt-2 border-t border-border pt-3 first:mt-0 first:border-0 first:pt-0">
          <h3 className="px-3 text-sm font-semibold text-muted-foreground">{section}</h3>
          {entries.map(choice)}
        </section>
      })}
    </Dialog>}
  </>
}

export function ActivityNavigation({
  title,
  items,
  locale,
  pathname,
  money,
}: {
  title: string
  items: { href: string; label: string }[]
  locale: string
  pathname: string
  money?: ReturnType<typeof moneyLinks>
}) {
  const es = locale === 'es'
  const section = money?.more.find(item => pathname === item.href || pathname.startsWith(item.href + '/'))
  const current = section ?? items.find(({ href }, index) =>
    pathname === href || (index > 0 && pathname.startsWith(href + '/')))
  const directory = section?.label ?? (pathname.includes('/finance/settlements/')
    ? (es ? 'Liquidación' : 'Settlement')
    : (es ? 'Explorar Dinero' : 'Explore Money'))
  const menu = useRef<HTMLElement>(null)
  useEffect(() => {
    const header = document.querySelector('header')
    const nav = menu.current
    if (!header || !nav) return
    const style = document.documentElement.style
    const observer = new ResizeObserver(() => {
      style.setProperty('--activity-header-height', header.offsetHeight + 'px')
      style.setProperty('--activity-nav-height', nav.offsetHeight + 'px')
    })
    observer.observe(header)
    observer.observe(nav)
    return () => {
      observer.disconnect()
      style.removeProperty('--activity-header-height')
      style.removeProperty('--activity-nav-height')
    }
  }, [])
  useEffect(() => {
    const close = (event: Event) => {
      menu.current?.querySelectorAll('details[open]').forEach(detail => {
        if (!detail.contains(event.target as Node)) detail.removeAttribute('open')
      })
    }
    document.addEventListener('pointerdown', close)
    document.addEventListener('focusin', close)
    return () => {
      document.removeEventListener('pointerdown', close)
      document.removeEventListener('focusin', close)
    }
  }, [])
  const render = (item: (typeof items)[number]) => (
    <a
      key={item.href}
      href={item.href}
      aria-current={current === item ? (pathname === item.href ? 'page' : 'location') : undefined}
      className={
        'activity-link ' + (item === current ? 'chosen' : '')
      }
      onClick={() => {
        menu.current?.querySelector('details[open]')?.removeAttribute('open')
      }}
    >
      {item.label}
    </a>
  )
  const showRecord = money && (money.actions.length > 0 || money.settlements.length > 0) && !/\/finance\/(accounts|payables|receivables)\/[^/]+$/.test(pathname)
  const dropdown = (label: string, groups: ReturnType<typeof moneyLinks>['groups']) => (
    <details name="money-menu" onToggle={event => {
      if (event.currentTarget.open) event.currentTarget.querySelector('.section-links')?.scrollTo(0, 0)
    }} onKeyDown={event => {
      if (event.key === 'Escape') {
        event.currentTarget.open = false
        event.currentTarget.querySelector('summary')?.focus()
      }
    }}>
      <summary className="activity-link cursor-pointer">
        {label} ▾
      </summary>
      <div className="section-links absolute left-0 top-full grid w-full max-w-3xl sm:grid-cols-3 overflow-y-auto rounded-md border border-border bg-background p-1 shadow-pop">
        {groups.map(group => (
          <div key={group.title}>
            <p className="px-2 pt-2 font-semibold text-muted-foreground">{group.title}</p>
            {group.links.map(render)}
          </div>
        ))}
      </div>
    </details>
  )
  return (
    <nav
      ref={menu}
      className="activity-navigation sticky top-0 z-20 bg-background sm:top-(--activity-offset) print:hidden"
      aria-label={title}
    >
      <div className="flex flex-wrap items-center gap-2 border-b border-border py-1 text-sm font-medium">
        <div className="flex flex-wrap">{items.map(render)}</div>
        {money && (money.groups.length > 0 || showRecord) && (
          <div className="flex grow items-center gap-2">
            {money.groups.length > 0 && dropdown(directory, money.groups)}
            {showRecord && <div className="ml-auto"><RecordMoney money={money} es={es} /></div>}
          </div>
        )}
      </div>
    </nav>
  )
}

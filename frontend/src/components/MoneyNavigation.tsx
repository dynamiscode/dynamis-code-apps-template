import { useEffect, useRef } from 'react'
import { useMatch } from '@tanstack/react-router'
import type { CommandDestination } from './CommandPalette'
import type { ShellWorkspace } from '../server/private-ui-types'
import { GROUPS, isSectionVisible } from '../lib/settings-catalog'

export function moneyLinks(workspace: ShellWorkspace, locale: string) {
  const permissions = new Set(workspace.permissions)
  const can = (name: string) => permissions.has(name)
  const finance = workspace.features.includes('finance')
  const read = finance && can('finance_accounts:read')
  const bills = finance && can('payables:read')
  const base = '/workspaces/' + workspace.id
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const tx = workspace.features.includes('transactions')
  const link = (path: string, en: string, es: string, visible: boolean, keywords: string[] = []) => ({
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
  const more = [
    link('finance/receivables', 'Receivables', 'Por cobrar', read, ['abono', 'recibo', 'receipt']),
    link('finance/payables', 'Payables', 'Por pagar', bills, ['abono', 'factura', 'payment']),
    link('finance/accounts', 'Accounts', 'Cuentas', read || (finance && can('finance_accounts:create')), ['caja', 'banco', 'cash', 'bank']),
    link('finance/cards', 'Cards', 'Tarjetas', read && ['owner', 'admin'].includes(workspace.role), ['extracto', 'statement']),
    link('finance/debts', 'Debts and loans', 'Deudas y préstamos', read),
    link('finance/expected-expenses', 'Expected expenses', 'Gastos previstos', bills),
    link(
      'finance/suppliers',
      'Suppliers',
      'Proveedores',
      finance && (can('suppliers:read') || can('suppliers:create')),
    ),
    link('finance/closing', 'Cash closing', 'Cierre de caja', read),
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
  ].filter((item) => item.visible)
  const paid = t('Already happened', 'Ya pasó')
  const due = t('Still pending', 'Queda pendiente')
  const other = t('Other records', 'Otros registros')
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
    currencies: t('Currencies', 'Monedas'), transactionSettings: t('Transactions', 'Transacciones'),
    paymentMethods: t('Payment methods', 'Métodos de pago'), expenseCategories: t('Expense categories', 'Categorías de gasto'),
    receivableReminders: t('Receivable reminders', 'Recordatorios de cobro'), stripe: 'Stripe',
  }
  const settings = GROUPS.flatMap(group => group.sections)
    .filter(section => names[section.key] && isSectionVisible(section, {
      permissions, role: workspace.role, hasFeature: feature => workspace.features.includes(feature),
    }))
    .map(section => ({ label: names[section.key]!, href: section.to.replace('$workspaceId', String(workspace.id)),
      category: t('Configure Money', 'Configurar Dinero'), keywords: [t('Configure Money', 'Configurar Dinero')] }))
  const tasks = [...tabs.slice(1), ...more, ...actions]
  if (tx && can('transactions:read')) tasks.push(link('finance', 'Export to Excel', 'Exportar a Excel', true))
  return { tabs, more, actions, settings, tasks: tasks.map(item => ({ ...item, category: t('Money tasks', 'Tareas de Dinero') })) }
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

export function ActivityNavigation({
  title,
  items,
  locale,
  pathname,
  money,
  onSearch,
}: {
  title: string
  items: { href: string; label: string }[]
  locale: string
  pathname: string
  money?: ReturnType<typeof moneyLinks>
  onSearch?: () => void
}) {
  const es = locale === 'es'
  const pending = /\/finance\/(obligations|receivables|payables|expected-expenses|debts|suppliers|settlements)(\/|$)/.test(pathname)
  const current = money
    ? items.find(item => item.href === pathname)
      ?? (pending ? items.find(item => item.href.endsWith('/obligations')) : undefined)
      ?? items[0]
    : items.find(({ href }, index) => pathname === href || (index > 0 && pathname.startsWith(href + '/')))
  const menu = useRef<HTMLElement>(null)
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
      aria-current={current === item ? 'page' : undefined}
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
  const showRecord = money?.actions.length && !/\/finance\/(accounts|payables|receivables)\/[^/]+$/.test(pathname)
  const dropdown = (label: string, entries: { href: string; label: string; section?: string }[], primary = false) => (
    <details name="money-menu" className="relative" onKeyDown={event => {
      if (event.key === 'Escape') {
        event.currentTarget.open = false
        event.currentTarget.querySelector('summary')?.focus()
      }
    }}>
      <summary className={'activity-link cursor-pointer ' + (primary ? 'rounded-md bg-primary text-primary-foreground hover:!bg-primary' : '')}>
        {label} ▾
      </summary>
      <div className={'absolute top-full max-h-money-menu w-64 max-w-overlay overflow-y-auto rounded-md border border-border bg-background p-1 shadow-pop ' + (primary ? 'right-0' : 'left-0')}>
        {entries.map((item, index) => (
          <div key={item.href}>
            {item.section && item.section !== entries[index - 1]?.section && <strong className="block px-2 pt-2">{item.section}</strong>}
            {render(item)}
          </div>
        ))}
      </div>
    </details>
  )
  return (
    <nav
      ref={menu}
      className="activity-navigation sticky top-0 z-20 bg-background sm:top-(--topbar-h) print:hidden"
      aria-label={title}
    >
      <div className="flex flex-wrap items-center gap-2 border-b border-border py-1 text-sm font-medium">
        <div className="mr-auto flex flex-wrap">
          {money ? items.map(render) : dropdown(title + ' / ' + (current?.label ?? (es ? 'Detalle' : 'Details')), items)}
        </div>
        {(onSearch || showRecord) && <div className="ml-auto flex items-center gap-3">
          {onSearch && <button type="button" className="min-h-11 underline" onClick={onSearch}>{es ? 'Buscar' : 'Search'}</button>}
          {showRecord ? dropdown(es ? 'Registrar' : 'Record', money.actions, true) : null}
        </div>}
      </div>
    </nav>
  )
}

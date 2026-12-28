import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { ActivityNavigation, moneyLinks } from './MoneyNavigation'

const reader = {
  id: 42, role: 'member', features: ['finance', 'transactions'],
  permissions: ['finance_accounts:read', 'transactions:read', 'payables:read', 'suppliers:read'],
}
const owner = {
  ...reader, role: 'owner',
  permissions: [...reader.permissions, 'finance_accounts:create', 'finance_accounts:update', 'transactions:create',
    'payables:create', 'currencies:read', 'payment_methods:read', 'expense_categories:read', 'webhooks:manage'],
}
const render = (workspace, path) => {
  const money = moneyLinks(workspace, 'es')
  return renderToStaticMarkup(createElement(ActivityNavigation, {
    title: 'Dinero', pathname: '/workspaces/42/' + path, items: money.tabs, money, locale: 'es',
  }))
}

test('three primary destinations keep existing routes, including nested document locations', () => {
  const money = moneyLinks(owner, 'es')
  expect(money.tabs.map(item => item.label)).toEqual(['Resumen', 'Pendientes', 'Movimientos'])
  const paths = ['finance', 'transactions', ...['accounts', 'cards', 'receivables', 'payables', 'suppliers',
    'closing', 'comparison', 'reports', 'debts', 'position', 'obligations', 'expected-expenses'].map(path => 'finance/' + path)]
  for (const path of paths) {
    const html = render(owner, path)
    const primary = html.replace(/<details[^>]*>[\s\S]*?<\/details>/g, '')
    expect(primary.match(/<a /g)).toHaveLength(3)
    expect(html).not.toContain('Dinero / ')
    expect(html).not.toContain('Configurar Dinero')
    expect(html).toContain('href="/workspaces/42/' + path + '" aria-current="page"')
    const section = money.more.find(item => item.href === '/workspaces/42/' + path)
    expect(html.match(/<summary[^>]*>(.*?)<\/summary>/)?.[1]).toContain(section?.label ?? 'Explorar Dinero')
    expect(html.match(/aria-current="page"/g)).toHaveLength(1)
  }
  const bill = render(owner, 'finance/payables/93')
  expect(bill).toContain('href="/workspaces/42/finance/payables" aria-current="location"')
  expect(bill).not.toContain('aria-current="page"')
  expect(bill).not.toContain('Registrar')
  expect(bill).not.toContain('?create=')
})

test('engagement views are directly visible and only the selected view is current', () => {
  const items = ['List', 'Board', 'Actions'].map(label => ({ label, href: '/' + label.toLowerCase() }))
  for (const item of items) {
    const html = renderToStaticMarkup(createElement(ActivityNavigation, {
      title: 'Engagements', pathname: item.href, items, locale: 'en',
    }))
    expect(html).not.toContain('<details')
    expect(html.match(/<a /g)).toHaveLength(3)
    expect(html).toContain(`href="${item.href}" aria-current="page"`)
  }
})

test('record and configuration links respect permissions and feature flags', () => {
  expect(render(reader, 'finance')).not.toContain('/finance/cards')
  expect(render({ ...reader, features: ['transactions'] }, 'transactions')).not.toContain('<details')
  expect(render(owner, 'finance')).toContain('aria-haspopup="dialog"')
  expect(moneyLinks(owner, 'es').actions.map(item => item.href)).toEqual(expect.arrayContaining([
    '/workspaces/42/transactions?create=in', '/workspaces/42/transactions?create=out',
  ]))
  expect(moneyLinks(owner, 'es').settings).toHaveLength(6)
  expect(moneyLinks(reader, 'es').actions).toEqual([])
  expect(moneyLinks(reader, 'es').tasks.some(item => item.href.includes('/cards'))).toBe(false)
  expect(moneyLinks({ ...owner, features: [] }, 'es').tasks).toEqual([])
})

test('existing balances lead to record selection and enforce permissions in search and the dialog', () => {
  const money = moneyLinks(owner, 'es')
  expect(money.settlements.map(item => item.href)).toEqual([
    '/workspaces/42/finance/obligations?kind=receivables',
    '/workspaces/42/finance/payables?filter=open',
    '/workspaces/42/finance/debts',
  ])
  for (const [index, permission] of ['payment_methods:read', 'payables:create', 'finance_accounts:create'].entries()) {
    const restricted = moneyLinks({ ...owner, permissions: owner.permissions.filter(p => p !== permission) }, 'es')
    const label = money.settlements[index].label
    expect(money.tasks.some(item => item.label === label)).toBe(true)
    expect(restricted.tasks.some(item => item.label === label)).toBe(false)
    expect(restricted.settlements).toHaveLength(2)
  }
  expect(moneyLinks(reader, 'en').settlements).toEqual([])
  expect(render(reader, 'finance')).not.toContain('Registrar')
})

test('contextual destinations use the same links as search for partial access', () => {
  const money = moneyLinks({ ...reader, permissions: ['payables:read', 'finance_accounts:create'] }, 'es')
  const destination = path => [...money.more, ...money.actions].find(item => item.path === path)
  expect(destination('finance/suppliers')).toBeUndefined()
  expect(destination('finance/receivables')).toBeUndefined()
  for (const path of ['finance/accounts/new', 'finance/payables', 'finance/expected-expenses']) {
    const item = destination(path)
    expect(item.href).toBe('/workspaces/42/' + path)
    expect(money.tasks).toContainEqual(expect.objectContaining(item))
  }
})

test('search synonyms resolve to pages and never submit money operations', () => {
  const { tasks } = moneyLinks(reader, 'es')
  for (const term of ['abono', 'excel', 'proveedor', 'caja']) {
    const matches = tasks.filter(item => [item.label, ...item.keywords].join(' ').toLowerCase().includes(term))
    expect(matches.length).toBeGreaterThan(0)
    for (const item of matches) expect(item.href).toMatch(/^\/workspaces\/42\/finance(\/\w+)?$/)
  }
})

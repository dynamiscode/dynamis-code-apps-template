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
    const active = /obligations|payables|receivables|suppliers|debts|expected-expenses/.test(path)
      ? 'finance/obligations' : path === 'transactions' ? path : 'finance'
    expect(primary).toContain('href="/workspaces/42/' + active + '" aria-current="page"')
    expect(html.match(/aria-current="page"/g)).toHaveLength(1)
  }
  const bill = render(owner, 'finance/payables/93')
  expect(bill).toContain('href="/workspaces/42/finance/obligations" aria-current="page"')
  expect(bill).not.toContain('Registrar ▾')
  expect(bill).not.toContain('?create=')
})

test('record and configuration links respect permissions and feature flags', () => {
  expect(render(owner, 'finance')).toContain('/transactions?create=in')
  expect(render(owner, 'finance')).toContain('/transactions?create=out')
  expect(moneyLinks(owner, 'es').settings).toHaveLength(6)
  expect(moneyLinks(reader, 'es').actions).toEqual([])
  expect(moneyLinks(reader, 'es').tasks.some(item => item.href.includes('/cards'))).toBe(false)
  expect(moneyLinks({ ...owner, features: [] }, 'es').tasks).toEqual([])
})

test('search synonyms resolve to pages and never submit money operations', () => {
  const { tasks } = moneyLinks(reader, 'es')
  for (const term of ['abono', 'excel', 'proveedor', 'caja']) {
    const matches = tasks.filter(item => [item.label, ...item.keywords].join(' ').toLowerCase().includes(term))
    expect(matches.length).toBeGreaterThan(0)
    for (const item of matches) expect(item.href).toMatch(/^\/workspaces\/42\/finance(\/\w+)?$/)
  }
})

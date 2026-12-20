import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { FinanceExpenseSource } from './FinanceExpenseSource'

const source = { id: '123', name: 'Used supplies', documentNumber: '', registeredMinor: '500', paidMinor: '0', outstandingMinor: '0' }
const render = extra => renderToStaticMarkup(createElement(FinanceExpenseSource, { source: { ...source, ...extra }, workspaceId: '8', asOf: '2026-12-01', locale: 'en' }))

test('inventory consumption links to its catalog item, not an unrelated payable', () => {
  expect(render({ sourceType: 'inventory_consumption', catalogEntryId: 'item/1' })).toBe('<a href="/workspaces/8/catalog?entry=item%2F1">Used supplies</a>')
  expect(render({ sourceType: 'inventory_consumption' })).toBe('<span>Used supplies</span>')
})

test('payable and bank settlement drill-downs remain available', () => {
  expect(render({ documentNumber: 'INV-1' })).toContain('href="/workspaces/8/finance/payables/123?positionAsOf=2026-12-01"')
  expect(render({ sourceType: 'provider_settlement', settlementId: 'settlement' })).toContain('href="/workspaces/8/finance/settlements/settlement?positionAsOf=2026-12-01"')
})

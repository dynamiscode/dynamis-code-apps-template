import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CatalogStock } from './CatalogStock.tsx'

const purchase = { id: 'purchase', quantity: 3, unitCostMinor: '9007199254740993', currency: 'USD', currencyDecimals: 2, effectiveOn: '2026-12-10', supplierId: 'supplier', supplierName: 'Supplier', reference: 'invoice 123', payableId: 'bill', accountId: 'account', accountMovementId: 'movement' }
const render = canReadPurchases => renderToStaticMarkup(createElement(CatalogStock, { view: { canEnable: false, canAdjust: false, canPurchase: true, canReadPurchases, stock: { unit: 'item', quantity: 3, threshold: null, revision: 1 }, movements: [], purchases: [purchase] }, entryId: 'item', archived: false, csrf: 'token', locale: 'en', basePath: '/workspaces/1/catalog?sort=name', saved: false }))

test('purchase history shows exact cost and related records only for authorized readers', () => {
  const html = render(true)
  assert.ok(html.includes('90071992547409.93 USD'))
  assert.ok(html.includes('invoice 123'))
  assert.ok(html.includes('/workspaces/1/finance/suppliers/supplier'))
  assert.ok(html.includes('/workspaces/1/finance/payables/bill'))
  assert.ok(html.includes('/workspaces/1/finance/accounts/account#movement-movement'))
  assert.ok(!render(false).includes('invoice 123'))
})

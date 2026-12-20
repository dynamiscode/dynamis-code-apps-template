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

test('read-only consumption history retains original and compensating correction with exact costs', () => {
  const original = { id: 10, movementId: 31, quantity: 2, effectiveOn: '2026-12-01', reason: 'Supplies used', categoryId: 'category', classification: 'variable', amounts: [{ currency: 'USD', amountMinor: '9007199254740993' }, { currency: 'JPY', amountMinor: '50' }] }
  const correction = { ...original, id: 11, movementId: 32, correctionOf: 10, effectiveOn: '2026-12-02', reason: 'Count corrected' }
  const view = { canEnable: false, canAdjust: false, canConsume: false, canPurchase: false, canReadPurchases: false, stock: { unit: 'item', quantity: 3, threshold: null, revision: 3 }, movements: [], purchases: [], consumptionHistory: { consumptions: [original, correction], categories: [{ id: 'category', name: 'Materials' }], currencies: [{ code: 'USD', decimals: 2 }, { code: 'JPY', decimals: 0 }] } }
  const props = { view, entryId: 'item', archived: false, csrf: 'token', locale: 'en', basePath: '/workspaces/1/catalog', saved: false }
  const html = renderToStaticMarkup(createElement(CatalogStock, props))
  assert.match(html, /Corrected consumption/)
  assert.match(html, /Compensating correction/)
  assert.match(html, /2026-12-01/)
  assert.match(html, /2026-12-02/)
  assert.match(html, /Supplies used/)
  assert.match(html, /Count corrected/)
  assert.match(html, /Materials/)
  assert.match(html, /Variable/)
  assert.match(html, /90071992547409\.93 USD/)
  assert.match(html, /50 JPY/)
  assert.match(html, /href="#consumption-10"/)
  assert.doesNotMatch(html, /value="consumption-start"/)
  assert.doesNotMatch(renderToStaticMarkup(createElement(CatalogStock, { ...props, view: { ...view, consumptionHistory: undefined } })), /Consumption history/)
})

test('sale history shows the reason for a compensating cancellation', () => {
  const sale = { id: 'correction', correctionOf: 'sale', movementId: 'movement', quantity: 1, agreedPriceMinor: '0', currency: 'USD', currencyDecimals: 2, effectiveOn: '2026-12-11', reason: 'Customer correction' }
  const view = { canEnable: false, canAdjust: false, canPurchase: false, canReadPurchases: false, stock: { unit: 'item', quantity: 1, threshold: null, revision: 3 }, movements: [], purchases: [], saleHistory: { canCorrect: false, sales: [sale] } }
  const html = renderToStaticMarkup(createElement(CatalogStock, { view, entryId: 'item', archived: false, csrf: 'token', locale: 'en', basePath: '/workspaces/1/catalog', saved: false }))
  assert.ok(html.includes('Compensating cancellation'))
  assert.ok(html.includes('Reason: Customer correction'))
})

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { chromium } from 'playwright'

test('permission changes hide stock and preserve only the original actor’s request', async t => {
  const bundle = await build({
    stdin: { resolveDir: dirname(fileURLToPath(import.meta.url)), loader: 'tsx', contents: `
      import { createRoot } from 'react-dom/client'
      import { CatalogStock } from './src/components/CatalogStock'
      const root = createRoot(document.body)
      window.writes = []
      window.view = { canAdjust: true, stock: { quantity: 5, unit: 'pieces' }, movements: [] }
      window.renderStock = (view, actorId = 1) => root.render(<CatalogStock actorId={actorId}
        view={view} entryId="item" locale="en" basePath="/workspaces/1/catalog" />)
      window.renderStock(window.view)
    ` },
    bundle: true, write: false, jsx: 'automatic',
    plugins: [{ name: 'stock', setup(builder) {
      builder.onResolve({ filter: /server\// }, args => ({ path: args.path, namespace: 'fake' }))
      builder.onLoad({ filter: /.*/, namespace: 'fake' }, () => ({ contents: `
        exports.reviewStockAdjustment = async ({data}) => ({review:{...data, revision:3}})
        exports.enableStock = async ({data}) => {
          window.enables.push(data)
          return {status:window.enables.length === 1 ? 503 : 200}
        }
        exports.adjustStock = async ({data}) => {
          window.writes.push(data)
          return {status:window.writes.length === 1 ? 503 : 200}
        }
        exports.loadStock = async () => window.fresh ?? null
        exports.loadSaleContext = async () => ({context:{
          stock:view.stock, history:{...fresh.saleHistory}, item:{prices:[{id:'p', variant:'standard', amount:'2', currency:'USD'}]},
          accounts:[{id:'a', name:'private account', currency:'USD'}], methods:[{id:'m', name:'private method'}]
        }})
        exports.reviewSale = async ({data:{draft}}) => ({review:{
          details:[['Payment', draft.recordReceipt ? 'private account' : 'unpaid']], meta:{recordReceipt:draft.recordReceipt}
        }})
        exports.confirmSale = async ({data}) => {
          window.sales.push(data)
          return sales.length === 1 ? {unknown:true, message:'private result'} :
            {ok:true, sale:{id:'s', movementId:'m', receipt:{accountId:'private-account', movementId:'r'}}}
        }
        exports.loadPurchaseContext = async () => ({context:{
          stock:view.stock, suppliers:{active:[]}, categories:{active:[]}, currencies:[], accounts:[]
        }})
        exports.reviewPurchase = async () => ({review:{details:[], expectedRevision:7}})
        exports.confirmPurchase = async ({data}) => {
          window.purchases.push(data)
          return {unknown:true, message:'private purchase'}
        }
      ` }))
    } }],
  })
  const browser = await chromium.launch()
  t.after(() => browser.close())
  const page = await browser.newPage()
  page.setDefaultTimeout(2000)
  await page.addScriptTag({ content: bundle.outputFiles[0].text })
  const click = name => page.getByRole('button', { name, exact: true }).click()
  await page.locator('summary').click()
  await page.locator('textarea').fill('private adjustment')
  await click('Review adjustment')
  await click('Confirm adjustment')
  await page.getByText('Retry same request').waitFor()
  await page.evaluate(() => renderStock({ ...view, canAdjust: false }))
  await page.locator('summary').waitFor({ state: 'detached' })
  assert.doesNotMatch(await page.locator('body').innerHTML(), /private adjustment|<textarea/)
  await page.evaluate(() => { window.fresh = view })
  await click('Refresh stock')
  await page.evaluate(() => { window.fresh = null })
  await click('Retry same request')
  await page.getByText('Stock saved.').waitFor()
  await page.locator('summary').waitFor({ state: 'detached' })
  assert.doesNotMatch(await page.locator('body').innerHTML(), /5 pieces/)
  await page.evaluate(() => { window.fresh = view })
  await click('Refresh stock')
  await page.locator('summary').waitFor()
  const writes = await page.evaluate(() => window.writes)
  assert.equal(writes.length, 2)
  assert.deepEqual(writes[0], writes[1])
  await page.locator('summary').click()
  await page.locator('textarea').fill('previous actor')
  await page.evaluate(() => renderStock(view, 2))
  await page.waitForFunction(() => document.querySelector('textarea')?.value === '')
  await page.evaluate(() => {
    window.purchases = []
    window.fresh = { ...view, canPurchase:true, canReadPurchases:true, purchases:[] }
    renderStock(fresh, 2)
  })
  await click('Record purchase')
  await page.locator('#reference').fill('original')
  await page.locator('#reference').evaluate(input => input.form.dispatchEvent(new Event('submit', { bubbles:true, cancelable:true })))
  await click('Confirm purchase')
  await page.getByText('private purchase').waitFor()
  const stock = await page.evaluate(() => window.fresh)
  for (const denied of [{ ...stock, canPurchase:false }, { ...stock, canReadPurchases:false }, null]) {
    await page.evaluate(value => renderStock(value, 2), denied)
    await page.getByText('Refresh stock').waitFor()
    assert.doesNotMatch(await page.locator('body').innerHTML(), /private purchase|Retry same request|Record purchase/)
    await click('Refresh stock')
    await page.getByText('private purchase').waitFor()
  }
  await click('Retry same request')
  const purchases = await page.evaluate(() => window.purchases)
  assert.equal(purchases.length, 2)
  assert.equal(purchases[0].draft.reference, 'original')
  assert.equal(purchases[0].expectedRevision, 7)
  assert.ok(purchases[0].operationKey)
  assert.deepEqual(purchases[0], purchases[1])
  await page.evaluate(() => renderStock(fresh, 3))
  await page.getByText('private purchase').waitFor({ state: 'detached' })
  assert.equal(await page.getByText('Retry same request').count(), 0)

  await page.evaluate(() => {
    window.enables = []
    window.fresh = { ...view, canEnable:true }
    renderStock({ ...fresh, stock:null }, 3)
  })
  await page.locator('summary', { hasText:'Enable tracking' }).click()
  await page.locator('[name=unit]').fill('pieces')
  await page.locator('[name=quantity]').fill('5')
  await page.locator('[name=effectiveOn]').fill('2026-12-01')
  await click('Enable tracking')
  await page.getByText('Retry same request').waitFor()
  await page.evaluate(() => renderStock({ ...fresh, canEnable:false }, 3))
  await page.getByText('Refresh stock').waitFor()
  assert.equal(await page.locator('[name=unit]').count(), 0)
  await click('Refresh stock')
  await page.locator('[name=unit]:disabled').waitFor()
  await click('Retry same request')
  await page.getByText('Stock saved.').waitFor()
  const enables = await page.evaluate(() => window.enables)
  assert.equal(enables.length, 2)
  assert.ok(enables[0].operationKey)
  assert.deepEqual(enables[0], enables[1])
  assert.equal(await page.locator('[name=unit]').count(), 0)

  const access = (canReceipt, actor = 4) => page.evaluate(({canReceipt, actor}) => {
    window.fresh = {...view, saleHistory:{canSell:true, canCorrect:true, canReceipt,
      sales:[{id:'original', quantity:1, agreedPriceMinor:'200', currencyDecimals:2, currency:'USD'}]}}
    renderStock(fresh, actor)
  }, {canReceipt, actor})
  await access(true)
  await click('Record sale')
  await page.getByLabel('Record immediate receipt').check()
  await access(false)
  await page.getByText(/Immediate receipt is unavailable/).waitFor()
  assert.doesNotMatch(await page.content(), /<option[^>]*>private account/)
  await click('Review')
  await page.getByText('unpaid', {exact:true}).waitFor()
  await click('Cancel sale')
  await page.locator('#reason').fill('correction')
  await click('Review')
  await page.getByText('Review cancellation').waitFor()

  await access(false, 5)
  await click('Record sale')
  await page.getByText(/Immediate receipt is unavailable/).waitFor()
  const grantOnNextRead = () => page.evaluate(() => {
    window.fresh = {...fresh, saleHistory:{...fresh.saleHistory, canReceipt:true}}
  })
  await page.evaluate(() => { window.sales = [] })
  await grantOnNextRead()
  await click('Refresh options')
  await page.getByLabel('Record immediate receipt').check()
  await page.locator('#accountId').selectOption('a')
  await click('Review')
  await page.getByText('private account').waitFor()
  for (const action of ['Confirm', 'Retry same request', 'View account receipt']) {
    await page.getByText(action, {exact:true}).waitFor()
    await access(false, 5)
    await page.getByText('Refresh stock').waitFor()
    assert.doesNotMatch(await page.locator('body').innerHTML(), /private[ -]|Retry same request|>Confirm</)
    await grantOnNextRead()
    await click('Refresh stock')
    if (action !== 'View account receipt') await click(action)
    else await page.getByText(action).waitFor()
  }
  const sales = await page.evaluate(() => window.sales)
  assert.equal(sales.length, 2)
  assert.equal(sales[0].draft.accountId, 'a')
  assert.deepEqual(sales[0], sales[1])
})

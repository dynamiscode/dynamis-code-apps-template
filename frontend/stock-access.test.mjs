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
})

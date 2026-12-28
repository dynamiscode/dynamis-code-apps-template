import assert from 'node:assert/strict'
import { test } from 'node:test'
import { dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { chromium } from 'playwright'

test('lot corrections keep evidence and show applicable precision and allocation', async t => {
  const bundle = await build({
    stdin: { resolveDir: dirname(fileURLToPath(import.meta.url)), loader: 'tsx', contents: `
      import { createRoot } from 'react-dom/client'
      import { CatalogStockFlow } from './src/components/CatalogStockFlows'
      createRoot(document.body).render(<CatalogStockFlow flow="cost-lot" active locale="en" />)
    ` },
    bundle: true, write: false, jsx: 'automatic',
    plugins: [{ name: 'costs', setup(builder) {
      builder.onResolve({ filter: /server\// }, args => ({ path: args.path, namespace: 'fake' }))
      builder.onLoad({ filter: /.*/, namespace: 'fake' }, () => ({ contents: `
        exports.loadCostLotContext = async () => ({ context: {
          stock:{ unit:'pieces' }, uncostedQuantity:2,
          currencies:[{code:'JPY', decimals:0}, {code:'USD', decimals:2}],
            lots:[{id:7, quantity:3, reference:'Original', sources:[{movementId:1, quantity:3}]}, {id:8, quantity:1, reference:'Other'}],
          sources:[{movementId:1, quantity:5, availableQuantity:2}],
          filesAvailable:true, files:[{id:'file', name:'Receipt'}]
        } })
      ` }))
    } }],
  })
  const browser = await chromium.launch()
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport:{ width:390, height:844 } })
  page.setDefaultTimeout(3000)
  await page.addScriptTag({ content: bundle.outputFiles[0].text })
  const field = name => page.locator('[name="' + name + '"]')
  await field('lotId').waitFor()
  assert.equal(await field('effectiveOn').count(), 0)
  await field('reference').fill('Invoice')
  await field('evidenceFileId').selectOption('file')
  for (const [code, digits] of [['JPY', 0], ['USD', 2]]) {
    await field('currency').selectOption(code)
    await page.getByText('Maximum decimal places: ' + digits).waitFor()
  }
  await field('lotId').selectOption('7')
  assert.equal(await field('reference').inputValue(), '')
  assert.equal(await field('evidenceFileId').inputValue(), '')
  await field('reference').fill('Correction')
  await field('reason').fill('Recount')
  await field('evidenceFileId').selectOption('file')
  await field('effectiveOn').fill('2026-01-02')
  await field('quantity').fill('3')
  for (const [amount, summary] of [['2', 'Remaining: 1'], ['3', 'Remaining: 0'], ['4', 'Overallocated: 1']]) {
    await field('source-1').fill(amount)
    await page.getByRole('status').filter({ hasText: 'Allocated: ' + amount + ' pieces · ' + summary }).waitFor()
  }
  await field('attested').check()
  await field('lotId').selectOption('8')
  assert.equal(await field('attested').isChecked(), false)
  for (const name of ['reference', 'reason', 'evidenceFileId', 'source-1', 'quantity', 'effectiveOn']) {
    assert.equal(await field(name).inputValue(), '', name)
  }
  await field('reason').fill('Other correction')
  await field('attested').check()
  await field('lotId').selectOption('7')
  assert.equal(await field('attested').isChecked(), false)
  assert.equal(await field('reference').inputValue(), 'Correction')
  assert.equal(await field('reason').inputValue(), 'Recount')
  assert.equal(await field('evidenceFileId').inputValue(), 'file')
  assert.equal(await field('source-1').inputValue(), '4')
  assert.equal(await field('effectiveOn').inputValue(), '2026-01-02')
  await field('lotId').selectOption('')
  assert.equal(await field('reason').inputValue(), '')
  assert.equal(await field('source-1').inputValue(), '')
  assert.equal(await field('effectiveOn').count(), 0)
  assert.equal(await field('reference').inputValue(), 'Invoice')
  assert.equal(await field('evidenceFileId').inputValue(), 'file')
})

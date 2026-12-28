// Run against scripts/table-browser-fixture.mjs with its origin and workspace ID.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, id] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(id, /^[1-9]\d*$/)
const { browser, page } = await launch()
try {
  await page.goto(origin + '/login')
  await signIn(page, 'owner@table.invalid', 'table-fixture-password')
  await page.waitForURL(origin + '/')
  await page.goto(origin + '/workspaces/' + id + '/catalog?create=true')
  const dialog = page.getByRole('dialog')
  const add = page.getByRole('button', { name: 'Add item' })
  const name = dialog.locator('#catalog-create-name')
  const duration = dialog.locator('#catalog-create-duration')
  const amount = dialog.locator('#catalog-create-amount')
  const currency = dialog.locator('#catalog-create-currency')
  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 800 })
    await name.fill('Consultation')
    await amount.fill('123.40')
    await duration.fill('45')
    await currency.waitFor()
    assert.equal(await dialog.getByText(/For a fixed price/).count(), 1)
    assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))
    if (width === 1280) await page.keyboard.press('Escape')
    else await dialog.getByRole('button', { name: 'Close' }).click()
    await dialog.waitFor({ state: 'hidden' })
    await add.click()
    assert.equal(await name.inputValue(), 'Consultation')
    assert.equal(await amount.inputValue(), '123.40')
    assert.equal(await duration.inputValue(), '45')
    const action = width === 1280 ? 'Discard draft' : 'Create'
    await dialog.getByRole('button', { name: action, exact: true }).click()
    await dialog.waitFor({ state: 'hidden' })
    await page.waitForFunction(() => document.activeElement?.textContent?.trim() === 'Add item')
    await add.click()
    assert.equal(await name.inputValue(), '')
    assert.equal(await amount.inputValue(), '')
    assert.equal(await duration.inputValue(), '')
  }
} finally {
  await browser.close()
}

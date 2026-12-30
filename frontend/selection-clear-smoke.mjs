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
  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 800 })
    for (const list of ['files', 'engagements', 'catalog', 'conversations', 'clients']) {
      await page.goto(origin + '/workspaces/' + id + '/' + list)
      const row = page.getByRole('checkbox', { name: /^Select (?!all )/ }).and(page.locator(':enabled')).first()
      const clear = page.getByRole('button', { name: 'Clear selection', exact: true })
      await page.locator('button:enabled').filter({ hasText: 'Columns' }).or(page.locator('button[aria-controls="list-view-panel"]:enabled')).first().waitFor({ state: 'attached' })
      await row.press('Space')
      if (list === 'engagements') {
        const confirm = page.getByRole('checkbox', { name: 'I confirm this stage move.' })
        await confirm.check()
        await page.locator('#bulk-engagement-stage').click()
        await page.getByRole('option').last().click()
        assert.equal(await confirm.isChecked(), false)
      }
      await clear.press('Enter')
      await clear.waitFor({ state: 'hidden' })
      assert.equal(await row.isChecked(), false)
      await row.and(page.locator(':focus')).waitFor()
    }
    await page.goto(origin + '/workspaces/' + id + '/engagements/new')
    const picker = page.locator('#engagement-client')
    await picker.click()
    await picker.fill('Fixture client')
    const sixth = page.getByRole('option').nth(5)
    await sixth.waitFor()
    const name = await sixth.innerText()
    await sixth.click()
    assert.equal(await picker.inputValue(), name)
  }
} finally {
  await browser.close()
}

// Run against the local synthetic Table fixture with its printed origin and workspace ID.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, id] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(id, /^[1-9]\d*$/)
const workspace = origin + '/workspaces/' + id

for (const role of ['owner', 'member']) {
  const { browser, page } = await launch()
  try {
    await page.goto(origin + '/login')
    await signIn(page, role + '@table.invalid', 'table-fixture-password')
    await page.waitForURL(origin + '/')
    for (const width of [360, 1280]) {
      await page.setViewportSize({ width, height: 800 })
      const open = async path => {
        const response = await page.goto(workspace + path)
        assert.ok(response.ok(), path + ' ' + response.status())
        await page.waitForFunction(() => {
          const trigger = document.querySelector('button[aria-keyshortcuts*="Meta"]')
          return trigger && Object.keys(trigger).some(key => key.startsWith('__reactProps'))
        })
        assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), path)
      }
      await open('/engagements')
      const nav = page.locator('.activity-navigation')
      if (role === 'member') {
        await page.getByRole('heading', { name: 'Engagements are not available' }).waitFor()
        assert.equal(await nav.count(), 0)
        continue
      }
      assert.equal(await nav.locator('a').count(), 3)
      await open('/engagements?q=fixture')
      await nav.getByText('Board', { exact: true }).click()
      await page.waitForURL(workspace + '/engagements/board*')
      await page.getByRole('heading', { name: 'Engagement board' }).waitFor()
      await nav.getByText('List', { exact: true }).click()
      await page.waitForURL(workspace + '/engagements?q=fixture')
      await open('/finance')
      const directory = nav.locator('summary').first()
      await directory.click()
      await nav.getByText('Accounts', { exact: true }).click()
      await page.waitForURL(workspace + '/finance/accounts*')
      assert.match(await directory.innerText(), /Accounts/)
      await open('/review-cases/new')
      await page.getByRole('link', { name: 'Choose a client' }).click()
      await page.waitForURL(workspace + '/clients*')
      await open('/settings')
      await page.getByRole('button', { name: 'Search · Open command palette' }).click()
      const search = page.getByPlaceholder('Find a page, task or setting')
      await search.fill('Currencies')
      await page.getByRole('dialog').getByText('Currencies', { exact: true }).waitFor()
      await page.keyboard.press('Escape')
      assert.equal(await search.inputValue(), '')
      await page.keyboard.press('Escape')
      await search.waitFor({ state: 'hidden' })
    }
    console.log(role, 'passed at 360 and 1280')
  } finally {
    await browser.close()
  }
}

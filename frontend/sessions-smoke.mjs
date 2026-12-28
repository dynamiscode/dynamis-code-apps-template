// Use only the local table-browser-fixture origin or its disposable generated equivalent.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, account = 'owner'] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(account, /^(owner|tester)$/)
const { browser, page } = await launch()
try {
  const other = await browser.newPage()
  const selector = '[data-webmcp-tool="session-revoke-v1"]'
  const current = selector + '[aria-label*="This session"]'
  for (const tab of [other, page]) {
    await tab.goto(origin + '/login')
    await signIn(tab, account + '@table.invalid', 'table-fixture-password')
    await tab.waitForURL(url => url.pathname !== '/login')
    await tab.goto(origin + '/account/sessions')
    await tab.locator(current).waitFor()
  }
  const target = await other.locator(current).getAttribute('data-webmcp-id')
  const elapsed = 90 * 86400000
  const expiryAlert = tab => tab.getByRole('alert').filter({ hasText: 'This session has expired.' })
  // Simulate a suspended tab resuming before its expiry timer can fire.
  await other.locator(current).click()
  const staleConfirm = other.getByRole('dialog').getByRole('button', { name: 'Revoke session' })
  await staleConfirm.waitFor()
  await other.clock.setFixedTime(new Date(Date.now() + elapsed))
  await staleConfirm.click()
  await expiryAlert(other).waitFor({ timeout: 3000 })
  assert.ok(/^[a-f0-9]{32}$/.test(target))
  const buttons = page.locator(selector)
  const index = await buttons.evaluateAll((nodes, id) => nodes.findIndex(node => node.dataset.webmcpId === id), target)
  assert.ok(index >= 0)
  const trigger = buttons.nth(index)
  const dialog = page.getByRole('dialog')
  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 900 })
    for (const button of [page.locator(current), trigger]) {
      assert.ok(await button.evaluate(node => node.getBoundingClientRect().right <= innerWidth && node.scrollWidth <= node.clientWidth))
      await button.press('Enter')
      const review = await dialog.innerText()
      assert.equal(review.includes('This session'), button !== trigger)
      assert.ok(review.includes((await button.getAttribute('aria-label')).match(/#\d+/)[0]))
      await page.keyboard.press('Escape')
      await dialog.waitFor({ state: 'hidden' })
      await page.waitForFunction(node => node === document.activeElement, await button.elementHandle())
    }
  }
  const confirm = dialog.getByRole('button', { name: 'Revoke session' })
  await trigger.click()
  await dialog.getByText('Cancel', { exact: true }).click()
  await trigger.click()
  await page.route('**/*', route => route.request().method() === 'POST' ? route.abort() : route.continue())
  await confirm.click()
  await page.getByText(/Unable to revoke/).waitFor()
  await page.unroute('**/*')
  await trigger.click()
  await confirm.click()
  await page.getByText('Session revoked.', { exact: true }).waitFor()
  await page.clock.install()
  await page.reload({ waitUntil: 'networkidle' })
  await page.locator(current).waitFor()
  assert.ok(await buttons.evaluateAll((nodes, id) => nodes.every(node => node.dataset.webmcpId !== id), target))
  await page.locator(current).click()
  await confirm.waitFor()
  await page.clock.fastForward(elapsed)
  await dialog.waitFor({ state: 'hidden', timeout: 3000 })
  await expiryAlert(page).waitFor()
  await page.waitForFunction(node => node === document.activeElement, await expiryAlert(page).elementHandle(), { timeout: 2000 })
  assert.equal(await buttons.count(), 0)
  assert.ok(await page.getByText('Expired', { exact: true }).first().isVisible())
} finally {
  await browser.close()
}

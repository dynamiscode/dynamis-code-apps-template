import assert from 'node:assert/strict'
import { test } from 'node:test'
import { launch, signIn, waitForSignIn } from './browser-smoke.mjs'

test('keyboard and standard sign-in wait for the login submit without React', async t => {
  const { browser, page } = await launch()
  t.after(() => browser.close())
  await page.setContent(`
    <form><button type="submit">Other</button></form>
    <form onsubmit="event.preventDefault(); this.dataset.sent = 'yes'">
      <input id="email"><input id="password" type="password">
      <button type="submit" disabled>Sign in</button>
    </form>`)
  await assert.rejects(waitForSignIn(page, 100), { name: 'TimeoutError' })
  await page.locator('button:disabled').evaluate(button => { button.disabled = false })
  const submit = await waitForSignIn(page, 1000)
  await page.focus('#password')
  await page.keyboard.press('Tab')
  assert.ok(await page.locator(submit).evaluate(button => button === document.activeElement))
  await signIn(page, 'fixture@example.test', 'fixture-password')
  assert.equal(await page.locator('form:has(#email)').getAttribute('data-sent'), 'yes')
})

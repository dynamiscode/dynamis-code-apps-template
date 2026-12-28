// Run against scripts/table-browser-fixture.mjs with its origin and workspace ID.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, id] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(id, /^[1-9]\d*$/)
const accounts = origin + '/workspaces/' + id + '/finance/accounts'
const { browser, page } = await launch()

async function checkLayout(name, width) {
  const table = page.getByRole('table', { name, exact: true })
  await table.waitFor()
  assert.ok(await table.evaluate(node => node.parentElement.scrollWidth <= node.parentElement.clientWidth))
  const toggle = page.getByRole('button', { name: 'Compare in table: ' + name })
  assert.equal(await toggle.isVisible(), width === 360)
  if (width === 360) {
    await page.waitForFunction(button => Object.keys(button).some(key => key.startsWith('__reactProps$')), await toggle.elementHandle())
    await toggle.press('Enter')
    assert.equal(await table.getAttribute('data-stack'), 'false')
    await toggle.press('Enter')
    assert.equal(await table.getAttribute('data-stack'), 'true')
  }
}

try {
  await page.goto(origin + '/login')
  await signIn(page, 'owner@table.invalid', 'table-fixture-password')
  await page.waitForURL(origin + '/')
  for (const width of [360, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    await page.goto(accounts)
    const bank = page.getByRole('link', { name: 'Fixture bank' })
    await bank.waitFor()
    await checkLayout('Accounts', width)
    const detail = await bank.getAttribute('href')
    await bank.click()
    await checkLayout('Movements', width)
    const edit = page.getByText('Change account', { exact: true })
    await edit.click()
    assert.equal(await page.locator('#account-name').inputValue(), 'Fixture bank')
    await page.getByRole('button', { name: 'Save changes', exact: true }).waitFor()
    await edit.click()
    await page.getByText('Supplier payment', { exact: true }).waitFor()
    assert.equal(await page.getByText(/Opening statement/).count(), 1)
    assert.match(await page.locator('header:has(h1)').innerText(), /USD 4,930\.00/)
    if (width === 360) {
      const payment = page.getByRole('row').filter({ hasText: 'Supplier payment' })
      assert.equal(await payment.locator('td').count(), 5)
      assert.doesNotMatch(await payment.innerText(), /Actions|Category/)
    }
    const transfer = page.getByRole('row').filter({ hasText: 'Synthetic transfer' })
    assert.match(await transfer.innerText(), /-USD 200\.00/)
    await transfer.getByRole('button', { name: 'Correct transfer' }).waitFor()
    const other = transfer.getByRole('link', { name: 'View other movement' })
    const target = new URL(await other.getAttribute('href'), origin)
    assert.match(target.hash, /^#movement-[\w-]+$/)
    await other.click()
    await page.waitForURL(target.href)
    await page.locator(target.hash).waitFor()
    assert.equal(await page.getByRole('button', { name: 'Correct transfer' }).count(), 0)

    await page.goto(origin + detail + '?archived=1&page=2')
    await page.getByRole('link', { name: 'Back to accounts' }).click()
    await page.getByText('No archived accounts.').waitFor()
    assert.equal(new URL(page.url()).searchParams.get('page'), '2')
    assert.equal(await page.getByRole('button', { name: 'Columns' }).count(), 0)
  }
} finally {
  await browser.close()
}

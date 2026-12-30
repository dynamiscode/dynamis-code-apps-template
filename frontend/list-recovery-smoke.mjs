// Run against scripts/table-browser-fixture.mjs with its origin and workspace ID.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, id] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(id, /^[1-9]\d*$/)
const base = origin + '/workspaces/' + id
const { browser, page } = await launch()
// Both lists keep the saved views button disabled until hydration.
const readyViews = page.locator('button[aria-controls="list-view-panel"]:enabled')
const trail = page.getByRole('navigation', { name: 'Breadcrumb' })
const current = trail.locator('[aria-current="page"]')
try {
  await page.goto(origin + '/login')
  await signIn(page, 'owner@table.invalid', 'table-fixture-password')
  await page.waitForURL(origin + '/')
  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 800 })
    for (const [list, sort, name] of [
      ['files', 'size', /fixture-notes\.txt/],
      ['clients', 'displayName', /Fixture client 01\b/],
    ]) {
      const path = base + '/' + list
      const options = 'sort=' + sort + '&limit=25'
      const entry = page.getByRole('link', { name })
      for (const query of ['', options]) {
        await page.goto(path + '?q=nevermatch' + (query ? '&' + query : ''))
        await page.getByRole('link', { name: 'Clear search' }).click()
        const expected = path + '?' + (query || 'all=1')
        await page.waitForURL(expected)
        await entry.waitFor()
        await page.reload()
        await entry.waitFor()
        assert.equal(page.url(), expected)
        if (list === 'clients') {
          await readyViews.waitFor()
          await entry.click()
          const back = page.getByRole('link', { name: 'Back to clients' })
          await back.waitFor()
          assert.equal(await current.innerText(), 'Fixture client 01')
          assert.equal(new URL(page.url()).searchParams.get('list'), query || 'all=1')
          await back.click()
          await page.waitForURL(expected)
          await entry.waitFor()
        }
      }
    }
    const files = base + '/files?q=fixture'
    await page.goto(files)
    const columns = page.getByRole('button', { name: 'Columns' })
    const notes = page.getByRole('checkbox', { name: /Select fixture-notes/ })
    const report = page.getByRole('checkbox', { name: /Select fixture-report/ })
    await readyViews.waitFor()
    assert.equal(await columns.isVisible(), width >= 768)
    await notes.click()
    await notes.click()
    await report.click()
    const actions = page.getByRole('button', { name: /More actions: fixture-report/ })
    const name = page.getByRole('link', { name: /fixture-report\.txt/ })
    for (const entry of ['Name', 'Open', 'Copy file']) {
      if (entry === 'Name') await name.click()
      else {
        await actions.click()
        await page.getByRole('menuitem', { name: entry, exact: true }).click()
      }
      await page.getByRole('link', { name: entry === 'Copy file' ? 'Cancel' : 'Back to files', exact: true }).click()
      await page.waitForURL(files)
      await page.waitForFunction(() => document.activeElement?.matches('a[href*="/files/"]') || document.activeElement?.ariaLabel === 'More actions: fixture-report.txt')
      assert.ok(await (entry === 'Name' ? name : actions).evaluate(el => el === document.activeElement))
      assert.equal(await report.isChecked(), true)
      assert.equal(await notes.isChecked(), false)
    }
    for (const named of [true, false]) {
      await actions.click()
      await page.getByText('Version history', { exact: true }).click()
      const back = page.getByRole('link', { name: 'Back to files' })
      await back.waitFor()
      assert.equal(await current.innerText(), 'Version history')
      assert.equal(await trail.getByRole('link', { name: 'fixture-report.txt' }).getAttribute('href'), new URL(page.url()).pathname.replace(/\/versions$/, ''))
      if (named) await back.click()
      else await page.goBack()
      await page.waitForURL(files)
      await page.waitForFunction(() => document.activeElement?.ariaLabel === 'More actions: fixture-report.txt')
      assert.equal(await notes.isChecked(), false)
      assert.equal(await report.isChecked(), true)
    }
    for (const change of ['keep', 'add', 'clear']) {
      if (change === 'add') await notes.click()
      if (change === 'clear') await page.getByRole('button', { name: 'Clear selection' }).click()
      await page.goForward()
      await page.getByRole('link', { name: 'Back to files' }).waitFor()
      await page.goBack()
      await page.waitForURL(files)
      await page.waitForFunction(() => document.activeElement?.ariaLabel === 'More actions: fixture-report.txt')
      assert.equal(await notes.isChecked(), change === 'add')
      assert.equal(await report.isChecked(), change !== 'clear')
    }
    if (width === 360) {
      await page.getByRole('button', { name: 'Full table' }).click()
      await columns.waitFor()
    }
    await page.goto(base + '/settings/authorities/intake-email')
    assert.equal(await current.innerText(), 'Intake email delivery')
    assert.deepEqual(await trail.getByRole('link').allTextContents(), ['Table fixture', 'Settings'])
    await page.goto(base + '/scheduling')
    await page.getByRole('button', { name: 'Create resource' }).waitFor()
  }
} finally {
  await browser.close()
}

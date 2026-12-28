// Run against scripts/table-browser-fixture.mjs with its origin and workspace ID.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, id] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(id, /^[1-9]\d*$/)
const base = origin + '/workspaces/' + id
const { browser, page } = await launch()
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
          await entry.click()
          const back = page.getByRole('link', { name: 'Back to clients' })
          await back.waitFor()
          assert.equal(new URL(page.url()).searchParams.get('list'), query || 'all=1')
          await back.click()
          await page.waitForURL(expected)
          await entry.waitFor()
        }
      }
    }
    await page.goto(base + '/scheduling')
    await page.getByRole('button', { name: 'Create resource' }).waitFor()
  }
} finally {
  await browser.close()
}

// Run on a fresh scripts/table-browser-fixture.mjs origin and workspace ID.
import assert from 'node:assert/strict'
import { launch, signIn } from './browser-smoke.mjs'

const [, , origin, id] = process.argv
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
assert.match(id, /^[1-9]\d*$/)
const { browser, page } = await launch()
const button = name => page.getByRole('button', { name, exact: true })
const region = page.locator('[aria-describedby=transactions-table-scroll]')
try {
  await page.goto(origin + '/login')
  await signIn(page, 'owner@table.invalid', 'table-fixture-password')
  await page.waitForURL(origin + '/')
  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 800 })
    await page.goto(origin + '/workspaces/' + id + '/transactions')
    const resize = region.getByRole('separator', { name: 'Resize column: Client', includeHidden: true })
    await resize.waitFor({ state: 'attached' })
    if (width === 360) await button('Full table').click()
    await resize.press('Home')
    assert.equal(await resize.getAttribute('aria-valuenow'), await resize.getAttribute('aria-valuemin'))
    for (const selecting of [false, true]) {
      if (selecting) await button('Select').click()
      for (const end of [false, true]) {
        const layout = await region.evaluate((box, end) => {
          box.scrollLeft = end ? box.scrollWidth : 0
          const [head, row] = box.querySelector('table').rows
          const x = cell => cell.getBoundingClientRect().left - box.getBoundingClientRect().left
          const identifier = head.cells[row.querySelector('th').cellIndex]
          return {
            above: Number(getComputedStyle(identifier).zIndex) > Number(getComputedStyle(identifier.nextElementSibling).zIndex),
            offset: x(row.querySelector('th')),
            aligned: [...row.cells].every((cell, i) => x(cell) === x(head.cells[i])),
            opaque: [...row.cells].filter(cell => getComputedStyle(cell).position === 'sticky')
              .every(cell => !/rgba|\//.test(getComputedStyle(cell).backgroundColor)),
            right: row.lastElementChild.getBoundingClientRect().right - box.getBoundingClientRect().right,
          }
        }, end)
        assert.equal(layout.aligned, true)
        if (width === 1280) assert.equal(layout.above, true)
        assert.equal(layout.opaque, true)
        if (!end || width === 1280) assert.equal(layout.offset, selecting ? 48 : 0)
        else assert.ok(layout.offset < 0)
        assert.equal(end ? layout.right === 0 : layout.right > 0, true)
      }
    }
    await button('Cancel selection').press('Enter')
    const select = button('Select')
    await select.and(page.locator(':focus')).waitFor()
    await select.press('Enter')
    const row = n => page.getByRole('checkbox', { name: 'Select Fixture transaction ' + n, exact: true })
    await row(13).press('Space')
    await row(14).press('Space')
    const total = page.getByText('USD · Money in 13.00 · Money out 14.00 · Net −1.00', { exact: true })
    await total.waitFor()
    await page.getByText('Compare selected', { exact: true }).press('Enter')
    const comparison = page.locator('details[open] li').filter({ hasText: 'Fixture transaction' })
    assert.equal(await comparison.count(), 2)
    if (width === 360) {
      await button('Back to compact list').click()
      for (const n of [13, 14]) assert.ok(await row(n).isChecked())
      await total.waitFor()
      await button('Full table').click()
      for (const n of [13, 14]) assert.ok(await row(n).isChecked())
    }
    await button('Clear selection').press('Enter')
    await select.and(page.locator(':focus')).waitFor()
    assert.equal(await total.count(), 0)
    await select.press('Enter')
    await row(13).press('Space')
    await page.getByRole('link', { name: 'Next', exact: true }).click()
    await page.waitForURL(url => url.searchParams.get('page') === '2')
    await button('Cancel selection').waitFor()
    await page.getByRole('link', { name: 'Previous', exact: true }).click()
    await page.waitForURL(url => url.searchParams.get('page') === '1')
    assert.equal(await row(13).isChecked(), false)
    await button('Cancel selection').click()
    if (width === 1280) {
      await button('Columns').click()
      await button('Move down: Client').click()
      await page.getByRole('checkbox', { name: 'Voided' }).click()
      await button('Columns').click()
    }
    const sort = region.locator('thead th:last-child').getByRole('link', { name: 'Client sort' })
    await sort.click()
    await page.waitForURL(url => url.searchParams.get('sort') === 'client')
  }
} finally {
  await browser.close()
}

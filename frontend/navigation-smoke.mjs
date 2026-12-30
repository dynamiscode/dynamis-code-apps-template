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
      if (width === 360) {
        const trigger = page.locator('button[aria-controls="app-sidebar"]')
        const menu = page.getByRole('dialog', { name: 'Menu', exact: true })
        const links = menu.getByRole('navigation', { name: 'Workspace navigation' }).getByRole('link')
        const show = async () => {
          await trigger.press('Enter')
          await menu.waitFor()
          await menu.locator(':focus').waitFor()
        }
        await show()
        assert.equal(await links.filter({ hasText: 'Engagements' }).count(), role === 'member' ? 0 : 1)
        const close = menu.getByRole('button', { name: 'Close menu' })
        await close.focus()
        const items = await links.all()
        assert.ok(items.length > 0)
        for (const key of ['Tab', 'Shift+Tab']) {
          const order = key === 'Tab' ? items : items.toReversed()
          for (const target of [...order, close]) {
            await page.keyboard.press(key)
            assert.equal(await target.evaluate(el => el === document.activeElement), true, key + ' ' + target)
          }
        }
        await page.keyboard.press('Escape')
        await trigger.and(page.locator(':focus')).waitFor()
        await show()
        await page.mouse.click(350, 400)
        await trigger.and(page.locator(':focus')).waitFor()
        await show()
        await page.setViewportSize({ width: 1024, height: 800 })
        await page.locator('aside#app-sidebar nav a').first().waitFor()
        await page.setViewportSize({ width, height: 800 })
        await show()
        await links.first().press('Enter')
        await menu.waitFor({ state: 'hidden' })
        await page.waitForURL(workspace)
        await open('/engagements')
      }
      const nav = page.locator('.activity-navigation')
      if (role === 'member') {
        await page.getByRole('heading', { name: 'Engagements are not available' }).waitFor()
        assert.equal(await nav.count(), 0)
        const errors = []
        const onError = error => errors.push(error.message)
        page.on('pageerror', onError)
        await open('/finance/reports?report=payments')
        await page.getByRole('alert').filter({ hasText: 'Access limited' }).waitFor()
        assert.equal(await page.locator('select[name="accountId"]').count(), 0)
        assert.deepEqual(errors, [])
        page.off('pageerror', onError)
        continue
      }
      assert.equal(await nav.locator('a').count(), 3)
      await open('/engagements/actions')
      await page.evaluate(() => window.scrollTo(0, 550))
      await page.waitForFunction(() => {
        const activity = document.querySelector('.activity-navigation')
        const header = document.querySelector('header')
        const offset = getComputedStyle(header).position === 'sticky' ? header.offsetHeight : 0
        return activity.getBoundingClientRect().top >= offset &&
          parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) >= offset + activity.offsetHeight
      })
      assert.equal(await nav.locator('a').last().getAttribute('aria-current'), 'page')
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
      await open('/finance/position')
      const record = nav.getByRole('button', { name: 'Record' })
      for (const [w, h] of width === 360 ? [[320, 640], [375, 812], [640, 320], [667, 320], [768, 1024]] : [[1280, 800]]) {
        await page.setViewportSize({ width: w, height: h })
        await page.evaluate(async () => {
          await new Promise(requestAnimationFrame)
          await document.fonts.ready
          await new Promise(requestAnimationFrame)
        })
        const identity = page.locator('header').getByText('Table fixture', { exact: true })
        assert.ok(await identity.evaluate(el => {
          const rect = el.getBoundingClientRect()
          return rect.width >= 64 && el.contains(document.elementFromPoint(rect.right - 1, rect.top + rect.height / 2))
        }), 'workspace visible and unobstructed at ' + w)
        assert.match(await directory.innerText(), /Financial position/)
        assert.equal((await directory.boundingBox()).y, (await record.boundingBox()).y)
        const links = nav.locator('a').filter({ visible: true })
        assert.equal(await links.count(), 3)
        const tops = await links.evaluateAll(items => items.map(item => item.getBoundingClientRect().top))
        assert.deepEqual(tops, [tops[0], tops[0], tops[0]], 'activity links at ' + w)
        await directory.press('Enter')
        await page.keyboard.press('Tab')
        assert.equal(await nav.locator('details a:focus').count(), 1)
        await page.waitForFunction(() => document.querySelector('.section-links').getBoundingClientRect().bottom <= innerHeight)
        assert.ok(await nav.evaluate(el => {
          const inset = parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop)
          return inset >= el.offsetHeight + parseFloat(getComputedStyle(el).top)
        }), 'source anchors must clear the sticky navigation')
        await page.keyboard.press('Escape')
        assert.equal(await nav.locator('summary:focus').count(), 1)
        await directory.press('Enter')
        const choices = nav.locator('details a')
        for (const target of await choices.all()) {
          await page.keyboard.press('Tab')
          assert.ok(await target.evaluate(el => el === document.activeElement))
        }
        await page.keyboard.press('Escape')
        await directory.click()
        await page.waitForFunction(() => document.querySelector('.section-links').scrollTop === 0)
        await page.keyboard.press('Escape')
        await page.keyboard.press('Tab')
        assert.equal(await record.evaluate(el => el === document.activeElement), true)
      }
      await page.setViewportSize({ width, height: 800 })
      await open('/review-cases/new')
      await page.getByRole('link', { name: 'Choose a client' }).click()
      await page.waitForURL(workspace + '/clients*')
      await open('/settings')
      if (role === 'owner') {
        await page.getByRole('searchbox', { name: 'Find a setting' }).fill('work item label')
        await page.getByRole('link', { name: 'Terminology', exact: true }).click()
        await page.locator('#terminology').waitFor()
        assert.equal(new URL(page.url()).hash, '#terminology')
        await open('/settings')
      }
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

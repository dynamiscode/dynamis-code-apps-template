import assert from 'node:assert/strict'
import axe from 'axe-core'
import { chromium } from 'playwright'

const origin = 'http://127.0.0.1:6006'
const response = await fetch(`${origin}/index.json`)
if (!response.ok) throw new Error(`Storybook index returned ${response.status}`)
const index = await response.json()
const ids = Object.values(index.entries ?? {}).filter((entry) => entry.type === 'story').map((entry) => entry.id)
assert.ok(ids.length, 'Storybook index contains no stories')

const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  const errors = []
  let currentStory = 'initialization'
  page.on('pageerror', (error) => errors.push(`${currentStory}: ${error.message}`))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(`${currentStory}: ${message.text()}`)
  })

  async function openStory(id) {
    assert.ok(ids.includes(id), `Missing story: ${id}`)
    currentStory = id
    const url = new URL('/iframe.html', origin)
    url.searchParams.set('id', id)
    url.searchParams.set('viewMode', 'story')
    const result = await page.goto(url.toString(), { waitUntil: 'networkidle' })
    assert.ok(result?.ok(), `${id}: story page returned ${result?.status()}`)
    await page.locator('#storybook-root > *').first().waitFor({ state: 'attached', timeout: 10000 })
    assert.equal(await page.locator('#storybook-error-message:visible, #storybook-error-stack:visible').count(), 0, `${id}: story render failed`)
    assert.deepEqual(errors, [], 'Storybook reported browser errors')
  }

  async function checkAxe(selector = '#storybook-root') {
    await page.addScriptTag({ content: axe.source })
    const violations = await page.evaluate(async (scope) => {
      const element = document.querySelector(scope)
      if (!element) throw new Error(`Missing axe scope: ${scope}`)
      const result = await window.axe.run(element, {
        rules: { region: { enabled: false } },
      })
      return result.violations.map(({ id, impact, nodes }) => ({ id, impact, nodes: nodes.map((node) => node.html) }))
    }, selector)
    assert.deepEqual(violations, [], `${currentStory}: axe violations`)
  }

  async function waitForFocus(locator) {
    await page.waitForFunction((element) => document.activeElement === element, await locator.elementHandle())
  }

  for (const id of ids) await openStory(id)

  await openStory('components-dialog--default')
  const trigger = page.getByRole('button', { name: 'View project details' })
  await trigger.focus()
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Project details' })
  await dialog.waitFor({ state: 'visible' })
  await page.waitForFunction((element) => element.contains(document.activeElement), await dialog.elementHandle())
  await checkAxe('[role="dialog"], dialog')
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  await waitForFocus(trigger)

  await openStory('components-tabs--default')
  const overview = page.getByRole('tab', { name: 'Overview' })
  const activity = page.getByRole('tab', { name: 'Activity' })
  await overview.focus()
  await page.keyboard.press('ArrowRight')
  await waitForFocus(activity)
  await page.keyboard.press('Enter')
  await page.locator('[role="tab"][aria-selected="true"]').filter({ hasText: 'Activity' }).waitFor()
  await page.getByText('The project was updated yesterday.').waitFor({ state: 'visible' })
  assert.ok(await page.getByRole('tab', { name: 'Reports' }).isDisabled())
  await checkAxe()

  await openStory('components-select--default')
  const select = page.getByRole('combobox', { name: 'Status' })
  await select.focus()
  await page.keyboard.press('Enter')
  const paused = page.getByRole('option', { name: 'Paused' })
  await paused.waitFor({ state: 'visible' })
  await checkAxe('body')
  await paused.click()
  await page.getByRole('combobox', { name: 'Status' }).filter({ hasText: 'Paused' }).waitFor()

  await openStory('components-input--invalid')
  const invalidInput = page.getByRole('textbox', { name: 'Email address' })
  assert.equal(await invalidInput.inputValue(), 'not-an-email')
  assert.equal(await invalidInput.getAttribute('aria-invalid'), 'true')
  await checkAxe()

  await openStory('components-select--invalid')
  assert.equal(await page.getByRole('combobox', { name: 'Status' }).getAttribute('aria-invalid'), 'true')
  await checkAxe()

  await openStory('components-input--search')
  const search = page.getByRole('textbox', { name: 'Search' })
  assert.equal(await search.inputValue(), 'Design')
  await page.getByRole('button', { name: 'Clear search' }).click()
  assert.equal(await search.inputValue(), '')
  await waitForFocus(search)
  assert.deepEqual(errors, [], 'Storybook reported browser errors')
  console.log(`Checked ${ids.length} stories, keyboard interactions, validation states, and axe accessibility.`)
} finally {
  await browser.close()
}

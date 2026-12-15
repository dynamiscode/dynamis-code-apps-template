import { chromium } from 'playwright'

const [id, output] = process.argv.slice(2)
if (!id || !output || process.argv.length !== 4) {
  console.error('Usage: npm run storybook:screenshot -- <story-id> <output.png>')
  process.exit(1)
}

const origin = 'http://127.0.0.1:6006'
let browser
try {
  const response = await fetch(`${origin}/index.json`)
  if (!response.ok) throw new Error(`Storybook index returned ${response.status}`)
  const index = await response.json()
  if (index.entries?.[id]?.type !== 'story') throw new Error(`Unknown story: ${id}`)

  browser = await chromium.launch()
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 1 })
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text())
  })
  const url = new URL('/iframe.html', origin)
  url.searchParams.set('id', id)
  url.searchParams.set('viewMode', 'story')
  const result = await page.goto(url.toString(), { waitUntil: 'networkidle' })
  if (!result?.ok()) throw new Error(`Story page returned ${result?.status()}`)
  const component = page.locator('#storybook-root > *').first()
  await component.waitFor({ state: 'visible', timeout: 10000 })
  await page.evaluate(() => document.fonts.ready)
  if (errors.length) throw new Error(errors.join('\n'))
  await component.screenshot({ path: output })
} catch (error) {
  console.error(error)
  process.exitCode = 1
} finally {
  await browser?.close()
}

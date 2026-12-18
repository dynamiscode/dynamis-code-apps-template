import { guardOrigin } from './accessibility-origin-guard.mjs'

const { A11Y_BASE_URL: base, A11Y_EMAIL: email, A11Y_PASSWORD: password } = process.env
if (!base || !email || !password) {
  console.error('A11Y_BASE_URL, A11Y_EMAIL, and A11Y_PASSWORD are required')
  process.exit(1)
}

let origin
try {
  const url = new URL(base)
  if (url.username || url.password || url.pathname !== '/' || url.search || url.hash ||
      (url.protocol !== 'https:' && !(url.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)))) throw new Error()
  origin = url.origin
} catch {
  console.error('A11Y_BASE_URL must be an HTTPS origin or a localhost HTTP origin, without credentials')
  process.exit(1)
}

let browser
try {
  const { chromium } = await import('playwright')
  const { default: axe } = await import('axe-core')
  browser = await chromium.launch()
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } })
  const page = await context.newPage()
  await guardOrigin(context, page, origin)
  page.setDefaultTimeout(15000)
  async function audit(name) {
    await page.addScriptTag({ content: axe.source })
    const violations = await page.evaluate(async () => {
      const result = await axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] } })
      return result.violations.filter((violation) => violation.impact === 'critical' || violation.impact === 'serious').map(({ id, impact }) => ({ id, impact }))
    })
    console.log(`${name}: ${violations.length} critical/serious violations`)
    for (const violation of violations) console.error(`${name}: ${violation.impact} ${violation.id}`)
    if (violations.length) throw new Error('accessibility audit failed')
    await page.setViewportSize({ width: 320, height: 800 })
    if (await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)) throw new Error('horizontal overflow')
    await page.setViewportSize({ width: 1280, height: 900 })
  }
  await page.goto(`${origin}/login`)
  await page.locator('#email').waitFor()
  await audit('login')
  await page.waitForFunction(() => {
    const form = document.querySelector('#email')?.form
    const key = form && Object.keys(form).find((name) => name.startsWith('__reactProps$'))
    return Boolean(key && typeof form[key].onSubmit === 'function')
  })
  if (new URL(page.url()).origin !== origin) throw new Error('login reached an unexpected origin')
  await page.fill('#email', email)
  await page.fill('#password', password)
  await page.click('form:has(#email) button[type="submit"]')
  await page.waitForURL((url) => url.origin === origin && /^\/workspaces\/[^/]+$/.test(url.pathname), { timeout: 30000 })
  await page.locator('h1[data-workspace-home]').waitFor()
  await audit('workspace')
  console.log('Login and workspace accessibility smoke passed; 320px reflow checked.')
} catch {
  console.error('Accessibility smoke failed. Check browser installation, disposable credentials, single-workspace membership, and the deployed frontend.')
  process.exitCode = 1
} finally {
  if (browser) await browser.close()
}

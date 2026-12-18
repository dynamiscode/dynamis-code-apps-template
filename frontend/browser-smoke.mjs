import { chromium } from 'playwright'
import { existsSync } from 'node:fs'
import { delimiter, join } from 'node:path'

export async function launch(args = []) {
  const candidates = ['/opt/google/chrome/chrome', '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    ...['headless_shell', 'headless-shell', 'chromium', 'chromium-browser', 'google-chrome', 'google-chrome-stable', 'google-chrome-beta', 'google-chrome-unstable'].flatMap((name) => (process.env.PATH || '').split(delimiter).map((dir) => join(dir, name)))]
  const executablePath = process.env.CHROME_PATH || candidates.find(existsSync)
  const browser = await chromium.launch({ executablePath, args })
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 } })
  context.setDefaultTimeout(15000)
  context.setDefaultNavigationTimeout(15000)
  return { browser, context, page: await context.newPage() }
}

export async function signIn(page, email, password) {
  await page.waitForFunction(() => {
    const input = document.querySelector('#email')
    const form = input?.form
    const key = form && Object.keys(form).find((name) => name.startsWith('__reactProps$'))
    return Boolean(input && Object.keys(input).some((name) => name.startsWith('__reactProps$')) && key && typeof form[key].onSubmit === 'function')
  }, null, { timeout: 120000 })
  await page.fill('#email', email)
  await page.fill('#password', password)
  await page.click('form:has(#email) button[type="submit"]')
}

import { fileURLToPath } from 'node:url'
import { launch, signIn } from './browser-smoke.mjs'
import { guardOrigin } from './accessibility-origin-guard.mjs'

const { A11Y_BASE_URL: base, A11Y_EMAIL: email, A11Y_PASSWORD: password, A11Y_LOCALE: locale = 'en' } = process.env
if (!base || !email || !password || !['en', 'es'].includes(locale)) throw new Error('A11Y_BASE_URL, A11Y_EMAIL, A11Y_PASSWORD, and A11Y_LOCALE=en|es are required')
let origin
try {
  const url = new URL(base)
  if (url.username || url.password || url.pathname !== '/' || url.search || url.hash ||
      (url.protocol !== 'https:' && !(url.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)))) throw new Error()
  origin = url.origin
} catch {
  throw new Error('A11Y_BASE_URL must be an HTTPS origin or a localhost HTTP origin, without credentials')
}
const { browser, context, page } = await launch()
context.setDefaultNavigationTimeout(120000)
let failed = false
const timer = setTimeout(() => { console.error('accessibility smoke timed out'); process.exit(1) }, 15 * 60 * 1000)
async function audit(name) {
  await page.addScriptTag({ path: fileURLToPath(new URL('./axe-smoke.min.js', import.meta.url)) })
  const result = await page.evaluate(() => axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] } }))
  const blocking = result.violations.filter((v) => v.impact === 'critical' || v.impact === 'serious')
  console.log(`${name}: ${result.violations.length} violations, ${blocking.length} critical/serious`)
  for (const v of blocking) {
    console.error(`${name}: ${v.impact} ${v.id}: ${v.help}`)
    console.error(`${name}: targets ${JSON.stringify(v.nodes.map((node) => node.target))}`)
    for (const node of v.nodes) console.error(`${JSON.stringify(node.target)} ${node.failureSummary}`)
  }
  if (blocking.length) failed = true
}
async function reflow(name) {
  await page.setViewportSize({ width: 320, height: 800 })
  if (await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)) throw new Error(`${name} page has horizontal overflow at 320 CSS pixels`)
  await page.setViewportSize({ width: 1280, height: 900 })
}
async function wait(selector) { await page.waitForSelector(selector, { state: 'attached' }) }
try {
  await guardOrigin(context, page, origin)
  await page.goto('data:text/html,<div role="alert" tabindex="-1">Error</div><script>setTimeout(() => document.querySelector("[role=alert]").focus(), 300)</script>')
  await page.waitForFunction(() => document.activeElement?.getAttribute('role') === 'alert', null, { timeout: 5000 })
  await page.goto(`${origin}/login`)
  await wait('#email')
  await audit('login')
  await reflow('login')
  const session = await context.newCDPSession(page)
  const { nodes } = await session.send('Accessibility.getFullAXTree')
  for (const [role, name] of [['textbox', 'Email'], ['button', 'Sign in']]) {
    if (!nodes.some((node) => node.role?.value === role && node.name?.value === name)) throw new Error(`login accessibility tree lacks ${role} named ${name}`)
  }
  await session.detach()
  const loginSubmit = 'form:has(#email) button[type="submit"]'
  await page.waitForSelector(`${loginSubmit}:enabled`, { timeout: 120000 })
  await page.focus('#email')
  for (const selector of ['#password', 'button[aria-pressed]', loginSubmit]) {
    await page.keyboard.press('Tab')
    await page.waitForFunction((selector) => document.activeElement?.matches(selector), selector, { timeout: 5000 })
  }
  await page.goto(`${origin}/password-reset`)
  await wait('#password-reset-heading')
  await audit('password reset')
  await reflow('password reset')
  await page.goto(`${origin}/login`)
  await wait('#email')
  if (new URL(page.url()).origin !== origin) throw new Error('login reached an unexpected origin')
  await signIn(page, email, password)
  await page.waitForURL((url) => url.origin === origin && (url.pathname === '/' || /^\/workspaces\/[^/]+$/.test(url.pathname)), { timeout: 15000 })
  let workspacePath = new URL(page.url()).pathname
  if (workspacePath === '/') {
    const workspaceLink = page.locator('[role="listbox"] a[href^="/workspaces/"]').first()
    await workspaceLink.waitFor({ state: 'visible', timeout: 15000 })
    const href = await workspaceLink.getAttribute('href')
    if (!href) throw new Error('workspace picker did not expose a workspace link')
    workspacePath = href
    await page.goto(`${origin}${workspacePath}`)
    await page.waitForFunction((path) => location.pathname === path, workspacePath, { timeout: 15000 })
  }
  await page.goto(`${origin}/account/language`)
  await wait(`input[name="locale"][value="${locale}"]`)
  await page.waitForFunction(() => {
    const form = document.querySelector('form:has(input[name="locale"])')
    const key = form && Object.keys(form).find((name) => name.startsWith('__reactProps$'))
    return Boolean(key && typeof form[key].onSubmit === 'function')
  }, null, { timeout: 120000 })
  const radio = `label:has(> input[name="locale"][value="${locale}"]) > button[role="radio"]`
  await page.click(radio)
  await page.waitForFunction((selector) => document.querySelector(selector)?.getAttribute('aria-checked') === 'true', radio, { timeout: 5000 })
  await page.click('form:has(input[name="locale"]) button[type="submit"]')
  await page.waitForFunction(() => Boolean(document.querySelector('[role="status"], [role="alert"]')), null, { timeout: 5000 })
  const alert = await page.evaluate(() => document.querySelector('[role="alert"]')?.innerText ?? '')
  if (alert) throw new Error(`language update failed: ${alert}`)
  await page.goto(origin + workspacePath)
  await page.waitForFunction((locale) => document.documentElement.lang === locale, locale, { timeout: 5000 })
  for (const [path, name, marker] of [
    [workspacePath, 'workspace', '#home-due-actions'],
    [`${workspacePath}/clients`, 'clients', 'a[href$="/clients/new"]'],
    [`${workspacePath}/clients/new`, 'new client', '#client-display-name'],
    [`${workspacePath}/files`, 'files', '#files-list-heading'],
    [`${workspacePath}/settings/members`, 'members', '#member-search'],
    [`${workspacePath}/settings/invitations`, 'invitations', '#invite-email'],
    [`${workspacePath}/settings/tokens`, 'tokens', '#token-name'],
    [`${workspacePath}/settings/general`, 'general settings', '#workspace-locale'],
    ['/notifications', 'notifications', 'h1'], ['/account', 'account', 'h1'],
    ['/account/language', 'language', 'input[name="locale"]'], ['/account/sessions', 'sessions', 'h1'], ['/account/security', 'security', 'h1'],
  ]) {
    await page.goto(origin + path)
    await wait(marker)
    await page.waitForFunction((path) => location.pathname === path, path, { timeout: 5000 })
    await audit(`${name} (${locale})`)
    await reflow(name)
  }
  await page.emulateMedia({ reducedMotion: 'reduce' })
  if (!await page.evaluate(() => matchMedia('(prefers-reduced-motion: reduce)').matches)) throw new Error('reduced-motion preference was not honored')
  if (failed) throw new Error('accessibility audit found critical or serious violations')
  console.log('accessibility: keyboard, 320px reflow, and accessibility tree passed')
} finally {
  clearTimeout(timer)
  await browser.close()
}

import { launch, signIn } from './browser-smoke.mjs'
import { webMCPCheck } from './webmcp-smoke-check.mjs'

const { WEBMCP_BASE_URL: base, WEBMCP_EMAIL: email, WEBMCP_PASSWORD: password, WEBMCP_WORKSPACE_ID: workspace } = process.env
if (!base || !email || !password || !workspace) throw new Error('WEBMCP_BASE_URL, WEBMCP_EMAIL, WEBMCP_PASSWORD, and WEBMCP_WORKSPACE_ID are required')
for (const label of (process.env.WEBMCP_BROWSERS || 'chrome').split(',').map((name) => name.trim()).filter(Boolean)) {
  if (label !== 'chrome') throw new Error(`browser ${JSON.stringify(label)} is not supported: Chromium only`)
  const { browser, page } = await launch(['--enable-experimental-web-platform-features', '--enable-features=WebMCPTesting,DevToolsWebMCPSupport'])
  const timer = setTimeout(() => { console.error('WebMCP smoke timed out'); process.exit(1) }, 15 * 60 * 1000)
  try {
    await page.goto(`${base}/login`)
    await signIn(page, email, password)
    await page.waitForFunction(() => location.pathname === '/' || location.pathname.startsWith('/workspaces/'), null, { timeout: 15000 })
    const workspacePath = `/workspaces/${workspace}`
    const checks = [
      ['/', 'workspace-create-v1'],
      [`${workspacePath}/settings/members`, 'member-role-update-v1'],
      [`${workspacePath}/settings/members`, 'member-remove-v1'],
      [`${workspacePath}/settings/members`, 'ownership-transfer-v1'],
      [`${workspacePath}/settings/invitations`, 'invitation-revoke-v1'],
      [`${workspacePath}/settings/tokens`, 'token-revoke-v1'],
      ['/account/sessions', 'session-revoke-v1'],
      [`${workspacePath}/settings/export`, 'workspace-export-v1'],
    ]
    let native = false
    for (const [path, name] of checks) {
      await page.goto(base + path)
      await page.waitForFunction((name) => {
        const target = document.querySelector(`[data-webmcp-tool="${name}"]`)
        return target && Object.keys(target).some((key) => key.startsWith('__reactProps$'))
      }, name, { timeout: 120000 })
      if (path.endsWith('/settings/members')) {
        await page.locator(`details:has([data-webmcp-tool="${name}"]) > summary`).first().click()
      }
      if (name === 'member-role-update-v1') {
        const form = page.locator('[data-webmcp-tool="member-role-update-v1"]').first()
        const role = form.locator('select[name="role"]')
        const consent = form.getByRole('checkbox')
        const current = await role.inputValue()
        const next = current === 'admin' ? 'member' : 'admin'
        if (await consent.count()) throw new Error('Unchanged role asks for confirmation')
        await role.selectOption(next)
        await consent.press('Space')
        if (!await consent.isChecked()) throw new Error('Keyboard confirmation failed')
        await role.selectOption(current)
        await role.selectOption(next)
        if (await consent.isChecked()) throw new Error('Role change retained stale confirmation')
        await role.selectOption(current)
      }
      const result = await page.evaluate(webMCPCheck.replace('%s', JSON.stringify(name)))
      if (result.error) throw new Error(`${name}: ${result.error}`)
      if (!result.supported) continue
      native = true
      if (!result.focused || !result.prepared || result.activated || result.confirmed || result.mutations !== 0 || !result.redacted) throw new Error(`${name} preparation failed: ${JSON.stringify(result)}`)
    }
    await page.goto(`${base}${workspacePath}/settings/audit`)
    await page.waitForSelector('h1', { state: 'attached' })
    if (await page.locator('[data-webmcp-tool]').count()) throw new Error('audit page exposed WebMCP controls')
    if (!native && process.env.WEBMCP_REQUIRE_NATIVE === '1') throw new Error('native WebMCP unavailable')
    console.log(native ? `${label}: all eight WebMCP tools and ordinary controls passed` : `${label}: all eight ordinary controls present; WebMCP unavailable`)
  } finally {
    clearTimeout(timer)
    await browser.close()
  }
}

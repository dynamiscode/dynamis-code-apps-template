import assert from 'node:assert/strict'
import { spawn, execFileSync } from 'node:child_process'
import { mkdtemp, realpath, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { after, before, test } from 'node:test'
import { chromium } from 'playwright'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const owner = 'playwright@example.com'
const password = 'playwright-password-123'
const credential = 'browser-fixture-service-secret'
let temp, serverBinary, seedBinary, smtpBinary, browser

function run(command, args, cwd = root) {
  return execFileSync(command, args, { cwd, stdio: 'pipe', encoding: 'utf8' })
}

async function port() {
  const server = createServer()
  await new Promise((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  const number = server.address().port
  await new Promise((resolve, reject) => server.close(error => error ? reject(error) : resolve()))
  return number
}

async function start(command, args, options, ready, processes) {
  const child = spawn(command, args, { ...options, stdio: ['ignore', 'pipe', 'pipe'] })
  processes.push(child)
  let output = ''
  child.stdout.on('data', chunk => { output += chunk })
  child.stderr.on('data', chunk => { output += chunk })
  let failure
  child.on('error', error => { failure = error })
  child.on('exit', code => { failure = new Error(`${command} exited with ${code}`) })
  const deadline = Date.now() + 120_000
  while (Date.now() < deadline) {
    if (failure) throw new Error(`${failure}\n${output}`)
    try {
      const response = await fetch(ready, { signal: AbortSignal.timeout(Math.max(1, deadline - Date.now())) })
      if (response.ok) return
    } catch {}
    await new Promise(resolve => setTimeout(resolve, 200))
  }
  throw new Error(`server not ready at ${ready}\n${output}`)
}

async function stop(processes) {
  await Promise.all(processes.map(child => new Promise(resolve => {
    if (!child.pid || child.exitCode !== null || child.signalCode !== null) return resolve()
    child.once('exit', resolve)
    child.kill('SIGKILL')
  })))
}

async function appFixture(app, setup, action, workspaceFixture = false) {
  const dir = await mkdtemp(join(temp, 'app-'))
  const processes = []
  try {
    let appDir = root
    let binary = serverBinary
    if (app !== 'root') {
      appDir = join(dir, 'app')
      run('go', ['run', './cmd/scaffold', '-output', appDir, '-name', 'Browser fixture', '-module', 'example.com/browser/fixture', '-repository', 'https://example.com/browser/fixture', '-security-url', 'https://example.com/security', '-maintainer', '@browser', '-source', 'https://example.com/template', '-version', '0.1.0', '-commit', 'a'.repeat(40), '-capabilities', setup || app === 'generated-identity' || (workspaceFixture && app === 'generated') ? 'Core,Identity' : app === 'generated-full' ? 'Core,Identity,Agent,Clients,Catalog,Transactions,Files' : 'Core,Identity,Agent,Clients,Files'])
      binary = join(dir, 'server')
      run('go', ['build', '-o', binary, './cmd/server'], appDir)
      run('npm', ['ci', '--no-audit', '--no-fund'], join(appDir, 'frontend'))
    }
    let smtpPort, caFile
    if (workspaceFixture) {
      smtpPort = await port()
      caFile = join(dir, 'ca.pem')
      const smtp = spawn(smtpBinary, [`127.0.0.1:${smtpPort}`, caFile], { stdio: ['ignore', 'pipe', 'pipe'] })
      processes.push(smtp)
      await new Promise((resolve, reject) => {
        let output = ''
        smtp.stdout.on('data', chunk => { output += chunk; if (output.includes('ready')) resolve() })
        smtp.stderr.on('data', chunk => { output += chunk })
        smtp.once('error', reject)
        smtp.once('exit', code => reject(new Error(`SMTP fixture exited ${code}: ${output}`)))
      })
      const rootsFile = join(dir, 'roots.go')
      const overlayFile = join(dir, 'overlay.json')
      await writeFile(rootsFile, 'package main\nimport ("crypto/x509"; "os")\nfunc init() { pem, err := os.ReadFile(os.Getenv("BROWSER_TEST_CA")); if err != nil { panic(err) }; roots := x509.NewCertPool(); if !roots.AppendCertsFromPEM(pem) { panic("invalid test CA") }; x509.SetFallbackRoots(roots) }\n')
      await writeFile(overlayFile, JSON.stringify({ Replace: { [join(appDir, 'cmd/server/browserfixture_roots.go')]: rootsFile } }))
      binary = join(dir, 'server')
      run('go', ['build', '-overlay', overlayFile, '-o', binary, './cmd/server'], appDir)
    }
    const frontendPort = await port()
    const backendPort = await port()
    const origin = `http://127.0.0.1:${frontendPort}`
    const backend = `http://127.0.0.1:${backendPort}`
    const common = { ...process.env, PRIVATE_UI_SERVICE_CREDENTIAL: credential, GO_UI_SERVICE_TOKEN: credential }
    const backendEnv = { ...Object.fromEntries(['PATH', 'HOME', 'TMPDIR', 'GOCACHE', 'GOMODCACHE', 'GOPATH', 'GOROOT'].filter(key => process.env[key]).map(key => [key, process.env[key]])), PRIVATE_UI_SERVICE_CREDENTIAL: credential, GO_UI_SERVICE_TOKEN: credential }
    await start(binary, [], { cwd: appDir, env: { ...backendEnv, DATABASE_DRIVER: 'sqlite', SQLITE_PATH: join(dir, 'app.db'), STORAGE_DRIVER: 'local', STORAGE_LOCAL_PATH: join(dir, 'files'), HTTP_ADDRESS: `127.0.0.1:${backendPort}`, HTTP_SECURE: 'false', HTTP_REQUESTS_PER_MINUTE: '10000', HTTP_AUTH_REQUESTS_PER_MINUTE: '1000', MULTI_WORKSPACE_ENABLED: 'true', APP_PUBLIC_URL: origin, BOOTSTRAP_SETUP_TOKEN: setup ? 'setup-test-token' : '', BOOTSTRAP_ADMIN_EMAIL: setup ? '' : owner, BOOTSTRAP_ADMIN_PASSWORD: setup ? '' : password, BOOTSTRAP_ADMIN_WORKSPACE: setup ? '' : 'Browser fixture', ...(workspaceFixture ? { BROWSER_TEST_CA: caFile, GODEBUG: 'x509usefallbackroots=1', ENCRYPTION_KEY: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=' } : {}) } }, `${backend}/health/ready`, processes)
    if (workspaceFixture) run(seedBinary, [join(dir, 'app.db'), 'member'])
    await start(join(appDir, 'frontend/node_modules/.bin/vite'), ['--host', '127.0.0.1', '--port', String(frontendPort), '--strictPort', '--bypass-lock'], { cwd: join(appDir, 'frontend'), env: { ...common, PRIVATE_UI_API_URL: backend, GO_UI_API_URL: backend, PUBLIC_ORIGIN: origin } }, `${origin}/${setup ? 'setup' : 'login'}`, processes)
    await action(origin, join(dir, 'app.db'), smtpPort)
  } finally {
    await stop(processes)
    await rm(dir, { recursive: true, force: true })
  }
}

async function contextPage(width = 1280, height = 900) {
  const context = await browser.newContext({ viewport: { width, height }, reducedMotion: 'reduce' })
  context.setDefaultTimeout(5000)
  context.setDefaultNavigationTimeout(15000)
  return [context, await context.newPage()]
}

async function wait(page, expression, message, timeout = 5000) {
  try { await page.waitForFunction(expression, null, { timeout }) } catch (error) {
    throw new Error(`${message}: ${error.message}\npage: ${page.url()}\ntext: ${(await page.locator('body').innerText().catch(() => '')).slice(0, 600)}`)
  }
}

before(async () => {
  temp = await realpath(await mkdtemp(join(tmpdir(), 'ssr-js-')))
  serverBinary = join(temp, 'server')
  run('go', ['build', '-o', serverBinary, './cmd/server'])
  seedBinary = join(temp, 'seed')
  run('go', ['build', '-o', seedBinary, './internal/ssrtest/fixture'])
  smtpBinary = join(temp, 'smtp')
  run('go', ['build', '-o', smtpBinary, './internal/ssrtest/smtp'])
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {})
})
after(async () => {
  await browser?.close()
  if (temp) await rm(temp, { recursive: true, force: true })
})

async function signIn(page, origin, email = owner) {
  await page.goto(`${origin}/login`)
  await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
  await page.locator('#email').fill(email)
  await page.locator('#password').fill(password)
  await page.locator('form:has(#email) button[type="submit"]').click({ noWaitAfter: true })
  await wait(page, `location.pathname !== '/login'`, 'sign-in failed', 60000)
}

async function nativeMode(context, page, mode, origin) {
  const session = await context.newCDPSession(page)
  if (mode === 'no-javascript') {
    await session.send('Emulation.setScriptExecutionDisabled', { value: true })
  } else {
    await session.send('Network.enable')
    await session.send('Network.setCacheDisabled', { cacheDisabled: true })
    await session.send('Network.setBlockedURLs', { urlPatterns: [`${origin}/@vite/*`, `${origin}/@react-refresh`, `${origin}/src/*`, `${origin}/node_modules/*`].map(urlPattern => ({ urlPattern, block: true })) })
  }
}

for (const app of ['root', 'generated-full']) {
  test(`SSR remaining native forms ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const data = JSON.parse(run(seedBinary, [db, 'remaining']))
      const ws = `/workspaces/${workspace}`
      const [context, page] = await contextPage()
      try {
        await nativeMode(context, page, 'no-javascript', origin)
        await signIn(page, origin)
        const cookies = await context.cookies()
        const session = cookies.find(c => c.name === 'session' && c.httpOnly && !c.secure && c.sameSite === 'Lax')?.value
        const csrf = cookies.find(c => c.name === 'csrf' && c.httpOnly && !c.secure && c.sameSite === 'Lax')?.value
        assert.ok(session && csrf, 'missing session or CSRF cookie')
        const deny = async (label, path, values) => {
          for (const bad of ['csrf', 'origin']) {
            const response = await fetch(origin + path, { method: 'POST', redirect: 'manual', headers: { 'Content-Type': 'application/x-www-form-urlencoded', Origin: bad === 'origin' ? 'https://attacker.example' : origin, Cookie: `session=${session}; csrf=${csrf}` }, body: new URLSearchParams({ ...values, csrf: bad === 'csrf' ? 'bad-csrf' : csrf }) })
            assert.equal(response.status, 403, `${label} bad ${bad}`)
            await response.arrayBuffer()
          }
        }
        await deny('workspace-create', '/', { name: 'Nope' })
        await deny('allowances', '/admin/workspace-allowances', { operation: 'allowance', userId: '1', limit: '1' })
        await deny('deletion', `${ws}/settings/deletion`, { operation: 'delete', confirm: 'yes', consequenceToken: 'x' })
        await deny('stages', `${ws}/settings/engagement-stages`, { operation: 'create', name: 'X', kind: 'open' })
        await deny('client', `${ws}/clients/${data.client}`, { operation: 'field', field: 'email', value: 'a@example.com', version: '1' })
        const bodyHas = text => `document.body.innerText.includes(${JSON.stringify(text)})`
        const stageHas = name => `Array.from(document.querySelectorAll('input')).some(el => el.value === ${JSON.stringify(name)})`
        const stageBefore = (first, second) => `(() => { const v = Array.from(document.querySelectorAll('input')).map(el => el.value); const a = v.indexOf(${JSON.stringify(first)}), b = v.indexOf(${JSON.stringify(second)}); return a >= 0 && b >= 0 && a < b })()`
        const stages = `${origin}${ws}/settings/engagement-stages`
        const createStage = async name => {
          await page.goto(stages)
          await page.locator('#engagement-stage-name').waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#engagement-stage-name').fill(name)
          await page.locator('form:has(#engagement-stage-name) button[type="submit"]').click()
        }
        await createStage('Browser stage')
        await wait(page, stageHas('Browser stage'), 'stage create failed')
        await page.locator('#engagement-stage-name').fill('   ')
        await page.locator('form:has(#engagement-stage-name) button[type="submit"]').click()
        await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('input[name="name"]')?.value.trim() === ''`, 'invalid stage draft not preserved')
        await createStage('Archive Me')
        await wait(page, stageHas('Archive Me'), 'archive-me create failed')
        const [enhancedContext, enhanced] = await contextPage()
        try {
          await signIn(enhanced, origin)
          await enhanced.goto(stages)
          await enhanced.locator('input[data-stage-name]').first().waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `(() => { const b = document.querySelector('button[aria-label="Stage actions for Archive Me"]'); return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'stages did not hydrate', 15000)
          const stageAction = async (name, action) => {
            await enhanced.locator(`button[aria-label="Stage actions for ${name}"]`).click()
            await enhanced.locator('[role="menuitem"]').first().waitFor({ state: 'visible', timeout: 15000 })
            await enhanced.locator(`//*[@role="menuitem" and normalize-space()="${action}"]`).click()
          }
          await stageAction('Archive Me', 'Move up')
          await wait(enhanced, stageBefore('Archive Me', 'Browser stage'), 'reorder up failed')
          await createStage('Stale Maker')
          await wait(page, stageHas('Stale Maker'), 'stale-maker create failed')
          await stageAction('Browser stage', 'Move up')
          await enhanced.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, stageHas('Stale Maker'), 'stale retry did not carry a fresh snapshot')
          await stageAction('Browser stage', 'Move up')
          await wait(enhanced, stageBefore('Browser stage', 'Archive Me'), 'stale retry did not succeed with fresh snapshot')
          await enhanced.goto(stages)
          await enhanced.locator('input[data-stage-name]').first().waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `(() => { const b = document.querySelector('button[aria-label="Stage actions for First"]'); return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'stages did not hydrate', 15000)
          await stageAction('First', 'Move to Won')
          await enhanced.locator('[role="alertdialog"]').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, 'confirm-move checkbox missing')
          await enhanced.locator('[role="alertdialog"] button[role="checkbox"]').click()
          await enhanced.locator('form:has(input[name="operation"][value="reorder"]) button[type="submit"]').click()
          await wait(enhanced, `document.querySelectorAll('script').length > 0 && (() => { const v = Array.from(document.querySelectorAll('input')).map(el => el.value); return v.indexOf('Browser stage') >= 0 && v.indexOf('First') > v.indexOf('Browser stage') })()`, 'group move confirm failed')
          await stageAction('Archive Me', 'Archive Archive Me')
          await enhanced.locator('[role="alertdialog"]').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, 'archive confirm checkbox missing')
          await enhanced.locator('[role="alertdialog"] button[role="checkbox"]').click()
          await enhanced.locator('//button[normalize-space()="Confirm archive"]').click()
          await wait(enhanced, `!${stageHas('Archive Me')}`, 'archive failed')
          await page.goto(`${origin}${ws}/settings/deletion`)
          await wait(page, `!!document.querySelector('input[name="consequenceToken"]')`, 'deletion form missing')
          await page.locator('form:has(input[name="consequenceToken"]) input[name="confirm"]').click()
          await page.evaluate(() => { document.querySelector('input[name="scheduled_at"]').value = '2099-01-02T10:30' })
          await page.locator('form:has(input[name="consequenceToken"]) button[name="operation"][value="schedule"]').click()
          await wait(page, bodyHas('Scheduled deletion'), 'schedule failed')
          await page.locator('form:has(input[name="operation"][value="cancel-scheduled"]) button[type="submit"]').click()
          await wait(page, `!${bodyHas('Scheduled deletion')}`, 'cancel-scheduled failed')
          await page.goto(`${origin}/workspaces/${data.disposable}/settings/deletion`)
          await wait(page, `!!document.querySelector('input[name="consequenceToken"]')`, 'disposable deletion form missing')
          await page.locator('form:has(input[name="consequenceToken"]) input[name="confirm"]').click()
          await page.locator('form:has(input[name="consequenceToken"]) button[name="operation"][value="delete"]').click()
          await wait(page, `location.pathname === ${JSON.stringify(ws)}`, 'delete-now did not land on fixture workspace', 15000)
          const clientPath = `${origin}${ws}/clients/${data.client}`
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `(() => { const b = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === 'Edit'); return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'client page did not hydrate', 15000)
          await enhanced.locator('//dt[normalize-space()="Display name"]/following-sibling::dd[1]//button[normalize-space()="Edit"]').click()
          await enhanced.locator('form:has(input[name="field"][value="display_name"]) input[name="value"]').waitFor({ state: 'visible', timeout: 15000 })
          await enhanced.locator('form:has(input[name="field"][value="display_name"]) input[name="value"]').fill('Ada Browser')
          await enhanced.locator('form:has(input[name="field"][value="display_name"]) button[type="submit"]').click()
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, bodyHas('Ada Browser'), 'client field save failed')
          await page.goto(clientPath)
          await page.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#timeline-text').fill('Browser timeline note')
          await page.locator('form:has(#timeline-text) button[type="submit"]').click()
          await wait(page, bodyHas('Browser timeline note'), 'timeline add failed')
          await page.locator('#timeline-text').fill('   ')
          await page.locator('form:has(#timeline-text) button[type="submit"]').click()
          await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `(() => { const b = [...document.querySelectorAll('button')].find(x => x.textContent.trim() === 'Archive'); return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'client page did not hydrate', 15000)
          await enhanced.locator('//button[normalize-space()="Archive"]').click()
          await enhanced.locator('[role="alertdialog"]').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `!!document.querySelector('[role="alertdialog"] button[role="checkbox"]')`, 'client archive confirm checkbox missing')
          await enhanced.locator('[role="alertdialog"] button[role="checkbox"]').click()
          await enhanced.locator('form:has(input[name="operation"][value="archive"]) button[type="submit"]').click()
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, bodyHas('This client is archived'), 'client archive failed')
          await enhanced.locator('form:has(input[name="operation"][value="unarchive"]) button[type="submit"]').click()
          await enhanced.goto(clientPath)
          await enhanced.locator('#timeline-text').waitFor({ state: 'visible', timeout: 15000 })
          await wait(enhanced, `!${bodyHas('This client is archived')}`, 'client unarchive failed')
        } finally { await enhancedContext.close() }
        run(seedBinary, [db, 'mfa'])
        await page.goto(`${origin}/admin/workspace-allowances`)
        const attest = 'form:has(input[name="operation"][value="attest"])'
        await page.locator(`${attest} input[name="workspaceId"]`).waitFor({ state: 'visible', timeout: 15000 })
        await page.locator(`${attest} input[name="workspaceId"]`).fill(String(data.manager))
        await page.locator(`${attest} input[name="userId"]`).fill(String(data.owner))
        await page.locator(`${attest} input[name="reference"]`).fill('browser-evidence-1')
        await page.locator(`${attest} input[name="attested"]`).click()
        const [attestation] = await Promise.all([
          page.waitForResponse(response => response.url() === `${origin}/admin/workspace-allowances` && response.request().method() === 'POST'),
          page.locator(`${attest} button[type="submit"]`).click(),
        ])
        assert.equal(attestation.status(), 303, 'attestation was not recorded')
        await wait(page, `document.querySelectorAll('script').length > 0 && !!document.querySelector('input[name="limit"]')`, 'attest did not return to allowances page')
        const allowance = `form:has(input[name="operation"][value="allowance"]):has(input[name="userId"][value="${data.member}"])`
        await page.locator(`${allowance} input[name="limit"]`).fill('abc')
        await page.locator(`${allowance} button[type="submit"]`).click()
        await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector(${JSON.stringify(`${allowance} input[name="limit"]`)})?.value === 'abc'`, 'allowance draft not preserved')
        await page.goto(`${origin}/intake/${data.intake}`)
        await page.locator('input[name="name"]').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('input[name="name"]').fill('Browser Visitor')
        await page.locator('input[name="email"]').fill('visitor@example.com')
        await page.locator('textarea[name="notes"]').fill('Browser hello')
        await page.locator('input[name="consent"]').click()
        await page.locator('form:has(input[name="name"]) button[type="submit"]').click()
        await wait(page, bodyHas('Thank you'), 'intake submit failed')
        await page.goto(`${origin}/intake/${data.intake}`)
        await page.locator('input[name="name"]').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('input[name="name"]').fill('Draft Person')
        await page.locator('input[name="email"]').fill('not-an-email')
        await page.locator('input[name="consent"]').click()
        await page.locator('form:has(input[name="name"]) button[type="submit"]').click()
        await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector('input[name="name"]')?.value === 'Draft Person'`, 'intake draft not preserved')
        const [memberContext, member] = await contextPage()
        try {
          await nativeMode(memberContext, member, 'no-javascript', origin)
          await signIn(member, origin, 'playwright-member@example.com')
          await member.goto(`${origin}/`)
          await member.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
          await member.locator('#workspace-name').fill('   ')
          await member.locator('form:has(#workspace-name) button[type="submit"]').click()
          await member.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
          await member.goto(`${origin}/`)
          await member.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
          await member.locator('#workspace-name').fill('Browser Created Workspace')
          await member.locator('form:has(#workspace-name) button[type="submit"]').click()
          await wait(member, `location.pathname.startsWith('/workspaces/') && location.pathname !== ${JSON.stringify(ws)}`, 'workspace create failed', 15000)
        } finally { await memberContext.close() }
      } finally { await context.close() }
    }, true)
  })
}

test('SSR settings identity native', { timeout: 900_000 }, async () => {
  await appFixture('generated-identity', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    const [context, page] = await contextPage()
    try {
      const addresses = [], recoveryResponses = []
      page.on('request', request => addresses.push(request.url()))
      page.on('response', response => {
        if (response.request().resourceType() === 'document' && response.request().method() === 'POST') {
          recoveryResponses.push({ path: new URL(response.url()).pathname, status: response.status(), policy: response.headers()['referrer-policy'] })
        }
      })
      await nativeMode(context, page, 'no-javascript', origin)
      await signIn(page, origin)
      const invitations = `${origin}/workspaces/${workspace}/settings/invitations`
      await page.goto(invitations)
      await page.locator('#invite-email').fill('native-retry@example.com')
      await page.locator('form:has(#invite-email) button[type="submit"]').click()
      await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
      assert.equal(await page.locator('input[name="email"]').inputValue(), 'native-retry@example.com')
      await page.locator('select[name="role"]').selectOption('admin')
      assert.equal(await page.locator('select[name="role"]').inputValue(), 'admin')
      await page.locator('form button[type="submit"]').click()
      await wait(page, `document.body.textContent.includes('Copy this invitation link')`, 'invitation retry did not succeed')
      const invitationLink = await page.locator('input[readonly]').inputValue()
      const invitationURL = new URL(invitationLink)
      assert.ok(invitationURL.pathname, 'invitation link missing or invalid')
      const invitationSecret = invitationURL.pathname.split('/').at(-1)
      assert.ok(invitationSecret, 'invitation secret missing')
      const tokens = `${origin}/workspaces/${workspace}/settings/tokens`
      await page.goto(tokens)
      const csrf = await page.locator('form:has(#token-name) input[name="csrf"]').inputValue()
      const cookies = await context.cookies(origin)
      for (const endpoint of ['invitations', 'members', 'tokens', 'member-tokens', 'provisioning']) {
        for (const scenario of ['cross-origin', 'null-origin', 'missing-origin', 'invalid-csrf', 'anonymous']) {
          const headers = { 'Content-Type': 'application/x-www-form-urlencoded' }
          const headerOrigin = scenario === 'cross-origin' ? 'https://evil.example' : scenario === 'null-origin' ? 'null' : scenario === 'missing-origin' ? '' : origin
          if (headerOrigin) headers.Origin = headerOrigin
          if (scenario !== 'anonymous') headers.Cookie = cookies.map(cookie => `${cookie.name}=${cookie.value}`).join('; ')
          const response = await fetch(`${origin}/workspaces/${workspace}/settings/${endpoint}`, { method: 'POST', redirect: 'manual', headers, body: new URLSearchParams({ action: 'create', operation: 'create', name: 'rejected', scope: 'workspace:read', csrf: scenario === 'invalid-csrf' ? 'invalid' : csrf }) })
          assert.equal(response.status, scenario === 'anonymous' && endpoint !== 'provisioning' ? 303 : 403, `${endpoint}/${scenario}`)
          await response.arrayBuffer()
        }
      }
      await page.locator('#token-name').fill('native-retry-token')
      await page.locator('form:has(#token-name) button[type="submit"]').click()
      await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
      assert.equal(await page.locator('input[name="name"]').inputValue(), 'native-retry-token')
      await page.locator('input[name="scope"][value="workspace:read"]').click()
      await page.locator('form button[type="submit"]').click()
      await wait(page, `document.body.textContent.includes('Copy this token now')`, 'token retry did not succeed')
      const secret = await page.locator('code').textContent()
      assert.ok(secret, 'token secret missing')
      await page.goto(tokens)
      await wait(page, `document.body.textContent.includes('native-retry-token')`, 'created token missing from list')
      assert.equal(await page.evaluate(secret => document.documentElement.outerHTML.includes(secret), secret), false, 'token secret appeared in token list')
      assert.deepEqual(recoveryResponses.filter(response => response.status === 422 || response.status === 403), [
        { path: new URL(invitations).pathname, status: 422, policy: 'same-origin' },
        { path: new URL(tokens).pathname, status: 403, policy: 'same-origin' },
      ], `recovery responses: ${JSON.stringify(recoveryResponses)}`)
      for (const address of addresses) {
        assert.ok(!address.includes(secret), 'token secret appeared in request URL')
        assert.ok(!address.includes(invitationSecret), 'invitation secret appeared in request URL')
      }
    } finally { await context.close() }
  })
})

for (const app of ['root', 'generated']) {
  test(`SSR invitation draft recovery ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const second = run(seedBinary, [db, 'draft']).trim()
      const [context, page] = await contextPage()
      let release = () => {}
      try {
        await page.addInitScript(() => {
          for (const method of ['setItem', 'removeItem']) {
            const original = Storage.prototype[method]
            Storage.prototype[method] = function (key, ...args) {
              const result = original.call(this, key, ...args)
              if (this === sessionStorage && key.startsWith('invitation-draft:')) window.invitationDraftSettled = true
              return result
            }
          }
        })
        page.on('dialog', dialog => dialog.accept())
        const login = async email => {
          await page.goto(`${origin}/login`)
          await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
          if (app === 'root') await wait(page, `Object.keys(document.querySelector('#email')).some(key => key.startsWith('__reactProps'))`, 'sign-in form did not hydrate', 60000)
          await page.locator('#email').fill(email)
          await page.locator('#password').fill(password)
          await page.locator('form:has(#email) button[type="submit"]').click({ noWaitAfter: true })
          await wait(page, `location.pathname !== '/login'`, 'sign-in failed', 60000)
        }
        const discard = '//section[@aria-labelledby="invitation-create-title"]//form//button[@type="button" and normalize-space(.)="Discard changes"]'
        const editable = async () => {
          await page.locator('#invite-email').waitFor({ state: 'visible', timeout: 15000 })
          await wait(page, `Object.keys(document.querySelector('#invite-email')).some(key => key.startsWith('__reactProps'))`, 'invitation form did not hydrate')
        }
        const draft = async value => {
          await wait(page, `document.querySelector('#invite-email')?.value === ${JSON.stringify(value)}`, 'typed invitation email was not retained')
          await wait(page, `document.evaluate(${JSON.stringify(discard)}, document, null, 9, null).singleNodeValue !== null`, 'invitation form did not become dirty')
          await wait(page, `Array.from({length: sessionStorage.length}, (_, i) => sessionStorage.getItem(sessionStorage.key(i))).some(v => v && v.includes(${JSON.stringify(value)}))`, 'draft was not saved')
        }
        const first = `/workspaces/${workspace}/settings/invitations`
        const other = `/workspaces/${second}/settings/invitations`
        await login(owner)
        let paused
        const scriptPaused = new Promise(resolve => { paused = resolve })
        const released = new Promise(resolve => { release = resolve })
        await page.route(`${origin}/**`, async route => {
          if (route.request().resourceType() === 'script') {
            paused()
            await released
          }
          await route.continue()
        })
        await page.goto(origin + first, { waitUntil: 'commit' })
        await page.locator('#invite-email').waitFor({ state: 'visible', timeout: 15000 })
        await Promise.race([scriptPaused, new Promise((_, reject) => setTimeout(() => reject(new Error('frontend script did not pause')), 5000))])
        assert.equal(await page.evaluate(() => Object.keys(document.querySelector('#invite-email')).some(key => key.startsWith('__reactProps'))), false, 'invitation form hydrated before scripts were released')
        await page.locator('#invite-email').fill('before-hydration@example.com')
        release()
        await editable()
        await draft('before-hydration@example.com')
        await page.unroute(`${origin}/**`)
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'before-hydration@example.com'`, 'pre-hydration draft was not restored')
        await page.locator(discard).click()
        await wait(page, `document.querySelector('#invite-email')?.value === ''`, 'discard did not clear pre-hydration draft')
        await editable()
        await page.locator('#invite-email').fill('owner-draft@example.com')
        await draft('owner-draft@example.com')
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'owner-draft@example.com'`, 'draft was not restored')
        await page.goto(origin + other)
        await editable()
        await wait(page, `window.invitationDraftSettled === true`, 'another workspace draft did not settle')
        assert.equal(await page.locator('#invite-email').inputValue(), '', 'another workspace received draft')
        await context.clearCookies()
        await login('playwright-member@example.com')
        await page.goto(origin + first)
        await editable()
        await wait(page, `window.invitationDraftSettled === true`, 'another user draft did not settle')
        assert.equal(await page.locator('#invite-email').inputValue(), '', 'another authorized user received draft')
        await page.locator('#invite-email').fill('member-draft@example.com')
        await draft('member-draft@example.com')
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'member-draft@example.com'`, 'member draft was not restored')
        run(seedBinary, [db, 'role', 'member'])
        await page.reload()
        await wait(page, `document.querySelector('h1') && Object.keys(document.querySelector('h1')).some(key => key.startsWith('__reactProps'))`, 'invitation page did not hydrate after permission loss')
        assert.equal(await page.locator('#invite-email').count(), 0, 'draft form remained visible after permission loss')
        assert.equal(await page.evaluate(() => document.body.textContent.includes('member-draft@example.com')), false, 'draft exposed after permission loss')
        run(seedBinary, [db, 'role', 'admin'])
        await page.reload()
        await wait(page, `document.querySelector('#invite-email')?.value === 'member-draft@example.com'`, 'draft was lost after permission was restored')
        await page.locator(discard).click()
        await wait(page, `document.querySelector('#invite-email')?.value === ''`, 'discard did not clear the draft')
        await page.reload()
        await editable()
        await wait(page, `window.invitationDraftSettled === true`, 'discarded draft did not settle')
        assert.equal(await page.locator('#invite-email').inputValue(), '', 'discarded draft returned')
        await context.clearCookies()
        await login(owner)
        await page.goto(origin + first)
        await wait(page, `document.querySelector('#invite-email')?.value === 'owner-draft@example.com'`, 'owner draft was lost after account change')
      } finally {
        release()
        await context.close()
      }
    }, true)
  })
}

for (const app of ['root', 'generated']) {
  test(`SSR invitation proof ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app === 'generated' ? 'generated-identity' : app, false, async (origin, db) => {
      for (const managed of [false, true]) {
        for (const mode of ['no-javascript', 'before-hydration']) {
          const email = `recipient-${managed}-${mode}@example.com`
          const token = run(seedBinary, [db, 'proof', managed ? 'managed' : 'ordinary', email]).trim()
          const path = managed ? `/managed-invitations/verify/${token}` : `/invitations/${token}/verify`
          const initial = await fetch(origin + path)
          assert.equal(initial.headers.get('referrer-policy'), 'strict-origin', 'proof referrer policy')
          await initial.arrayBuffer()
          for (const originHeader of ['https://evil.example', 'null', '']) {
            const headers = { 'Content-Type': 'application/x-www-form-urlencoded' }
            if (originHeader) headers.Origin = originHeader
            const response = await fetch(origin + path, { method: 'POST', headers, body: new URLSearchParams({ password: 'cross-origin-password-123' }) })
            assert.equal(response.status, 403, `origin ${JSON.stringify(originHeader)} status`)
            await response.arrayBuffer()
          }
          const [context, page] = await contextPage()
          try {
            const addresses = [], referrers = []
            let posts = 0
            page.on('request', request => {
              addresses.push(request.url())
              const referrer = request.headers().referer
              if (referrer) referrers.push(referrer)
              if (request.resourceType() === 'document' && request.method() === 'POST') posts++
            })
            await nativeMode(context, page, mode, origin)
            await page.goto(origin + path)
            await page.locator('input[name="password"]').waitFor({ state: 'visible', timeout: 15000 })
            if (mode === 'before-hydration') assert.equal(await page.evaluate(() => Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))), false, 'form hydrated')
            await page.locator('input[name="password"]').fill('é'.repeat(600))
            await page.locator('form button[type="submit"]').click()
            await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
            await page.locator('input[name="password"]').waitFor({ state: 'visible', timeout: 15000 })
            await page.locator('input[name="password"]').fill('valid-recipient-password-123')
            await page.locator('form button[type="submit"]').click()
            await wait(page, `!document.querySelector('input[name="password"]')`, 'successful registration did not leave proof form')
            assert.ok((await context.cookies(page.url())).some(cookie => cookie.name === 'session' && cookie.value && cookie.httpOnly && !cookie.secure && cookie.sameSite === 'Lax'), 'session cookie missing')
            assert.ok(posts >= 2, `document POSTs = ${posts}`)
            for (const address of addresses) {
              let decoded = address
              try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
              for (const secret of ['é'.repeat(600), 'valid-recipient-password-123']) assert.ok(!decoded.includes(secret), 'password leaked into request URL')
            }
            for (const referrer of referrers) assert.ok(!referrer.includes(token), 'proof leaked in request referrer')
          } finally { await context.close() }
        }
      }
    })
  })
}

for (const app of ['root', 'generated']) {
  for (const mode of ['no-javascript', 'before-hydration']) {
    test(`SSR workspace settings ${app} ${mode}`, { timeout: 900_000 }, async () => {
      await appFixture(app, false, async (origin, db, smtpPort) => {
        const workspace = run(seedBinary, [db, 'workspace']).trim()
        const base = `${origin}/workspaces/${workspace}/settings/`
        const addresses = []
        const [context, page] = await contextPage()
        try {
          page.on('request', request => addresses.push(request.url()))
          await nativeMode(context, page, mode, origin)
          await signIn(page, origin)
          await page.goto(`${base}email`)
          await page.locator('#email-sender-address').waitFor({ state: 'visible', timeout: 15000 })
          assert.equal(await page.evaluate(() => !!document.querySelector('form form') || document.querySelector('#email-sender-address')?.closest('form')?.action === document.querySelector('nav[aria-label="Account navigation"] form')?.action), false, 'email and account navigation forms must be separate')
          if (mode === 'before-hydration') assert.equal(await page.evaluate(() => Object.keys(document.querySelector('form:has(#email-sender-address)')).some(key => key.startsWith('__reactProps'))), false, 'email form hydrated')
          const cookies = await context.cookies(page.url())
          const session = cookies.find(cookie => cookie.name === 'session' && cookie.httpOnly && !cookie.secure && cookie.sameSite === 'Lax')?.value
          const csrf = cookies.find(cookie => cookie.name === 'csrf' && cookie.httpOnly && !cookie.secure && cookie.sameSite === 'Lax')?.value
          assert.ok(session && csrf, 'missing session or CSRF cookie')
          for (const path of ['email', 'ownership']) {
            for (const bad of ['origin', 'csrf']) {
              const response = await fetch(`${base}${path}`, { method: 'POST', redirect: 'manual', headers: { 'Content-Type': 'application/x-www-form-urlencoded', Origin: bad === 'origin' ? 'https://attacker.example' : origin, Cookie: `session=${session}; csrf=${csrf}` }, body: new URLSearchParams({ csrf: bad === 'csrf' ? 'bad-csrf' : csrf, action: 'cancel', confirm: 'yes' }) })
              assert.equal(response.status, 403, `${path} ${bad}`)
            }
          }
          await page.locator('#email-sender-address').fill('sender@example.com')
          await page.locator('#email-host').fill('')
          await page.locator('#email-password').fill('smtp-secret-unique-987')
          await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
          await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#email-sender-address').fill('sender@example.com')
          await page.locator('#email-host').fill('127.0.0.1')
          await page.locator('#email-port').fill(String(smtpPort))
          assert.equal(await page.locator('form:has(#email-sender-address)').evaluate(form => new FormData(form).get('port')), String(smtpPort), 'SMTP port not submitted')
          await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
          await wait(page, `!!document.querySelector('[role="status"]')`, 'SMTP setup did not save', 15000)
          await page.goto(`${base}ownership`)
          await page.locator('#ownership-password').waitFor({ state: 'visible', timeout: 15000 })
          if (mode === 'before-hydration') assert.equal(await page.evaluate(() => Object.keys(document.querySelector('form:has(#ownership-password)')).some(key => key.startsWith('__reactProps'))), false, 'ownership form hydrated')
          await page.locator('#ownership-password').fill('wrong-ownership-password-unique')
          await page.locator('#confirm-ownership-propose').click()
          await page.locator('form:has(#confirm-ownership-propose) button[type="submit"]').click()
          await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#ownership-password').fill(password)
          await page.locator('#confirm-ownership-propose').click()
          await page.locator('form:has(#confirm-ownership-propose) button[type="submit"]').click()
          await page.locator('#confirm-cancel-transfer').waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#confirm-cancel-transfer').click()
          await page.locator('form:has(#confirm-cancel-transfer) button[type="submit"]').click()
          await page.locator('#ownership-password').waitFor({ state: 'visible', timeout: 15000 })
          await page.locator('#ownership-password').fill(password)
          await page.locator('#confirm-ownership-propose').click()
          await page.locator('form:has(#confirm-ownership-propose) button[type="submit"]').click()
          await page.locator('#confirm-cancel-transfer').waitFor({ state: 'visible', timeout: 15000 })
          const [targetContext, target] = await contextPage()
          try {
            target.on('request', request => addresses.push(request.url()))
            await nativeMode(targetContext, target, mode, origin)
            await signIn(target, origin, 'playwright-member@example.com')
            await target.goto(`${base}ownership`)
            await target.locator('#ownership-password').waitFor({ state: 'visible', timeout: 15000 })
            await target.locator('#ownership-password').fill('wrong-ownership-password-unique')
            await target.locator('#confirm-ownership-accept').click()
            await target.locator('form:has(#confirm-ownership-accept) button[type="submit"]').click()
            await target.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
            await target.locator('#ownership-password').fill(password)
            await target.locator('#confirm-ownership-accept').click()
            await target.locator('form:has(#confirm-ownership-accept) button[type="submit"]').click()
            await wait(target, `!location.pathname.endsWith('/settings/ownership')`, 'ownership acceptance did not finish')
            await target.goto(`${base}ownership`)
            await target.locator('#confirm-ownership-propose').waitFor({ state: 'visible', timeout: 15000 })
          } finally { await targetContext.close() }
          for (const address of addresses) {
            let decoded = address
            try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
            for (const secret of [owner, password, 'smtp-secret-unique-987', 'wrong-ownership-password-unique']) assert.ok(!address.includes(secret) && !decoded.includes(secret), 'secret appeared in browser URL')
          }
        } finally { await context.close() }
      }, true)
    })
  }
}

for (const app of ['root', 'generated']) {
  test(`SSR email provider validation ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db, smtpPort) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      const path = `${origin}/workspaces/${workspace}/settings/email`
      const [interactiveContext, interactive] = await contextPage()
      try {
        await signIn(interactive, origin)
        await interactive.goto(path)
        await wait(interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key') && !document.querySelector('#email-server-token')`, 'SMTP disclosure did not hydrate')
        await interactive.locator('#email-port').fill('65536')
        const pick = async label => {
          await interactive.locator('#email-provider').click()
          await wait(interactive, `Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === ${JSON.stringify(label)})`, `provider option did not appear: ${label}`)
          await interactive.locator(`//*[@role="option" and normalize-space(.)="${label}"]`).click()
        }
        await pick('Resend')
        await wait(interactive, `document.querySelector('#email-api-key') && !document.querySelector('#email-host') && !document.querySelector('#email-server-token')`, 'Resend disclosure did not replace SMTP')
        await interactive.locator('#email-sender-address').fill('sender@example.com')
        await interactive.locator('form:has(#email-sender-address) button[type="submit"]').click()
        await wait(interactive, `!!document.querySelector('[role="alert"]')`, 'unselected SMTP port blocked Resend submission')
        await pick('SMTP')
        await wait(interactive, `document.querySelector('#email-host') && !document.querySelector('#email-api-key')`, 'SMTP disclosure did not return')
        await wait(interactive, `document.querySelector('#email-port')?.value.replaceAll(',', '') === '65535'`, 'selected SMTP port value was lost')
        await interactive.locator('form:has(#email-port) button[type="submit"]').click()
        await wait(interactive, `!!document.querySelector('[role="alert"]') && !document.querySelector('[role="alert"]').textContent.includes('API key')`, 'invalid selected SMTP port was not rejected')
      } finally { await interactiveContext.close() }
      const [context, page] = await contextPage()
      try {
        await (await context.newCDPSession(page)).send('Emulation.setScriptExecutionDisabled', { value: true })
        await signIn(page, origin)
        await page.goto(path)
        await page.locator('#email-sender-address').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('#email-sender-address').fill('sender@example.com')
        await page.locator('#email-host').fill('127.0.0.1')
        await page.locator('#email-port').fill(String(smtpPort))
        assert.equal(await page.locator('form:has(#email-sender-address)').evaluate(form => new FormData(form).get('port')), String(smtpPort), 'SMTP port not submitted')
        await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
        await wait(page, `['1', 'true'].includes(new URLSearchParams(location.search).get('saved'))`, 'SMTP setup did not save')
        await page.goto(path)
        await page.locator('#email-sender-address').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('#email-sender-address').fill('sender@example.com')
        await page.locator('#email-port').fill('65536')
        await page.locator('#email-provider').selectOption('resend')
        await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
        await wait(page, `new URLSearchParams(location.search).get('error') === 'email-password-required'`, 'unselected SMTP port blocked Resend submission')
        await page.goto(path)
        await page.locator('#email-sender-address').waitFor({ state: 'visible', timeout: 15000 })
        await page.locator('#email-sender-address').fill('sender@example.com')
        await page.locator('#email-host').fill('smtp.example.com')
        await page.locator('#email-port').fill('65536')
        await page.locator('form:has(#email-sender-address) button[type="submit"]').click()
        await wait(page, `new URLSearchParams(location.search).get('error') === 'email-invalid'`, 'invalid selected SMTP port was not rejected')
      } finally { await context.close() }
    }, true)
  })
}

for (const app of ['root', 'generated-full']) {
  test(`SSR client custom field at narrow width ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      run(seedBinary, [db, 'client-select'])
      const [context, page] = await contextPage(390, 844)
      try {
        await signIn(page, origin)
        await page.goto(`${origin}/workspaces/${workspace}/clients`)
        await page.locator('a:visible:has-text("Select fixture")').click()
        await wait(page, `(() => { const b = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]//button', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!b && Object.keys(b).some(k => k.startsWith('__reactProps')); })()`, 'client field did not hydrate', 15000)
        await page.locator('//dt[normalize-space()="Approved"]/following-sibling::dd[1]//button[normalize-space()="Edit"]').click()
        await page.locator('form:has(input[name="fieldId"]) [role="combobox"]').click()
        await wait(page, `Array.from(document.querySelectorAll('[role="option"]')).some(o => o.textContent.trim() === 'No')`, 'No option did not appear')
        await page.locator('//*[@role="option" and normalize-space(.)="No"]').click()
        await wait(page, `document.querySelector('form:has(input[name="fieldId"]) [role="combobox"]')?.textContent.trim() === 'No'`, 'selected value did not update')
        await wait(page, `new FormData(document.querySelector('form:has(input[name="fieldId"])')).get('value') === 'false'`, 'selected value was not reflected in the form')
        await page.locator('form:has(input[name="fieldId"]) button[type="submit"]').click()
        await wait(page, `(() => { const dd = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!dd && /^No(?:\\s|Edit|$)/.test(dd.textContent.trim()) && !dd.querySelector('form'); })()`, 'field value did not save')
        await page.reload()
        await wait(page, `(() => { const dd = document.evaluate('//dt[normalize-space()="Approved"]/following-sibling::dd[1]', document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue; return !!dd && /^No(?:\\s|Edit|$)/.test(dd.textContent.trim()); })()`, 'saved field value did not persist')
      } finally { await context.close() }
    }, true)
  })
}

test('SSR generated client identity with hidden name', { timeout: 900_000 }, async () => {
  await appFixture('generated-full', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    run(seedBinary, [db, 'client-hidden'])
    const [context, page] = await contextPage(320, 800)
    try {
      await signIn(page, origin)
      await page.goto(`${origin}/workspaces/${workspace}/clients`, { timeout: 60000 })
      const trigger = '.saved-views-enhanced > button'
      await wait(page, `!!document.querySelector(${JSON.stringify(trigger)}) && Object.keys(document.querySelector(${JSON.stringify(trigger)})).some(key => key.startsWith('__reactProps'))`, 'saved filters did not hydrate', 15000)
      await page.locator(trigger).click()
      await page.locator('button[aria-controls="list-view-columns"]').click()
      const index = await page.locator('#list-view-columns li').evaluateAll(rows => rows.findIndex(row => row.textContent.includes('Display name')))
      assert.notEqual(index, -1, 'display name column missing')
      const checkbox = `#list-view-columns li:nth-child(${index + 1}) button[role="checkbox"]`
      const emailIndex = await page.locator('#list-view-columns li').evaluateAll(rows => rows.findIndex(row => row.querySelector('label')?.textContent.trim() === 'Email'))
      assert.notEqual(emailIndex, -1, 'email column missing')
      const emailCheckbox = `#list-view-columns li:nth-child(${emailIndex + 1}) button[role="checkbox"]`
      const emailField = 'table[aria-label="Clients"] th:has(a[aria-label="Sort by Email"])'
      assert.equal(await page.locator(emailField).count(), 1, 'email field missing before hiding it')
      await page.locator(checkbox).click()
      await wait(page, `document.querySelector(${JSON.stringify(checkbox)}).getAttribute('aria-checked') === 'false'`, 'display name preference did not change')
      await page.locator(emailCheckbox).click()
      await wait(page, `document.querySelector(${JSON.stringify(emailCheckbox)}).getAttribute('aria-checked') === 'false'`, 'email preference did not change')
      await page.locator(emailField).waitFor({ state: 'detached' })
      await wait(page, `document.querySelector('tbody a')?.textContent.trim() === 'Recognizable client' && document.querySelector('tbody a')?.getAttribute('href').includes('/clients/')`, 'rendering lost the client link')
      await page.reload()
      await wait(page, `!!document.querySelector(${JSON.stringify(trigger)}) && Object.keys(document.querySelector(${JSON.stringify(trigger)})).some(key => key.startsWith('__reactProps'))`, 'saved filters did not hydrate', 15000)
      await page.locator(trigger).click()
      await page.locator('button[aria-controls="list-view-columns"]').click()
      await wait(page, `document.querySelector(${JSON.stringify(checkbox)}).getAttribute('aria-checked') === 'false'`, 'display name preference was not saved')
      await wait(page, `document.querySelector(${JSON.stringify(emailCheckbox)}).getAttribute('aria-checked') === 'false'`, 'email preference was not saved')
      await page.getByRole('button', { name: 'Close', exact: true }).click()
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, 'client page overflows at 320px')
      await nativeMode(context, page, 'no-javascript', origin)
      await page.reload()
      const link = page.locator('a:visible:text-is("Recognizable client")')
      await link.waitFor({ state: 'visible' })
      assert.match(await link.getAttribute('href'), new RegExp(`^/workspaces/${workspace}/clients/[^/]+$`), 'client link points to the wrong page')
      assert.equal(await page.locator(emailField).count(), 0, 'SSR did not honor hidden email preference')
    } finally { await context.close() }
  }, true)
})

for (const app of ['root', 'generated-full']) {
  test(`SSR saved views fit narrow viewport ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      const workspace = run(seedBinary, [db, 'workspace']).trim()
      run(seedBinary, [db, 'clients'])
      const [context, page] = await contextPage(320, 800)
      let release = () => {}
      try {
        await signIn(page, origin)
        const clientURL = `${origin}/workspaces/${workspace}/clients`
        if (app === 'root') {
          let paused
          const scriptPaused = new Promise(resolve => { paused = resolve })
          const released = new Promise(resolve => { release = resolve })
          await page.route(`${origin}/**`, async route => {
            if (route.request().resourceType() === 'script') {
              paused()
              await released
            }
            await route.continue()
          })
          await page.goto(clientURL, { waitUntil: 'commit' })
          await wait(page, `(() => { const button = document.querySelector('.saved-views-enhanced > button'); return !!button && button.getClientRects().length > 0 && getComputedStyle(button).visibility !== 'hidden'; })()`, 'saved views trigger not visible', 15000)
          await Promise.race([scriptPaused, new Promise((_, reject) => setTimeout(() => reject(new Error('frontend script did not pause')), 5000))])
          assert.equal(await page.locator('.saved-views-enhanced > button').isDisabled(), true, 'saved views is available before hydration')
          release()
          await wait(page, `!document.querySelector('.saved-views-enhanced > button').disabled`, 'saved views did not become available', 15000)
          await page.unroute(`${origin}/**`)
        } else {
          await page.goto(clientURL, { timeout: 60000 })
        }
        const trigger = '.saved-views-enhanced > button'
        const panel = '#list-view-panel'
        const columns = 'button[aria-controls="list-view-columns"]'
        const rows = '#list-view-columns li'
        await page.locator(trigger).waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector(${JSON.stringify(trigger)}).getAttribute('aria-label') === 'Saved filters'`, 'saved views trigger not ready')
        await page.locator(trigger).evaluate(node => node.scrollIntoView({ block: 'center' }))
        if (app === 'root') await wait(page, `!document.querySelector(${JSON.stringify(trigger)}).disabled`, 'saved views did not become available', 15000)
        else await wait(page, `Object.keys(document.querySelector(${JSON.stringify(trigger)})).some(key => key.startsWith('__reactProps'))`, 'saved views did not hydrate', 15000)
        await page.locator(trigger).click()
        await page.locator(panel).waitFor({ state: 'visible', timeout: 15000 })
        assert.ok(await page.locator(panel).evaluate(node => { const r = node.getBoundingClientRect(); return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight }), 'saved views panel extends outside the 320px viewport')
        await page.locator(columns).click()
        await page.locator(rows).first().waitFor({ state: 'visible', timeout: 15000 })
        const index = await page.locator(rows).evaluateAll(nodes => nodes.findIndex(row => row.querySelector('[role="checkbox"]')?.getAttribute('aria-checked') === 'true'))
        assert.notEqual(index, -1, 'no columns initially visible')
        const checkbox = `${rows}:nth-child(${index + 1}) [role="checkbox"]`
        assert.ok(await page.locator(checkbox).evaluate(input => { input.scrollIntoView({ block: 'nearest' }); const r = input.getBoundingClientRect(); const hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2); return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight && (hit === input || input.contains(hit)) }), 'column checkbox is outside the viewport or obscured')
        await page.locator(checkbox).click()
        await wait(page, `document.querySelector(${JSON.stringify(checkbox)}).getAttribute('aria-checked') === 'false'`, 'column visibility did not change')
        await page.reload()
        await page.locator(trigger).waitFor({ state: 'visible', timeout: 15000 })
        if (app === 'root') await wait(page, `!document.querySelector(${JSON.stringify(trigger)}).disabled`, 'saved views did not become available', 15000)
        else await wait(page, `Object.keys(document.querySelector(${JSON.stringify(trigger)})).some(key => key.startsWith('__reactProps'))`, 'saved views did not hydrate', 15000)
        await page.locator(trigger).click()
        await page.locator(panel).waitFor({ state: 'visible', timeout: 15000 })
        await page.locator(columns).click()
        await page.locator(checkbox).waitFor({ state: 'visible', timeout: 15000 })
        await wait(page, `document.querySelector(${JSON.stringify(checkbox)}).getAttribute('aria-checked') === 'false'`, 'column visibility did not persist')
        await page.getByRole('button', { name: 'Close', exact: true }).click()
        assert.equal(await page.locator(panel).count(), 0, 'close button did not dismiss saved views')
        assert.equal(await page.locator(trigger).evaluate(node => document.activeElement === node), true, 'close button did not restore focus')
      } finally {
        release()
        await context.close()
      }
    }, true)
  })
}

test('SSR saved views above sticky header', { timeout: 900_000 }, async () => {
  await appFixture('root', false, async (origin, db) => {
    const workspace = run(seedBinary, [db, 'workspace']).trim()
    run(seedBinary, [db, 'clients'])
    const [context, page] = await contextPage(1280, 800)
    try {
      await signIn(page, origin)
      const path = `/workspaces/${workspace}/clients`
      const params = new URLSearchParams({ sort: 'displayName', order: 'asc', filter: '["displayName:contains:Page"]' })
      await page.goto(`${origin}${path}?${params}`, { timeout: 45000 })
      const trigger = 'button[aria-label="Saved filters"]'
      await wait(page, `!!document.querySelector('button[aria-label="Saved filters"]')`, 'saved views trigger missing', 15000)
      await wait(page, `!document.querySelector('button[aria-label="Saved filters"]').disabled`, 'saved views did not become available', 15000)
      await page.locator(trigger).click()
      await page.locator('#list-view-panel input[name="view_name"]').waitFor({ state: 'visible', timeout: 15000 })
      for (const name of ['First view', 'Filtered view']) {
        await page.locator('#list-view-panel input[name="view_name"]').fill(name)
        await page.locator('#list-view-panel form:has(input[name="view_name"]) button[type="submit"]').click()
        await wait(page, `Array.from(document.querySelectorAll('#list-view-panel button')).some(b => b.textContent.includes(${JSON.stringify(name)}))`, 'view was not saved')
      }
      await page.goto(`${origin}${path}?all=1&sort=email&order=desc`)
      await wait(page, `!!document.querySelector('button[aria-label="Saved filters"]')`, 'saved views trigger missing', 15000)
      await wait(page, `!document.querySelector('button[aria-label="Saved filters"]').disabled`, 'saved views did not become available', 15000)
      await page.locator(trigger).click()
      await wait(page, `Array.from(document.querySelectorAll('#list-view-panel button')).some(b => b.textContent.trim() === 'Filtered view')`, 'saved view not shown')
      const point = await page.evaluate(() => { const button = Array.from(document.querySelectorAll('#list-view-panel button')).find(b => b.textContent.trim() === 'Filtered view'); button.scrollIntoView({ block: 'nearest' }); const r = button.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 } })
      assert.ok(await page.evaluate(({ x, y }) => { const el = document.elementFromPoint(x, y); return !!el?.closest('button') && el.closest('button').textContent.trim() === 'Filtered view' }, point), 'saved view button is obscured')
      await page.mouse.click(point.x, point.y)
      await wait(page, `(() => { const p = new URLSearchParams(location.search); return p.get('sort') === 'email' && p.get('order') === 'desc' && p.get('filter') === '["displayName:contains:Page"]'; })()`, 'saved filter was not restored with current sort')
      await wait(page, `document.body.textContent.includes('Page one') && !document.body.textContent.includes('Other')`, 'saved filter did not restore matching results')
    } finally { await context.close() }
  }, true)
})

for (const app of ['root', 'generated']) {
  test(`SSR sign-in ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async origin => {
      for (const mode of ['no-javascript', 'before-hydration']) {
        const [context, page] = await contextPage()
        try {
          const requests = []
          let posts = 0
          page.on('request', request => {
            requests.push(request.url())
            if (request.resourceType() === 'document' && request.method() === 'POST') posts++
          })
          const session = await context.newCDPSession(page)
          if (mode === 'no-javascript') {
            await session.send('Emulation.setScriptExecutionDisabled', { value: true })
          } else {
            await session.send('Network.enable')
            await session.send('Network.setCacheDisabled', { cacheDisabled: true })
            await session.send('Network.setBlockedURLs', { urlPatterns: [`${origin}/@vite/*`, `${origin}/@react-refresh`, `${origin}/src/*`, `${origin}/node_modules/*`].map(urlPattern => ({ urlPattern, block: true })) })
          }
          await page.goto(`${origin}/login`)
          await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
          if (mode === 'before-hydration') assert.equal(await page.evaluate(() => Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))), false, 'sign-in form hydrated before submission')
          await page.locator('#email').fill(owner)
          await page.locator('#password').fill('incorrect-password-unique-123')
          await page.locator('form button[type="submit"]').click()
          await page.locator('[role="alert"]').first().waitFor({ state: 'visible', timeout: 15000 })
          assert.match(await page.locator('[role="alert"]').textContent(), /invalid/)
          await page.locator('#email').fill(owner)
          await page.locator('#password').fill(password)
          await page.locator('form button[type="submit"]').click()
          await wait(page, `location.pathname !== '/login' && !document.querySelector('form input[type="password"]')`, 'valid sign-in did not leave the sign-in page')
          assert.ok((await context.cookies()).some(cookie => cookie.name === 'session' && cookie.value && cookie.httpOnly && !cookie.secure && cookie.sameSite === 'Lax'), 'successful sign-in did not set an HttpOnly SameSite=Lax session cookie')
          await page.goto(`${origin}/account`)
          await wait(page, `location.pathname.startsWith('/account') && document.body.textContent.includes('Profile and preferences')`, 'session did not open the protected account page')
          assert.ok(posts >= 2, `saw ${posts} document POSTs, want invalid and valid native submissions`)
          for (const address of requests) {
            let decoded = address
            try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
            for (const secret of [owner, password, 'incorrect-password-unique-123']) assert.ok(!address.includes(secret) && !decoded.includes(secret), 'credential appeared in a browser request URL')
          }
        } finally { await context.close() }
      }
    })
  })

  test(`SSR password reset ${app}`, { timeout: 900_000 }, async () => {
    await appFixture(app, false, async (origin, db) => {
      for (const mode of ['no-javascript', 'before-hydration']) {
        const token = `reset-fixture-${mode}`
        run(seedBinary, [db, 'reset', mode, token])
        const [context, page] = await contextPage()
        try {
          const requests = []
          page.on('request', request => requests.push(request.url()))
          const session = await context.newCDPSession(page)
          if (mode === 'no-javascript') {
            await session.send('Emulation.setScriptExecutionDisabled', { value: true })
          } else {
            await session.send('Network.enable')
            await session.send('Network.setCacheDisabled', { cacheDisabled: true })
            await session.send('Network.setBlockedURLs', { urlPatterns: [`${origin}/@vite/*`, `${origin}/@react-refresh`, `${origin}/src/*`, `${origin}/node_modules/*`].map(urlPattern => ({ urlPattern, block: true })) })
          }
          await page.goto(`${origin}/password-reset/${token}?state=`)
          await page.locator('#password').waitFor({ state: 'visible', timeout: 15000 })
          const assertUnhydrated = async () => {
            if (mode === 'before-hydration') assert.equal(await page.evaluate(() => Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))), false, 'reset form hydrated before submission')
          }
          const enter = async (selector, value) => {
            const field = page.locator(selector)
            await field.focus()
            await field.selectText()
            await page.keyboard.type(value)
            assert.equal(await field.inputValue(), value, `entry into ${selector} did not hold entered value`)
          }
          await assertUnhydrated()
          await enter('#password', 'reset-password-fixture-123')
          await enter('#password-confirmation', 'reset-mismatch-fixture-456')
          await page.locator('form button[type="submit"]').click()
          await wait(page, `document.body.textContent.includes('The passwords do not match.')`, 'reset mismatch did not show recovery')
          await assertUnhydrated()
          await enter('#password', 'reset-password-fixture-123')
          await enter('#password-confirmation', 'reset-password-fixture-123')
          assert.equal(await page.locator('#password').inputValue(), 'reset-password-fixture-123')
          assert.equal(await page.locator('#password-confirmation').inputValue(), 'reset-password-fixture-123')
          await assertUnhydrated()
          await page.locator('form button[type="submit"]').click()
          await wait(page, `location.pathname === '/login'`, 'valid reset did not return to sign-in')
          await page.waitForLoadState('load', { timeout: 60000 })
          await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
          await wait(page, `document.activeElement === document.querySelector('#email')`, 'sign-in email did not receive autofocus', 30000)
          await enter('#email', owner)
          await enter('#password', 'reset-password-fixture-123')
          assert.equal(await page.locator('#email').inputValue(), owner)
          assert.equal(await page.locator('#password').inputValue(), 'reset-password-fixture-123')
          await page.locator('form button[type="submit"]').click()
          await wait(page, `location.pathname !== '/login'`, 'new password did not sign in')
          for (const address of requests) {
            let decoded = address
            try { decoded = decodeURIComponent(address.replaceAll('+', ' ')) } catch {}
            for (const secret of ['reset-password-fixture-123', 'reset-mismatch-fixture-456']) assert.ok(!address.includes(secret) && !decoded.includes(secret), 'password appeared in a request URL')
          }
        } finally { await context.close() }
      }
    })
  })

  for (const mode of ['interactive', 'no-javascript']) {
    test(`SSR setup ${app} ${mode}`, { timeout: 900_000 }, async () => {
      await appFixture(app, true, async origin => {
        const [context, page] = await contextPage()
        try {
          if (mode === 'no-javascript') await (await context.newCDPSession(page)).send('Emulation.setScriptExecutionDisabled', { value: true })
          await page.goto(`${origin}/setup`)
          await page.locator('#setup-token').waitFor({ state: 'visible', timeout: 15000 })
          if (mode === 'interactive') {
            await wait(page, `document.querySelector('form').noValidate === true`, 'setup form did not hydrate', 120000)
            await wait(page, `document.querySelector('#workspace-name').closest('fieldset').hidden`, 'workspace step was not hidden', 15000)
            await page.locator('form button[type="submit"]').click()
            await wait(page, `document.querySelector('#setup-token').getAttribute('aria-invalid') === 'true'`, 'empty account advanced')
          }
          await page.locator('#setup-token').fill('setup-test-token')
          await page.locator('#email').fill('owner@example.com')
          await page.locator('#password').fill('short')
          await page.locator('#password-confirmation').fill('short')
          if (mode === 'interactive') {
            await page.locator('form button[type="submit"]').click()
            await wait(page, `document.querySelector('#password').getAttribute('aria-invalid') === 'true' && document.querySelector('#workspace-name').closest('fieldset').hidden`, 'short password advanced')
            await page.locator('#password').fill('éééééé')
            await page.locator('#password-confirmation').fill('different-password')
            await page.locator('form button[type="submit"]').click()
            await wait(page, `document.querySelector('#password-confirmation').getAttribute('aria-invalid') === 'true'`, 'mismatched passwords advanced')
            await page.locator('#password-confirmation').fill('éééééé')
            await page.locator('#password-confirmation').focus()
            await page.keyboard.press('Enter')
            await wait(page, `!document.querySelector('#workspace-name').closest('fieldset').hidden && document.activeElement.tagName === 'LEGEND'`, 'Enter did not advance and focus workspace')
            await page.locator('//button[@type="button" and normalize-space()="Back"]').click()
            await wait(page, `!document.querySelector('#email').closest('fieldset').hidden && document.querySelector('#email').value === 'owner@example.com'`, 'Back lost account values')
            await page.locator('form button[type="submit"]').click()
            await page.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
            await page.locator('#workspace-name').fill('Test workspace')
            await page.evaluate(() => { const el = document.querySelector('#email'); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, ''); el.dispatchEvent(new Event('input', { bubbles: true })) })
            await page.locator('form button[type="submit"]').click()
            await wait(page, `!document.querySelector('#email').closest('fieldset').hidden && document.querySelector('#email').getAttribute('aria-invalid') === 'true'`, 'submit did not return to invalid account')
            await page.locator('#email').fill('owner@example.com')
            await page.locator('form button[type="submit"]').click()
            await page.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
          } else {
            await page.locator('#workspace-name').waitFor({ state: 'visible', timeout: 15000 })
            await page.locator('#workspace-name').fill('Test workspace')
            await page.locator('form button[type="submit"]').click()
            await wait(page, `location.pathname === '/setup' && new URLSearchParams(location.search).has('error')`, 'server accepted short password')
            await page.locator('#setup-token').fill('setup-test-token')
            await page.locator('#email').fill('owner@example.com')
            await page.locator('#password').fill('éééééé')
            await page.locator('#password-confirmation').fill('éééééé')
          }
          await page.locator('#workspace-name').fill('Test workspace')
          await page.locator('form button[type="submit"]').click()
          await wait(page, `location.pathname !== '/setup'`, 'setup did not complete', 15000)
        } finally { await context.close() }
      })
    })
  }
}

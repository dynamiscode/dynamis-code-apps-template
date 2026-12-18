import { spawn, execFileSync } from 'node:child_process'
import { mkdtemp, realpath, rm, readFile, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'

export const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
export const owner = 'playwright@example.com'
export const password = 'playwright-password-123'
export const credential = 'browser-fixture-service-secret'
export const member = 'playwright-member@example.com'
let temp, serverBinary, seedBinary, smtpBinary
export const state = { browser: undefined }

export function run(command, args, cwd = root) {
  return execFileSync(command, args, { cwd, stdio: 'pipe', encoding: 'utf8' })
}

export async function port() {
  const server = createServer()
  await new Promise((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  const number = server.address().port
  await new Promise((resolve, reject) => server.close(error => error ? reject(error) : resolve()))
  return number
}

export async function start(command, args, options, ready, processes) {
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

export async function stop(processes) {
  await Promise.all(processes.map(child => new Promise(resolve => {
    if (!child.pid || child.exitCode !== null || child.signalCode !== null) return resolve()
    child.once('exit', resolve)
    child.kill('SIGKILL')
  })))
}

export function capabilitiesFor(app, workspaceFixture, options) {
  if (options.capabilities) return options.capabilities
  if (app === 'generated-identity') return 'Core,Identity'
  if (app === 'generated-finance') return 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,Finance'
  if (app === 'generated-full') return 'Core,Identity,Agent,Clients,Catalog,Transactions,Files'
  if (workspaceFixture && app === 'generated') return 'Core,Identity'
  return 'Core,Identity,Agent,Clients,Files'
}

export async function appFixture(app, setup, action, workspaceFixture = false, options = {}) {
  const dir = await mkdtemp(join(temp, 'app-'))
  const processes = []
  try {
    let appDir = root
    let binary = serverBinary
    if (app !== 'root') {
      appDir = join(dir, 'app')
      run('go', ['run', './cmd/scaffold', '-output', appDir, '-name', 'Browser fixture', '-module', 'example.com/browser/fixture', '-repository', 'https://example.com/browser/fixture', '-security-url', 'https://example.com/security', '-maintainer', '@browser', '-source', 'https://example.com/template', '-version', '0.1.0', '-commit', 'a'.repeat(40), '-capabilities', capabilitiesFor(app, workspaceFixture, options)])
      const viteConfig = join(appDir, 'frontend', 'vite.config.ts')
      try {
        const config = await readFile(viteConfig, 'utf8')
        await writeFile(viteConfig, config.replace('export default defineConfig({', 'export default defineConfig({\n  server: { watch: null },'), 'utf8')
      } catch {}
      binary = join(dir, 'server')
      run('go', ['build', '-o', binary, './cmd/server'], appDir)
      run('npm', ['ci', '--no-audit', '--no-fund'], join(appDir, 'frontend'))
    }
    let smtpPort, caFile
    let replacements
    if (workspaceFixture || typeof options.overlay === 'function') {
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
        await writeFile(rootsFile, 'package main\nimport ("crypto/x509"; "os")\nfunc init() { pem, err := os.ReadFile(os.Getenv("BROWSER_TEST_CA")); if err != nil { panic(err) }; roots := x509.NewCertPool(); if !roots.AppendCertsFromPEM(pem) { panic("invalid test CA") }; x509.SetFallbackRoots(roots) }\n')
        replacements = { [join(appDir, 'cmd/server/browserfixture_roots.go')]: rootsFile }
      }
      if (typeof options.overlay === 'function') {
        replacements = { ...replacements, ...options.overlay(appDir) }
      }
    }
    if (replacements && Object.keys(replacements).length > 0) {
      const overlayFile = join(dir, 'overlay.json')
      await writeFile(overlayFile, JSON.stringify({ Replace: replacements }))
      binary = join(dir, 'server')
      run('go', ['build', '-overlay', overlayFile, '-o', binary, './cmd/server'], appDir)
    }
    const frontendPort = await port()
    const backendPort = await port()
    const origin = `http://127.0.0.1:${frontendPort}`
    let backend = `http://127.0.0.1:${backendPort}`
    const common = { ...process.env, PRIVATE_UI_SERVICE_CREDENTIAL: credential, GO_UI_SERVICE_TOKEN: credential }
    const backendEnv = { ...Object.fromEntries(['PATH', 'HOME', 'TMPDIR', 'GOCACHE', 'GOMODCACHE', 'GOPATH', 'GOROOT'].filter(key => process.env[key]).map(key => [key, process.env[key]])), PRIVATE_UI_SERVICE_CREDENTIAL: credential, GO_UI_SERVICE_TOKEN: credential }
    await start(binary, [], { cwd: appDir, env: { ...backendEnv, DATABASE_DRIVER: 'sqlite', SQLITE_PATH: join(dir, 'app.db'), STORAGE_DRIVER: 'local', STORAGE_LOCAL_PATH: join(dir, 'files'), HTTP_ADDRESS: `127.0.0.1:${backendPort}`, HTTP_SECURE: 'false', HTTP_REQUESTS_PER_MINUTE: '10000', HTTP_AUTH_REQUESTS_PER_MINUTE: '1000', MULTI_WORKSPACE_ENABLED: 'true', APP_PUBLIC_URL: origin, BOOTSTRAP_SETUP_TOKEN: setup ? 'setup-test-token' : '', BOOTSTRAP_ADMIN_EMAIL: setup ? '' : owner, BOOTSTRAP_ADMIN_PASSWORD: setup ? '' : password, BOOTSTRAP_ADMIN_WORKSPACE: setup ? '' : 'Browser fixture', ...(workspaceFixture ? { BROWSER_TEST_CA: caFile, GODEBUG: 'x509usefallbackroots=1', ENCRYPTION_KEY: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=' } : {}), ...(options.env || {}) } }, `${backend}/health/ready`, processes)
    if (workspaceFixture) run(seedBinary, [join(dir, 'app.db'), 'member'])
    if (typeof options.wrapBackend === 'function') backend = options.wrapBackend(backend)
    await start(join(appDir, 'frontend/node_modules/.bin/vite'), ['--host', '127.0.0.1', '--port', String(frontendPort), '--strictPort', '--bypass-lock'], { cwd: join(appDir, 'frontend'), env: { ...common, PRIVATE_UI_API_URL: backend, GO_UI_API_URL: backend, PUBLIC_ORIGIN: origin } }, `${origin}/${setup ? 'setup' : 'login'}`, processes)
    await action(origin, join(dir, 'app.db'), smtpPort)
  } finally {
    await stop(processes)
    await rm(dir, { recursive: true, force: true })
  }
}

export async function contextPage(width = 1280, height = 900) {
  const context = await state.browser.newContext({ viewport: { width, height }, reducedMotion: 'reduce' })
  context.setDefaultTimeout(5000)
  context.setDefaultNavigationTimeout(15000)
  return [context, await context.newPage()]
}

export async function wait(page, expression, message, timeout = 5000) {
  try { await page.waitForFunction(expression, null, { timeout }) } catch (error) {
    throw new Error(`${message}: ${error.message}\npage: ${page.url()}\ntext: ${(await page.locator('body').innerText().catch(() => '')).slice(0, 600)}`)
  }
}

export async function signIn(page, origin, email = owner) {
  await page.goto(`${origin}/login`)
  await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
  await page.locator('#email').fill(email)
  await page.locator('#password').fill(password)
  await page.locator('form:has(#email) button[type="submit"]').click({ noWaitAfter: true })
  await wait(page, `location.pathname !== '/login'`, 'sign-in failed', 60000)
}

export async function nativeMode(context, page, mode, origin) {
  const session = await context.newCDPSession(page)
  if (mode === 'no-javascript') {
    await session.send('Emulation.setScriptExecutionDisabled', { value: true })
  } else {
    await session.send('Network.enable')
    await session.send('Network.setCacheDisabled', { cacheDisabled: true })
    await session.send('Network.setBlockedURLs', { urlPatterns: [`${origin}/@vite/*`, `${origin}/@react-refresh`, `${origin}/src/*`, `${origin}/node_modules/*`].map(urlPattern => ({ urlPattern, block: true })) })
  }
}

export async function setupHarness() {
  temp = await realpath(await mkdtemp(join(tmpdir(), 'ssr-js-')))
  serverBinary = join(temp, 'server')
  run('go', ['build', '-o', serverBinary, './cmd/server'])
  seedBinary = join(temp, 'seed')
  run('go', ['build', '-o', seedBinary, './internal/ssrtest/fixture'])
  smtpBinary = join(temp, 'smtp')
  run('go', ['build', '-o', smtpBinary, './internal/ssrtest/smtp'])
  state.browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {})
}

export async function teardownHarness() {
  await state.browser?.close()
  state.browser = undefined
  if (temp) await rm(temp, { recursive: true, force: true })
}

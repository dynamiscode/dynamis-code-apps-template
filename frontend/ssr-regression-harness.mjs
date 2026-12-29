import { waitForSignIn } from './browser-smoke.mjs'
import assert from 'node:assert/strict'
import { spawn, execFileSync } from 'node:child_process'
import { mkdtemp, realpath, rm, readFile, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'
import { acquireBrowserLock } from '../scripts/browser-lock.mjs'

export const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
export const owner = 'playwright@example.com'
export const password = 'playwright-password-123'
export const credential = 'browser-fixture-service-secret'
export const member = 'playwright-member@example.com'
let temp, serverBinary, smtpBinary, releaseBrowserLock, rootViteCache
let fixtureActive = false
export let seedBinary
export const state = { browser: undefined }
const diagnosed = new WeakSet()
const generatedApps = new Map()
const rootBinaries = new Map()
const frontendServers = new Map()

export function run(command, args, cwd = root) {
  return execFileSync(command, args, { cwd, stdio: 'pipe', encoding: 'utf8' })
}

export async function reservePort() {
  const server = createServer()
  await new Promise((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  return server
}

export async function port() {
  const server = await reservePort()
  const number = server.address().port
  await server[Symbol.asyncDispose]()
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
      if (response.ok) return child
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

export function capabilitiesFor(app, workspaceFixture, options, setup = false) {
  if (options.capabilities) return options.capabilities
  if (setup) return 'Core,Identity'
  if (app === 'generated-identity') return 'Core,Identity'
  if (app === 'generated-finance') return 'Core,Identity,Agent,Clients,Catalog,Transactions,Files,Finance'
  if (app === 'generated-full') return 'Core,Identity,Agent,Clients,Catalog,Transactions,Files'
  if (workspaceFixture && app === 'generated') return 'Core,Identity'
  return 'Core,Identity,Agent,Clients,Files'
}

async function measure(timings, phase, work) {
  const started = performance.now()
  try {
    return await work()
  } finally {
    timings[phase] = Math.round(performance.now() - started)
  }
}

function reuse(cache, key, create) {
  let pending = cache.get(key)
  if (!pending) {
    pending = create().catch(error => {
      cache.delete(key)
      throw error
    })
    cache.set(key, pending)
  }
  return pending
}

async function prepareGenerated(capabilities, timings) {
  const dir = await mkdtemp(join(temp, 'generated-'))
  const source = join(dir, 'app')
  try {
    await measure(timings, 'scaffold', () => run('go', ['run', './cmd/scaffold', '-output', source, '-name', 'Browser fixture', '-module', 'example.com/browser/fixture', '-repository', 'https://example.com/browser/fixture', '-security-url', 'https://example.com/security', '-maintainer', '@browser', '-source', 'https://example.com/template', '-version', '0.1.0', '-commit', 'a'.repeat(40), '-capabilities', capabilities]))
    const frontend = join(source, 'frontend')
    const viteConfig = join(frontend, 'vite.config.ts')
    const config = await readFile(viteConfig, 'utf8').catch(error => {
      throw new Error(`fixture vite config unreadable: ${viteConfig}: ${error.message}`)
    })
    const defineMarker = 'export default defineConfig({'
    if (!config.includes(defineMarker)) throw new Error(`fixture vite config missing ${JSON.stringify(defineMarker)}: ${viteConfig}`)
    if (/\bwatch\s*:/.test(config)) throw new Error(`fixture vite config already defines watch: ${viteConfig}`)
    const serverCount = (config.match(/\bserver\s*:/g) || []).length
    if (serverCount > 1) throw new Error(`fixture vite config defines server more than once: ${viteConfig}`)
    const patched = serverCount === 1
      ? (/\bserver\s*:\s*\{/.test(config) ? config.replace(/\bserver\s*:\s*\{/, match => `${match}\n    watch: null,`) : '')
      : config.replace(defineMarker, `${defineMarker}\n  server: { watch: null },`)
    if (!patched || patched === config || !patched.includes('watch: null')) throw new Error(`fixture vite config watch mitigation was not applied: ${viteConfig}`)
    await writeFile(viteConfig, patched, 'utf8')
    await measure(timings, 'install', () => run('npm', ['ci', '--no-audit', '--no-fund'], frontend))
    // Direct Vite startup bypasses the generated app's dev script.
    run('npm', ['run', '--silent', 'settings:generate'], frontend)
    return { dir, source, binaries: new Map() }
  } catch (error) {
    await rm(dir, { recursive: true, force: true })
    throw error
  }
}

async function buildFixtureServer(appDir, binary, replacements, overlayFile) {
  const args = ['build']
  if (Object.keys(replacements).length > 0) {
    await writeFile(overlayFile, JSON.stringify({ Replace: replacements }))
    args.push('-overlay', overlayFile)
  }
  run('go', [...args, '-o', binary, './cmd/server'], appDir)
  return binary
}

 async function prepareRootViteCache() {
  const cache = await mkdtemp(join(root, 'frontend/node_modules/.vite-ssr-'))
  try {
    await writeFile(join(cache, 'vite.config.mjs'), `import config from '../../vite.config.ts'\nexport default { ...config, cacheDir: ${JSON.stringify(cache)} }\n`)
    return cache
  } catch (error) {
    await rm(cache, { recursive: true, force: true })
    throw error
  }
 }

async function stopFrontend(entry) {
  await stop([entry.process])
}

async function liveFrontend(key) {
  if (!key) return undefined
  const pending = frontendServers.get(key)
  if (!pending) return undefined
  try {
    const entry = await pending
    if (entry.process.exitCode === null && entry.process.signalCode === null) return entry
    await stopFrontend(entry)
  } catch {}
  frontendServers.delete(key)
  return undefined
}

export async function appFixture(app, setup, action, workspaceFixture = false, options = {}) {
  const capabilities = app === 'root' ? undefined : capabilitiesFor(app, workspaceFixture, options, setup)
  const processes = []
  const timings = {}
  let dir, overlayViteCache, frontendEntry, frontendKey, pendingFrontend, origin
  // A Vite process can replace committed optimizer output when it discovers new dependencies.
  assert(!fixtureActive, 'SSR fixtures must run serially')
  const existingContexts = new Set(state.browser.contexts())
  fixtureActive = true
  try {
    dir = await mkdtemp(join(temp, 'app-'))
    const sourceOverlay = typeof options.overlay === 'function'
    const shared = capabilities === undefined
      ? undefined
      : await reuse(generatedApps, capabilities, () => prepareGenerated(capabilities, timings))
    const appDir = !shared ? root : sourceOverlay ? join(dir, 'app') : join(shared.dir, 'fixture')
    if (shared && (sourceOverlay || !shared.fixtureCopied)) {
      // Keep one real Vite root per capability set, but copy overlays from the untouched scaffold.
      const flags = process.platform === 'darwin' ? ['-cRP'] : ['-RP']
      if (process.platform === 'linux') flags.push('--reflink=auto')
      await measure(timings, 'copy', () => run('cp', [...flags, shared.source, appDir]))
      if (!sourceOverlay) shared.fixtureCopied = true
    }

    const caFile = workspaceFixture ? join(dir, 'ca.pem') : undefined
    const smtpPort = workspaceFixture ? await measure(timings, 'smtp', async () => {
      const smtpPort = await port()
      const smtp = spawn(smtpBinary, [`127.0.0.1:${smtpPort}`, caFile], { stdio: ['ignore', 'pipe', 'pipe'] })
      processes.push(smtp)
      await new Promise((resolve, reject) => {
        let output = ''
        smtp.stdout.on('data', chunk => { output += chunk; if (output.includes('ready')) resolve() })
        smtp.stderr.on('data', chunk => { output += chunk })
        smtp.once('error', reject)
        smtp.once('exit', code => reject(new Error(`SMTP fixture exited ${code}: ${output}`)))
      })
      return smtpPort
    }) : undefined
    const replacements = workspaceFixture
      ? { [join(appDir, 'cmd/server/browserfixture_roots.go')]: join(temp, 'roots.go') }
      : {}
    if (sourceOverlay) Object.assign(replacements, await measure(timings, 'overlay', () => options.overlay(appDir)))
    const build = binary => measure(timings, 'build', () => buildFixtureServer(appDir, binary, replacements, join(dir, 'overlay.json')))
    let binary = serverBinary
    if (shared && !sourceOverlay) {
      binary = await reuse(shared.binaries, workspaceFixture, () => build(join(shared.dir, workspaceFixture ? 'server-smtp' : 'server')))
    } else if (!shared && workspaceFixture && !sourceOverlay) {
      binary = await reuse(rootBinaries, 'smtp', () => build(join(temp, 'server-smtp')))
    } else if (shared || Object.keys(replacements).length > 0) {
      binary = await build(join(dir, 'server'))
    }
    const frontendDir = join(appDir, 'frontend')
    const frontendEnv = options.frontendEnv || {}
    frontendKey = sourceOverlay || typeof options.wrapBackend === 'function'
      ? undefined
      : JSON.stringify([appDir, Object.entries(frontendEnv).sort()])
    const common = { ...process.env, PRIVATE_UI_SERVICE_CREDENTIAL: credential, GO_UI_SERVICE_TOKEN: credential, PUBLIC_LIMIT_HMAC_SECRET: 'browser-public-limit-secret' }
    frontendEntry = await liveFrontend(frontendKey)
    let backendPort
    if (frontendEntry) {
      origin = frontendEntry.origin
      backendPort = frontendEntry.backendPort
      timings.frontendReady = 0
    } else {
      const frontendPort = await port()
      backendPort = await port()
      origin = `http://127.0.0.1:${frontendPort}`
      const viteArgs = ['--host', '127.0.0.1', '--port', String(frontendPort), '--strictPort', '--bypass-lock']
      if (!shared) {
        // Use a private cache within Vite's normal filesystem boundary, not the checkout's dev cache.
        const viteCache = sourceOverlay
          ? overlayViteCache = await prepareRootViteCache()
          : rootViteCache ??= await prepareRootViteCache()
        viteArgs.push('--config', join(viteCache, 'vite.config.mjs'))
      }
      pendingFrontend = { origin, backendPort, backendUrl: `http://127.0.0.1:${backendPort}`, viteArgs, frontendEnv, common, frontendDir, setup }
    }
    let backend = `http://127.0.0.1:${backendPort}`
    const backendEnv = { ...Object.fromEntries(['PATH', 'HOME', 'TMPDIR', 'GOCACHE', 'GOMODCACHE', 'GOPATH', 'GOROOT'].filter(key => process.env[key]).map(key => [key, process.env[key]])), PRIVATE_UI_SERVICE_CREDENTIAL: credential, GO_UI_SERVICE_TOKEN: credential }
    await measure(timings, 'backendReady', () => start(binary, [], { cwd: appDir, env: { ...backendEnv, DATABASE_DRIVER: 'sqlite', SQLITE_PATH: join(dir, 'app.db'), STORAGE_DRIVER: 'local', STORAGE_LOCAL_PATH: join(dir, 'files'), HTTP_ADDRESS: `127.0.0.1:${backendPort}`, HTTP_SECURE: 'false', HTTP_REQUESTS_PER_MINUTE: '10000', HTTP_AUTH_REQUESTS_PER_MINUTE: '1000', MULTI_WORKSPACE_ENABLED: 'true', APP_PUBLIC_URL: origin, BOOTSTRAP_SETUP_TOKEN: setup ? 'setup-test-token' : '', BOOTSTRAP_ADMIN_EMAIL: setup ? '' : owner, BOOTSTRAP_ADMIN_PASSWORD: setup ? '' : password, BOOTSTRAP_ADMIN_WORKSPACE: setup ? '' : 'Browser fixture', ...(workspaceFixture ? { BROWSER_TEST_CA: caFile, GODEBUG: 'x509usefallbackroots=1', ENCRYPTION_KEY: 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=' } : {}), ...(options.env || {}) } }, `${backend}/health/ready`, processes))
    if (workspaceFixture) await measure(timings, 'seed', () => run(seedBinary, [join(dir, 'app.db'), 'member']))
    if (typeof options.wrapBackend === 'function') backend = options.wrapBackend(backend)
    if (pendingFrontend) {
      const frontendProcesses = []
      const apiUrl = typeof options.wrapBackend === 'function' ? backend : pendingFrontend.backendUrl
      try {
        await measure(timings, 'frontendReady', () => start(join(pendingFrontend.frontendDir, 'node_modules/.bin/vite'), pendingFrontend.viteArgs, { cwd: pendingFrontend.frontendDir, env: { ...pendingFrontend.common, PRIVATE_UI_API_URL: apiUrl, GO_UI_API_URL: apiUrl, PUBLIC_ORIGIN: pendingFrontend.origin, ...pendingFrontend.frontendEnv } }, `${pendingFrontend.origin}/${pendingFrontend.setup ? 'setup' : 'login'}`, frontendProcesses))
      } catch (error) {
        await stop(frontendProcesses)
        throw error
      }
      frontendEntry = { origin: pendingFrontend.origin, backendPort: pendingFrontend.backendPort, process: frontendProcesses[0] }
      if (frontendKey) frontendServers.set(frontendKey, Promise.resolve(frontendEntry))
    }
    await measure(timings, 'journey', () => action(origin, join(dir, 'app.db'), smtpPort))
  } finally {
    // Dispose in reverse order even if the journey or an earlier cleanup failed.
    await using cleanup = new AsyncDisposableStack()
    cleanup.defer(() => { fixtureActive = false })
    if (dir) cleanup.defer(() => rm(dir, { recursive: true, force: true }))
    if (overlayViteCache) cleanup.defer(() => rm(overlayViteCache, { recursive: true, force: true }))
    if (!frontendKey && frontendEntry) cleanup.defer(() => stopFrontend(frontendEntry))
    cleanup.defer(() => stop(processes))
    for (const context of state.browser.contexts()) {
      if (!existingContexts.has(context)) cleanup.defer(() => context.close())
    }
    console.log('SSR fixture phases (ms)', JSON.stringify({ app, capabilities, workspaceFixture, ...timings }))
  }
}

export async function contextPage(width = 1280, height = 900) {
  const context = await state.browser.newContext({ viewport: { width, height }, reducedMotion: 'reduce' })
  context.setDefaultTimeout(5000)
  context.setDefaultNavigationTimeout(15000)
  const page = await context.newPage()
  await page.bringToFront()
  return [context, page]
}

export async function openPage(width = 1280, height = 900) {
  const [context, page] = await contextPage(width, height)
  context.setDefaultTimeout(15000)
  context.setDefaultNavigationTimeout(60000)
  return [context, page]
}

export async function pageSummary(page) {
  const url = page.url()
  try {
    const summary = await page.evaluate(() => ({
      readyState: document.readyState,
      pendingResources: performance.getEntriesByType('resource').filter(entry => entry.responseEnd === 0).map(entry => entry.name).slice(0, 20),
      stylesheets: [...document.styleSheets].map(sheet => sheet.href).filter(Boolean),
      links: [...document.querySelectorAll('a[href]')].map(link => link.getAttribute('href')).slice(0, 20),
      scripts: [...document.scripts].map(script => script.src || '[inline]'),
      body: (document.body?.innerText ?? '').slice(0, 600),
    }))
    return `url: ${url}\nsummary: ${JSON.stringify(summary)}`
  } catch (error) {
    return `url: ${url}\nsummary unavailable: ${error.message}`
  }
}

export async function action(page, message, run) {
  try {
    return await run()
  } catch (error) {
    if (error && typeof error === 'object' && diagnosed.has(error)) throw error
    const wrapped = new Error(`${message}: ${error?.message ?? error}\n${await pageSummary(page)}`)
    diagnosed.add(wrapped)
    throw wrapped
  }
}

export async function wait(page, expression, message, timeout = 5000) {
  const [predicate, arg] = Array.isArray(expression) ? expression : [expression, null]
  return action(page, message, () => page.waitForFunction(predicate, arg, { timeout }))
}

export async function waitVisible(page, target, message = 'element not visible', timeout = 15000) {
  const locator = typeof target === 'string' ? page.locator(target) : target
  return action(page, message, () => locator.waitFor({ state: 'visible', timeout }))
}

export async function waitHydrated(page) {
  await page.waitForFunction(() => {
    const elements = [...document.querySelectorAll('main, form, button, input, select')]
    if (elements.length === 0) return true
    return elements.every((element) => Object.keys(element).some((key) => key.startsWith('__reactFiber') || key.startsWith('__reactProps')))
  }, null, { timeout: 30000 }).catch(() => {})
}

export async function go(page, url, options = {}) {
  return action(page, `navigate to ${url}`, async () => {
    const response = await page.goto(url, { timeout: 60000, ...options })
    await waitHydrated(page)
    return response
  })
}

export async function complete(page, message, timeout = 60000) {
  return action(page, message, async () => {
    await page.waitForLoadState('load', { timeout })
    assert.equal(await page.evaluate(() => document.readyState), 'complete')
  })
}

export async function assertNoOverflow(page, message) {
  return action(page, message, async () => {
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false)
  })
}

export async function signIn(page, origin, email = owner) {
  return action(page, `sign in ${email}`, async () => {
    await page.goto(`${origin}/login`)
    await page.locator('#email').waitFor({ state: 'visible', timeout: 15000 })
    await waitForSignIn(page, 60000)
    await page.locator('#email').fill(email)
    await page.locator('#password').fill(password)
    await page.locator('form:has(#email) button[type="submit"]').click({ noWaitAfter: true })
    await wait(page, `location.pathname !== '/login'`, 'sign-in failed', 60000)
  })
}


export async function setupHarness() {
  releaseBrowserLock = acquireBrowserLock('browser-regression')
  const timings = {}
  try {
    temp = await realpath(await mkdtemp(join(tmpdir(), 'ssr-js-')))
    serverBinary = join(temp, 'server')
    await measure(timings, 'rootBuild', () => run('go', ['build', '-o', serverBinary, './cmd/server']))
    seedBinary = join(temp, 'seed')
    await measure(timings, 'seedBuild', () => run('go', ['build', '-o', seedBinary, './internal/ssrtest/fixture']))
    smtpBinary = join(temp, 'smtp')
    await measure(timings, 'smtpBuild', () => run('go', ['build', '-o', smtpBinary, './internal/ssrtest/smtp']))
    await writeFile(join(temp, 'roots.go'), 'package main\nimport ("crypto/x509"; "os")\nfunc init() { pem, err := os.ReadFile(os.Getenv("BROWSER_TEST_CA")); if err != nil { panic(err) }; roots := x509.NewCertPool(); if !roots.AppendCertsFromPEM(pem) { panic("invalid test CA") }; x509.SetFallbackRoots(roots) }\n')
    state.browser = await measure(timings, 'chromium', () => chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {}))
  } catch (error) {
    await teardownHarness()
    throw error
  } finally {
    console.log('SSR shard setup phases (ms)', JSON.stringify(timings))
  }
}

export async function teardownHarness() {
  try {
    await state.browser?.close()
  } finally {
    state.browser = undefined
    generatedApps.clear()
    rootBinaries.clear()
    const servers = [...frontendServers.values()]
    frontendServers.clear()
    await Promise.all(servers.map(async (pending) => {
      try {
        await stopFrontend(await pending)
      } catch {}
    }))
    try {
      await Promise.all([temp, rootViteCache].filter(Boolean).map(dir => rm(dir, { recursive: true, force: true })))
    } finally {
      temp = rootViteCache = undefined
      releaseBrowserLock?.()
      releaseBrowserLock = undefined
    }
  }
}

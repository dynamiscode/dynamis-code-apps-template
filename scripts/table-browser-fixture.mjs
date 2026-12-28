#!/usr/bin/env node
// Run `node scripts/table-browser-fixture.mjs`, then stop it with Ctrl-C.
import { spawn, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { acquireBrowserLock, browserStackStatus } from './browser-lock.mjs'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
if (process.argv.includes('--status')) {
  console.log(JSON.stringify(browserStackStatus()))
  process.exit(0)
}
const frontendPort = await freePort()
let releaseBrowserLock
try {
  releaseBrowserLock = acquireBrowserLock('table-browser-fixture', { worktree: root, port: frontendPort })
} catch (error) {
  console.error(error.message)
  process.exit(1)
}
const credential = randomBytes(32).toString('hex')
const work = mkdtempSync(path.join(os.tmpdir(), 'table-browser-'))
const baseEnv = Object.fromEntries(['PATH', 'HOME', 'TMPDIR', 'GOCACHE', 'GOMODCACHE', 'GOPATH', 'GOROOT'].filter(key => process.env[key]).map(key => [key, process.env[key]]))
const db = path.join(work, 'app.db')
const storage = path.join(work, 'files')
let children = []
let stopping = false

function cleanup(code) {
  if (stopping) return
  stopping = true
  for (const { child } of children) child.kill('SIGTERM')
  Promise.all(children.map(({ child, closed }) => {
    const timer = setTimeout(() => child.kill('SIGKILL'), 3000)
    timer.unref()
    return closed.finally(() => clearTimeout(timer))
  })).then(() => { releaseBrowserLock?.(); rmSync(work, { recursive: true, force: true }); process.exit(code) })
}
process.on('SIGINT', () => cleanup(0))
process.on('SIGTERM', () => cleanup(0))
process.on('uncaughtException', error => { console.error(error.message); cleanup(1) })
process.on('unhandledRejection', error => { console.error(error.message); cleanup(1) })

function run(command, args, env = {}) {
  const result = spawnSync(command, args, { cwd: root, env: { ...baseEnv, ...env }, encoding: 'utf8' })
  if (result.status !== 0) throw new Error(`${command} failed: ${result.stderr || result.error?.message}`)
  return result.stdout
}
function start(command, args, options) {
  const child = spawn(command, args, options)
  const closed = new Promise(resolve => child.once('close', resolve))
  children.push({ child, closed })
  child.on('error', error => { console.error(error.message); cleanup(1) })
  child.on('exit', () => { if (!stopping) { console.error('Fixture service exited unexpectedly'); cleanup(1) } })
  return child
}
async function freePort() {
  const server = net.createServer()
  await new Promise((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  const port = server.address().port
  await new Promise(resolve => server.close(resolve))
  return port
}
async function ready(url) {
  const deadline = Date.now() + 30000
  while (Date.now() < deadline && !stopping) {
    const ok = await new Promise(resolve => {
      const req = http.get(url, res => { res.resume(); resolve(res.statusCode === 200) })
      req.on('error', () => resolve(false))
      req.setTimeout(Math.max(1, deadline - Date.now()), () => req.destroy())
    })
    if (ok) return
    await new Promise(resolve => setTimeout(resolve, 100))
  }
  throw new Error(`Timed out waiting for ${url}`)
}

const backendPort = await freePort()
const backend = `http://127.0.0.1:${backendPort}`
const origin = `http://127.0.0.1:${frontendPort}`
const binary = path.join(work, 'server')
run('go', ['build', '-o', binary, './cmd/server'])
const fixture = JSON.parse(run('go', ['run', './scripts/table-browser-fixture.go'], { MONEY_FIXTURE: process.argv.includes('--money') ? '1' : '0', SQLITE_PATH: db, STORAGE_LOCAL_PATH: storage }))
start(binary, [], { cwd: root, env: { ...baseEnv, DATABASE_DRIVER: 'sqlite', SQLITE_PATH: db, STORAGE_DRIVER: 'local', STORAGE_LOCAL_PATH: storage, HTTP_ADDRESS: `127.0.0.1:${backendPort}`, HTTP_SECURE: 'false', HTTP_REQUESTS_PER_MINUTE: '10000', HTTP_AUTH_REQUESTS_PER_MINUTE: '1000', MULTI_WORKSPACE_ENABLED: 'true', APP_PUBLIC_URL: origin, PRIVATE_UI_SERVICE_CREDENTIAL: credential }, stdio: ['ignore', 'ignore', 'inherit'] })
await ready(`${backend}/health/ready`)
const viteConfig = path.join(work, 'vite.config.mjs')
writeFileSync(viteConfig, `import config from ${JSON.stringify(pathToFileURL(path.join(root, 'frontend/vite.config.ts')).href)}\nexport default { ...config, cacheDir: ${JSON.stringify(path.join(work, 'vite-cache'))} }\n`)
start(path.join(root, 'frontend/node_modules/.bin/vite'), ['--host', '127.0.0.1', '--port', String(frontendPort), '--strictPort', '--bypass-lock', '--config', viteConfig], { cwd: path.join(root, 'frontend'), env: { ...baseEnv, PRIVATE_UI_API_URL: backend, PRIVATE_UI_SERVICE_CREDENTIAL: credential, PUBLIC_ORIGIN: origin, PUBLIC_LIMIT_HMAC_SECRET: 'table-fixture-public-limit-secret' }, stdio: ['ignore', 'ignore', 'inherit'] })
await ready(`${origin}/login`)
if (process.send) process.send({ origin, backend, credential, workspaceId: fixture.workspaceId })
console.log(`Origin: ${origin}\nWorkspace: ${fixture.workspaceId}\nOwner: owner@table.invalid\nRestricted member: member@table.invalid\nSynthetic password for both: table-fixture-password\nChoose English or Spanish in the application. Stop with Ctrl-C; data is removed.`)

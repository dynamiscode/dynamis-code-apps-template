#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"
work=$(mktemp -d "${TMPDIR:-/tmp}/dynamis-starter-webmcp.XXXXXX")
cleanup() { rm -rf "$work"; }
trap cleanup EXIT INT TERM
DATABASE_DRIVER=sqlite
DATABASE_URL=
SQLITE_PATH="$work/bootstrap.db"
export DATABASE_DRIVER DATABASE_URL SQLITE_PATH

go build -o "$work/" ./cmd/webmcpfixture
for variant in minimal full; do
  echo "$variant: generating starter"
  case "$variant" in
    minimal) capabilities=Core,Identity ;;
    full) capabilities=Core,Identity,Agent,Files,Clients,Catalog,Transactions ;;
  esac
  go run ./cmd/scaffold \
    -output "$work/$variant" -name Ledger -module example.com/acme/ledger \
    -repository https://github.com/acme/ledger \
    -security-url https://github.com/acme/ledger/security/advisories/new \
    -maintainer @acme/platform \
    -source https://github.com/dynamiscode/dynamis-code-apps-template \
    -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567 \
    -capabilities "$capabilities"
  (cd "$work/$variant" && go build -o "$work/$variant-server" ./cmd/server)
  (cd "$work/$variant/frontend" && npm ci --no-audit --no-fund)
  cp frontend/browser-smoke.mjs frontend/webmcp-smoke.mjs frontend/webmcp-smoke-check.mjs "$work/$variant/frontend/"
done

test ! -e "$work/minimal/internal/realtime/clients.go"
test ! -e "$work/minimal/frontend/src/routes/workspaces/\$workspaceId/clients_.events.ts"
test -e "$work/full/internal/realtime/clients.go"
test -e "$work/full/frontend/src/routes/workspaces/\$workspaceId/clients_.events.ts"

exec node - "$work" <<'NODE'
const { spawn, execFile } = require('node:child_process')
const fs = require('node:fs')
const http = require('node:http')
const net = require('node:net')
const path = require('node:path')
const { promisify } = require('node:util')
const execute = promisify(execFile)
const work = process.argv[2]
const credential = 'webmcp-smoke-service-credential'
let current = [], stopped = false

async function stopChildren() {
  const children = current
  current = []
  await Promise.all(children.map((child) => new Promise((resolve) => {
    if (!child.pid || child.exitCode !== null || child.signalCode !== null) return resolve()
    child.once('exit', resolve)
    child.kill('SIGTERM')
    setTimeout(() => child.kill('SIGKILL'), 5000).unref()
  })))
}
async function terminate(signal) {
  if (stopped) return
  stopped = true
  await stopChildren()
  fs.rmSync(work, { recursive: true, force: true })
  process.exit(signal === 'SIGINT' ? 130 : 143)
}
process.on('SIGINT', () => { void terminate('SIGINT') })
process.on('SIGTERM', () => { void terminate('SIGTERM') })

function availablePort() {
  return new Promise((resolve, reject) => {
    const listener = net.createServer()
    listener.once('error', reject)
    listener.listen(0, '127.0.0.1', () => {
      const port = listener.address().port
      listener.close((error) => error ? reject(error) : resolve(port))
    })
  })
}
function start(command, args, options, log) {
  const child = spawn(command, args, { ...options, stdio: ['ignore', 'pipe', 'pipe'] })
  current.push(child)
  child.stdout.on('data', (chunk) => log.push(String(chunk)))
  child.stderr.on('data', (chunk) => log.push(String(chunk)))
  child.once('error', (error) => { child.startError = error })
  return child
}
function request(url, headers = {}) {
  return new Promise((resolve, reject) => {
    const req = http.get(url, { headers, timeout: 2000 }, (response) => {
      response.resume()
      resolve(response)
    })
    req.on('timeout', () => req.destroy(new Error('request timeout')))
    req.on('error', reject)
  })
}
async function ready(url, child) {
  const deadline = Date.now() + 90000
  while (Date.now() < deadline) {
    if (child.startError) throw child.startError
    if (child.exitCode !== null || child.signalCode !== null) throw new Error(`${url}: process exited before readiness`)
    try {
      const response = await request(url)
      if (response.statusCode === 200) return response
    } catch {}
    await new Promise((resolve) => setTimeout(resolve, 150))
  }
  throw new Error(`${url}: readiness timed out`)
}
async function runVariant(variant) {
  const app = path.join(work, variant)
  const db = path.join(work, `${variant}.db`)
  const frontendPort = await availablePort()
  const backendPort = await availablePort()
  const origin = `http://127.0.0.1:${frontendPort}`
  const backend = `http://127.0.0.1:${backendPort}`
  const log = []
  try {
    process.stdout.write(`${variant}: starting generated starter WebMCP smoke\n`)
    const server = start(path.join(work, `${variant}-server`), [], {
      cwd: app,
      env: { ...process.env, SQLITE_PATH: db, HTTP_ADDRESS: `127.0.0.1:${backendPort}`, HTTP_SECURE: 'false',
        APP_PUBLIC_URL: origin, GO_UI_SERVICE_TOKEN: credential, MULTI_WORKSPACE_ENABLED: 'true',
        BOOTSTRAP_ADMIN_EMAIL: 'webmcp@example.com', BOOTSTRAP_ADMIN_PASSWORD: 'webmcp-password-123',
        BOOTSTRAP_ADMIN_WORKSPACE: 'WebMCP' },
    }, log)
    await ready(`${backend}/health/ready`, server)
    const { stdout } = await execute(path.join(work, 'webmcpfixture'), [], { env: { ...process.env, SQLITE_PATH: db }, timeout: 30000 })
    const fixture = JSON.parse(stdout)
    const stream = await request(`${backend}/_internal/ui/v1/workspaces/${fixture.workspaceId}/clients/events`, { Authorization: `Bearer ${credential}` })
    const expected = variant === 'full' ? 401 : 404
    if (stream.statusCode !== expected) throw new Error(`${variant}: optional client stream returned ${stream.statusCode}, expected ${expected}`)
    const frontend = start(path.join(app, 'frontend/node_modules/.bin/vite'), ['--host', '127.0.0.1', '--port', String(frontendPort), '--strictPort'], {
      cwd: path.join(app, 'frontend'),
      env: { ...process.env, GO_UI_API_URL: backend, GO_UI_SERVICE_TOKEN: credential, PUBLIC_ORIGIN: origin, PUBLIC_LIMIT_HMAC_SECRET: 'starter-webmcp-public-limit-secret' },
    }, log)
    const response = await ready(`${origin}/login`, frontend)
    if (response.headers['permissions-policy'] !== 'tools=(self)' || response.headers['origin-agent-cluster'] !== '?1') throw new Error(`${variant}: missing SSR security headers`)
    await execute(process.execPath, [path.join(app, 'frontend', 'webmcp-smoke.mjs')], {
      env: { ...process.env, WEBMCP_BASE_URL: origin, WEBMCP_EMAIL: 'webmcp@example.com', WEBMCP_PASSWORD: 'webmcp-password-123',
        WEBMCP_WORKSPACE_ID: String(fixture.workspaceId), WEBMCP_REQUIRE_NATIVE: '1' },
      timeout: 180000,
    }).then(({ stdout, stderr }) => { process.stdout.write(stdout); process.stderr.write(stderr) })
    process.stdout.write(`${variant}: generated starter WebMCP passed\n`)
  } catch (error) {
    process.stderr.write(log.join(''))
    throw error
  } finally {
    await stopChildren()
  }
}
;(async () => {
  try {
    for (const variant of ['minimal', 'full']) await runVariant(variant)
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  } finally {
    await stopChildren()
    fs.rmSync(work, { recursive: true, force: true })
  }
})()
NODE

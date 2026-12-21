#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"
work="$(mktemp -d "${TMPDIR:-/tmp}/dynamis-code-webmcp.XXXXXX")"
port="${WEBMCP_PORT:-0}"
cleanup() { rm -rf "$work"; }
trap cleanup EXIT INT TERM

bin="${BROWSER_SMOKE_BIN_DIR:-$work/bin}"
if [ -z "${BROWSER_SMOKE_BIN_DIR:-}" ]; then
  mkdir -p "$bin"
  go build -o "$bin/" ./cmd/server ./cmd/bootstrap-admin ./cmd/webmcpfixture
fi
BOOTSTRAP_ADMIN_PASSWORD=webmcp-password-123 DATABASE_DRIVER=sqlite SQLITE_PATH="$work/app.db" \
  "$bin/bootstrap-admin" -email webmcp@example.com -workspace WebMCP >/dev/null
SQLITE_PATH="$work/app.db" "$bin/webmcpfixture" >"$work/fixture.json"
exec node - "$bin" "$work" "$port" "$root" <<'NODE'
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const http = require('node:http')
const net = require('node:net')
const path = require('node:path')

const [bin, work, port, root] = process.argv.slice(2)
const credential = 'webmcp-smoke-service-credential'
let server, frontend, browser, request, timer, retryTimer, log = '', stopping = false

function finish(code) {
  if (stopping) return
  stopping = true
  clearTimeout(timer)
  clearTimeout(retryTimer)
  request?.destroy()
  if (code !== 0 && log) process.stderr.write(log)
  const children = [browser, frontend, server].filter((child) => child?.pid && child.exitCode === null && child.signalCode === null)
  if (children.length === 0) return clean()
  let remaining = children.length
  for (const child of children) {
    child.once('exit', () => { if (--remaining === 0) clean() })
    child.kill('SIGTERM')
    setTimeout(() => child.kill('SIGKILL'), 5000).unref()
  }
  function clean() { fs.rmSync(work, { recursive: true, force: true }); process.exit(code) }
}
process.on('SIGINT', () => finish(130))
process.on('SIGTERM', () => finish(143))
function track(child) {
  child.stdout?.on('data', (chunk) => { log += chunk })
  child.stderr?.on('data', (chunk) => { log += chunk })
  child.on('error', (error) => { process.stderr.write(`${error.message}\n`); finish(1) })
  child.on('exit', () => { if (!stopping) finish(1) })
}
function retry(url, accept, done) {
  if (stopping) return
  request = http.get(url, (response) => {
    response.resume()
    if (accept(response)) return done(response)
    retryTimer = setTimeout(() => retry(url, accept, done), 100)
  })
  request.on('error', () => { if (!stopping) retryTimer = setTimeout(() => retry(url, accept, done), 100) })
}
timer = setTimeout(() => { process.stderr.write('Timed out waiting for WebMCP services\n'); finish(1) }, 60000)
const reservation = net.createServer()
reservation.on('error', (error) => { process.stderr.write(`${error.message}\n`); finish(1) })
reservation.listen(0, '127.0.0.1', () => {
  const frontendPort = reservation.address().port
  const origin = `http://127.0.0.1:${frontendPort}`
  reservation.close(() => {
    server = spawn(path.join(bin, 'server'), [], {
      env: { ...process.env, MULTI_WORKSPACE_ENABLED: 'true', HTTP_SECURE: 'false', DATABASE_DRIVER: 'sqlite',
        SQLITE_PATH: path.join(work, 'app.db'), HTTP_ADDRESS: `127.0.0.1:${port}`, APP_PUBLIC_URL: origin,
        PRIVATE_UI_SERVICE_CREDENTIAL: credential },
      stdio: ['ignore', 'pipe', 'pipe'],
    })
    track(server)
    let output = '', address
    const listening = (chunk) => {
      output += chunk
      if (address) return
      const match = output.match(/HTTP server listening address=127\.0\.0\.1:(\d+)\s/)
      if (!match || (port !== '0' && Number(port) !== Number(match[1]))) return
      address = match[1]
      retry(`http://127.0.0.1:${address}/health/ready`, (response) => response.statusCode === 200, () => {
        const command = process.env.WEBMCP_FRONTEND_BIN || path.join(root, 'frontend', 'node_modules', '.bin', 'vite')
        const args = process.env.WEBMCP_FRONTEND_BIN ? [] : ['--host', '127.0.0.1', '--port', String(frontendPort), '--strictPort']
        frontend = spawn(command, args, {
          cwd: path.join(root, 'frontend'),
          env: { ...process.env, WEBMCP_FRONTEND_PORT: String(frontendPort), PRIVATE_UI_API_URL: `http://127.0.0.1:${address}`,
            PRIVATE_UI_SERVICE_CREDENTIAL: credential, PUBLIC_ORIGIN: origin, PUBLIC_LIMIT_HMAC_SECRET: 'webmcp-public-limit-secret' },
          stdio: ['ignore', 'pipe', 'pipe'],
        })
        track(frontend)
        retry(`${origin}/login`, (response) => response.statusCode === 200, (response) => {
          if (response.headers['permissions-policy'] !== 'tools=(self)' || response.headers['origin-agent-cluster'] !== '?1') {
            process.stderr.write('Frontend security headers missing\n'); return finish(1)
          }
          clearTimeout(timer)
          const browserCommand = process.env.WEBMCP_BROWSER_BIN || process.execPath
          const browserArgs = process.env.WEBMCP_BROWSER_BIN ? [] : [path.join(root, 'frontend', 'webmcp-smoke.mjs')]
          browser = spawn(browserCommand, browserArgs, {
            env: { ...process.env, WEBMCP_BASE_URL: origin, WEBMCP_EMAIL: 'webmcp@example.com', WEBMCP_PASSWORD: 'webmcp-password-123',
              WEBMCP_WORKSPACE_ID: String(JSON.parse(fs.readFileSync(path.join(work, 'fixture.json'), 'utf8')).workspaceId) },
            stdio: 'inherit',
          })
          browser.on('error', (error) => { process.stderr.write(`${error.message}\n`); finish(1) })
          browser.on('exit', (code, signal) => finish(signal ? 1 : code))
        })
      })
    }
    server.stdout.on('data', listening)
    server.stderr.on('data', listening)
  })
})
NODE

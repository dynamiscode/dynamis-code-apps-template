#!/bin/sh
set -eu

work="$(mktemp -d /tmp/dynamis-code-webmcp.XXXXXX)"
port="${WEBMCP_PORT:-0}"

cleanup() {
  rm -rf "$work"
}
trap cleanup EXIT INT TERM

bin="${BROWSER_SMOKE_BIN_DIR:-$work/bin}"
if [ -z "${BROWSER_SMOKE_BIN_DIR:-}" ]; then
  mkdir -p "$bin"
  go build -o "$bin/" ./cmd/server ./cmd/bootstrap-admin ./cmd/browsersmoke
fi
BOOTSTRAP_ADMIN_PASSWORD=webmcp-password-123 DATABASE_DRIVER=sqlite SQLITE_PATH="$work/app.db" \
  "$bin/bootstrap-admin" -email webmcp@example.com -workspace WebMCP >/dev/null
# The server reports the address after it owns the listener, including an OS-assigned port.
exec node - "$bin" "$work" "$port" <<'NODE'
const { spawn } = require("node:child_process");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");

const [bin, work, port] = process.argv.slice(2);
const server = spawn(path.join(bin, "server"), [], {
  env: { ...process.env, MULTI_WORKSPACE_ENABLED: "true", HTTP_SECURE: "false",
    DATABASE_DRIVER: "sqlite", SQLITE_PATH: path.join(work, "app.db"),
    HTTP_ADDRESS: `127.0.0.1:${port}` },
  stdio: ["ignore", "pipe", "pipe"],
});
let log = "";
let browser;
let stopping = false;
let timer;
let request;
let address;

function finish(code) {
  if (stopping) return;
  stopping = true;
  clearTimeout(timer);
  if (request) request.destroy();
  if (browser) browser.kill();
  if (code !== 0 && log) process.stderr.write(log);
  const clean = () => {
    fs.rmSync(work, { recursive: true, force: true });
    process.exit(code);
  };
  if (!server.pid || server.exitCode !== null || server.signalCode !== null) return clean();
  server.once("exit", clean);
  server.kill("SIGTERM");
  setTimeout(() => server.kill("SIGKILL"), 5000).unref();
}

process.on("SIGINT", () => finish(130));
process.on("SIGTERM", () => finish(143));
server.on("error", (error) => {
  process.stderr.write(`${error.message}\n`);
  finish(1);
});
server.on("exit", () => {
  if (!stopping) finish(1);
});

function ready() {
  request = http.get(`http://127.0.0.1:${address}/health/ready`, (response) => {
    response.resume();
    if (response.statusCode !== 200) return retry();
    clearTimeout(timer);
    browser = spawn(path.join(bin, "browsersmoke"), ["-mode", "webmcp"], {
      env: { ...process.env, WEBMCP_BASE_URL: `http://127.0.0.1:${address}`,
        WEBMCP_EMAIL: "webmcp@example.com", WEBMCP_PASSWORD: "webmcp-password-123" },
      stdio: "inherit",
    });
    browser.on("error", (error) => {
      process.stderr.write(`${error.message}\n`);
      finish(1);
    });
    browser.on("exit", (code, signal) => finish(signal ? 1 : code));
  });
  request.on("error", retry);
}

function retry() {
  if (!stopping) setTimeout(ready, 100);
}

function output(chunk) {
  log += chunk;
  if (address) return;
  const match = log.match(/HTTP server listening address=127\.0\.0\.1:(\d+)\s/);
  if (match && (port === "0" || Number(port) === Number(match[1]))) {
    address = match[1];
    ready();
  }
}
server.stdout.on("data", output);
server.stderr.on("data", output);
timer = setTimeout(() => {
  process.stderr.write("Timed out waiting for WebMCP server readiness\n");
  finish(1);
}, 30000);
NODE

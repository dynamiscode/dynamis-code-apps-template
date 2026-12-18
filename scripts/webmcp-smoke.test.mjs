import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import http from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./webmcp-smoke.sh", import.meta.url));

test("isolates concurrent servers and rejects an occupied explicit port", async (t) => {
  const dir = mkdtempSync(join(tmpdir(), "webmcp-test-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const bin = join(dir, "bin");
  mkdirSync(bin);
  const executable = (name, source) => {
    const file = join(bin, name);
    writeFileSync(file, source);
    chmodSync(file, 0o755);
  };
  executable("bootstrap-admin", "#!/bin/sh\nexit 0\n");
  executable("webmcpfixture", "#!/bin/sh\necho '{\"workspaceId\":1}'\n");
  executable("frontend", `#!/usr/bin/env node
const http = require('node:http');
require('node:fs').appendFileSync(process.env.FRONTEND_RECORD, process.pid + '\\n');
const server = http.createServer((req, res) => {
  res.setHeader('Permissions-Policy', 'tools=(self)');
  res.setHeader('Origin-Agent-Cluster', '?1');
  res.end('owned');
});
server.listen(Number(process.env.WEBMCP_FRONTEND_PORT), '127.0.0.1');
`);
  executable("server", `#!/usr/bin/env node
const http = require('node:http');
const fs = require('node:fs');
const [host, port] = process.env.HTTP_ADDRESS.split(':');
fs.appendFileSync(process.env.RECORD, JSON.stringify({pid: process.pid, work: require('node:path').dirname(process.env.SQLITE_PATH)}) + '\\n');
const server = http.createServer((req, res) => res.end('owned'));
server.on('error', err => { console.error(err.message); process.exit(1); });
server.listen(Number(port), host, () => {
  console.error('INFO HTTP server listening address=127.0.0.1:' + server.address().port);
});
`);
  executable("browsersmoke", `#!/usr/bin/env node
if (process.env.FAIL_BROWSER) { console.error('browser failed'); process.exit(7); }
require('node:http').get(process.env.WEBMCP_BASE_URL + '/health/ready', response => {
  let body = '';
  response.on('data', chunk => body += chunk);
  response.on('end', () => { if (body !== 'owned') process.exit(1); console.log(process.env.WEBMCP_BASE_URL); });
}).on('error', () => process.exit(1));
`);
  const record = join(dir, "record");
  const frontendRecord = join(dir, "frontend-record");
  const run = (extra = {}) => new Promise((resolve, reject) => {
    const child = spawn("sh", [script], { env: { ...process.env, BROWSER_SMOKE_BIN_DIR: bin, WEBMCP_FRONTEND_BIN: join(bin, "frontend"), WEBMCP_BROWSER_BIN: join(bin, "browsersmoke"), RECORD: record, FRONTEND_RECORD: frontendRecord, WEBMCP_PORT: "", ...extra } });
    let stdout = "", stderr = "";
    child.stdout.on("data", chunk => stdout += chunk);
    child.stderr.on("data", chunk => stderr += chunk);
    child.on("error", reject);
    child.on("close", code => resolve({ code, stdout, stderr }));
  });

  const results = await Promise.all([run(), run()]);
  for (const result of results) assert.equal(result.code, 0, result.stderr);
  assert.notEqual(results[0].stdout, results[1].stdout);
  const records = readFileSync(record, "utf8").trim().split("\n").map(JSON.parse);
  assert.equal(records.length, 2);
  for (const item of records) {
    assert.equal(existsSync(item.work), false);
    assert.throws(() => process.kill(item.pid, 0), { code: "ESRCH" });
  }
  const frontendPIDs = readFileSync(frontendRecord, "utf8").trim().split("\n").map(Number);
  assert.equal(frontendPIDs.length, 2);
  for (const pid of frontendPIDs) assert.throws(() => process.kill(pid, 0), { code: "ESRCH" });

  const browserFailure = await run({ FAIL_BROWSER: "1" });
  assert.equal(browserFailure.code, 7);
  assert.match(browserFailure.stderr, /browser failed/);
  const browserFailureServer = JSON.parse(readFileSync(record, "utf8").trim().split("\n").at(-1));
  assert.equal(existsSync(browserFailureServer.work), false);
  assert.throws(() => process.kill(browserFailureServer.pid, 0), { code: "ESRCH" });
  const browserFailureFrontend = Number(readFileSync(frontendRecord, "utf8").trim().split("\n").at(-1));
  assert.throws(() => process.kill(browserFailureFrontend, 0), { code: "ESRCH" });

  const foreign = http.createServer((req, res) => res.end("foreign"));
  await new Promise(resolve => foreign.listen(0, "127.0.0.1", resolve));
  t.after(() => foreign.close());
  const result = await run({ WEBMCP_PORT: String(foreign.address().port) });
  assert.notEqual(result.code, 0);
  assert.match(result.stderr, /EADDRINUSE|address already in use/i);
  const failed = JSON.parse(readFileSync(record, "utf8").trim().split("\n").at(-1));
  assert.equal(existsSync(failed.work), false);
  assert.throws(() => process.kill(failed.pid, 0), { code: "ESRCH" });
  assert.equal(result.stdout, "");
  assert.equal(foreign.listening, true);
});

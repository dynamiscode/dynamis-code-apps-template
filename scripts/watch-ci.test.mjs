import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./watch-ci.mjs", import.meta.url));
const head = "a".repeat(40);
const run = (id, workflow, conclusion, extra = {}) => ({ id, workflow_id: workflow, run_attempt: 1, name: `Workflow ${workflow}`, head_sha: head, status: "completed", conclusion, ...extra });

function fixture(t) {
  const dir = mkdtempSync(path.join(tmpdir(), "watch-ci-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const gh = path.join(dir, "gh");
  writeFileSync(gh, `#!/usr/bin/env node\nconst fs = require('node:fs');\nconst args = process.argv.slice(2);\nif (JSON.stringify(args) !== JSON.stringify(['api', '--paginate', '--slurp', 'repos/acme/app/actions/runs?head_sha=${head}&per_page=100'])) process.exit(3);\nif (process.env.FAIL_GH) process.exit(1);\nprocess.stdout.write(fs.readFileSync(process.env.RESPONSE));\n`, { mode: 0o755 });
  return (pages, options = {}) => {
    const response = path.join(dir, "response.json");
    writeFileSync(response, typeof pages === "string" ? pages : JSON.stringify(pages));
    return spawnSync(process.execPath, [script, "acme/app", head, ...(options.watch ? ["--watch"] : [])], { encoding: "utf8", timeout: 5000, env: { ...process.env, GH_PATH: gh, RESPONSE: response, FAIL_GH: options.fail ? "1" : "" } });
  };
}

test("reports latest run and attempt per workflow and exact HEAD across pages", (t) => {
  const invoke = fixture(t);
  const result = invoke([
    { workflow_runs: [run(10, 1, "failure"), run(20, 2, "failure"), run(100, 1, "failure", { head_sha: "b".repeat(40) })] },
    { workflow_runs: [run(11, 1, "success"), run(20, 2, "success", { run_attempt: 2 }), run(30, 3, "skipped")] },
  ], { watch: true });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /success: Workflow 1 \(run 11, attempt 1\)/);
  assert.match(result.stdout, /success: Workflow 2 \(run 20, attempt 2\)/);
  assert.match(result.stdout, /skipped: Workflow 3/);
  assert.doesNotMatch(result.stdout, /failure:/);
});

test("reports latest failure even when older runs succeeded", (t) => {
  const invoke = fixture(t);
  const result = invoke([{ workflow_runs: [run(1, 1, "success"), run(2, 1, "failure")] }]);
  assert.equal(result.status, 1);
  assert.match(result.stdout, /failure: Workflow 1 \(run 2, attempt 1\)/);
  assert.doesNotMatch(result.stdout, /run 1,/);
});

test("watch reports a failed workflow without waiting for pending workflows", (t) => {
  const invoke = fixture(t);
  const result = invoke([{ workflow_runs: [run(1, 1, "failure"), run(2, 2, null, { status: "in_progress" })] }], { watch: true });
  assert.equal(result.status, 1);
  assert.match(result.stdout, /failure: Workflow 1/);
  assert.match(result.stdout, /pending: Workflow 2/);
});

test("reports pending and no runs without claiming success", (t) => {
  const invoke = fixture(t);
  const pending = invoke([{ workflow_runs: [run(1, 1, null, { status: "in_progress" })] }]);
  assert.equal(pending.status, 1);
  assert.match(pending.stdout, /pending: Workflow 1/);
  const empty = invoke([{ workflow_runs: [] }]);
  assert.equal(empty.status, 1);
  assert.match(empty.stdout, /pending: no workflow runs observed/);
});

test("fails closed on API errors, malformed responses, and unknown states", (t) => {
  const invoke = fixture(t);
  for (const result of [invoke([], { fail: true }), invoke("not json"), invoke([{}]), invoke([{ workflow_runs: [run(1, 1, null)] }])]) {
    assert.equal(result.status, 2);
    assert.match(result.stderr, /CI watcher failed:/);
  }
});

test("bounds output without hiding failures beyond the display limit", (t) => {
  const invoke = fixture(t);
  const runs = Array.from({ length: 25 }, (_, index) => run(index + 1, index + 1, index === 24 ? "failure" : "success", { name: `Workflow ${String(index + 1).padStart(2, "0")}` }));
  const result = invoke([{ workflow_runs: runs }]);
  assert.equal(result.status, 1);
  assert.match(result.stdout, /: failure\n/);
  assert.match(result.stdout, /failure: Workflow 25/);
  assert.match(result.stdout, /\.\.\. 5 more workflows/);
  assert.equal(result.stdout.trim().split("\n").length, 22);
});

test("explains usage and rejects invalid arguments", () => {
  const help = spawnSync(process.execPath, [script, "--help"], { encoding: "utf8" });
  assert.equal(help.status, 0);
  assert.match(help.stdout, /Usage:/);
  const invalid = spawnSync(process.execPath, [script, "invalid"], { encoding: "utf8" });
  assert.equal(invalid.status, 2);
  assert.match(invalid.stderr, /Usage:/);
});

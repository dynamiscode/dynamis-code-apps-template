import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./diagnose-pr-checks.mjs", import.meta.url));
const head = "a".repeat(40);
const repo = "acme/app";
const checkPath = `repos/${repo}/commits/${head}/check-runs?per_page=100`;
const statusPath = `repos/${repo}/commits/${head}/statuses?per_page=100`;
const prPath = `repos/${repo}/pulls/12`;
const link = `https://github.com/${repo}/actions/runs/10/job/20`;
const check = { id: 30, head_sha: head, name: "accessibility", status: "completed", conclusion: "failure", html_url: link, app: { id: 1, slug: "github-actions" } };

function fixture(fn) {
  const dir = mkdtempSync(path.join(tmpdir(), "diagnose-pr-"));
  const data = {
    "repos/{owner}/{repo}": { full_name: repo },
    [prPath]: { state: "open", head: { sha: head, ref: "feature" } },
    [checkPath]: { total_count: 1, check_runs: [structuredClone(check)] },
    [statusPath]: [],
    [`repos/${repo}/actions/jobs/20`]: { id: 20, run_id: 10, name: "accessibility", status: "completed", steps: [{ name: "Require browser UX evidence", conclusion: "failure" }] },
    [`repos/${repo}/actions/runs/10`]: { id: 10, head_sha: head, event: "pull_request", path: ".github/workflows/ci.yml" },
  };
  writeFileSync(path.join(dir, "git"), `#!/usr/bin/env node\nconsole.log(process.argv[2] === 'rev-parse' ? '${head}' : 'feature');\n`, { mode: 0o755 });
  writeFileSync(path.join(dir, "gh"), `#!/usr/bin/env node
const fs = require('node:fs');
const data = JSON.parse(fs.readFileSync(process.env.FIXTURE));
if (process.argv[2] === 'pr') {
  if (data.prError) { console.error('secret-token'); process.exit(1); }
  console.log(JSON.stringify({number:12})); process.exit(0);
}
const value = data[process.argv.at(-1)];
if (value === undefined) { console.error('secret-token'); process.exit(1); }
console.log(JSON.stringify(value));
`, { mode: 0o755 });
  const invoke = (...args) => {
    writeFileSync(path.join(dir, "data.json"), JSON.stringify(data));
    const result = spawnSync(process.execPath, [script, ...args], { encoding: "utf8", timeout: 10000, env: { ...process.env, PATH: `${dir}${path.delimiter}${process.env.PATH}`, GH_PATH: path.join(dir, "gh"), FIXTURE: path.join(dir, "data.json") } });
    return { ...result, body: args.includes("--json") ? JSON.parse(result.stdout) : undefined };
  };
  try { fn(data, invoke); } finally { rmSync(dir, { recursive: true, force: true }); }
}

test("identifies confirmed UX evidence step without suggesting browser diagnosis", () => fixture((data, invoke) => {
  const result = invoke("--json");
  assert.equal(result.status, 1);
  assert.equal(result.body.checks[0].name, "accessibility");
  assert.equal(result.body.checks[0].category, "ux_review");
  assert.equal(result.body.checks[0].link, link);
  assert.match(result.body.checks[0].action, /check-current-pr-ux-review\.mjs --local --json/);
  assert.match(result.body.checks[0].action, /does not prove UX/);
  assert.equal(result.body.checks[0].replay, "node scripts/check-current-pr-ux-review.mjs --local --json");
}));

test("does not infer UX from job name or ambiguous failed steps", () => fixture((data, invoke) => {
  data[`repos/${repo}/actions/jobs/20`].steps = [{ name: "Require browser smoke checks", conclusion: "failure" }];
  assert.equal(invoke("--json").body.checks[0].category, "unknown");
  data[`repos/${repo}/actions/jobs/20`].steps.push({ name: "Require browser UX evidence", conclusion: "failure" });
  assert.equal(invoke("--json").body.checks[0].category, "unknown");
  data[`repos/${repo}/actions/jobs/20`].steps = [{ name: "Require browser UX evidence", conclusion: "failure" }];
  data[`repos/${repo}/actions/runs/10`].path = ".github/workflows/unrelated.yml";
  assert.equal(invoke("--json").body.checks[0].category, "unknown");
}));

test("separates setup and external failures", () => fixture((data, invoke) => {
  data[`repos/${repo}/actions/jobs/20`].steps[0].name = "Set up job";
  assert.equal(invoke("--json").body.checks[0].category, "setup");
  data[checkPath].check_runs[0].app.slug = "other-provider";
  assert.equal(invoke("--json").body.checks[0].category, "external");
}));

test("reports pending and observed success without claiming required checks passed", () => fixture((data, invoke) => {
  const run = data[checkPath].check_runs[0];
  run.status = "in_progress"; run.conclusion = null;
  assert.equal(invoke("--json").body.code, "PENDING");
  run.status = "completed"; run.conclusion = "success";
  const result = invoke("--json");
  assert.equal(result.status, 0);
  assert.match(result.body.action, /verify required checks/);
  assert.match(result.body.action, /does not prove UX/);
}));

test("fails closed on stale head, incomplete checks and inaccessible PR", () => fixture((data, invoke) => {
  data[prPath].head.sha = "b".repeat(40);
  assert.equal(invoke("--json").body.code, "STALE_HEAD");
  data[prPath].head.sha = head;
  data[checkPath].total_count = 2;
  assert.equal(invoke("--json").body.code, "INVALID_METADATA");
  data.prError = true;
  const result = invoke("--json");
  assert.equal(result.status, 2);
  assert.equal(result.body.code, "PR_UNAVAILABLE");
  assert.doesNotMatch(result.stdout + result.stderr, /secret-token/);
}));

test("rejects unsafe links and suppresses GitHub errors", () => fixture((data, invoke) => {
  data[checkPath].check_runs[0].html_url = "https://user:secret-token@github.com/acme/app/actions/runs/10/job/20?token=secret-token";
  const result = invoke("--json");
  assert.equal(result.body.checks[0].link, null);
  assert.equal(result.body.checks[0].category, "unknown");
  assert.doesNotMatch(result.stdout + result.stderr, /secret-token/);
  delete data[statusPath];
  const failed = invoke("--json");
  assert.equal(failed.status, 2);
  assert.equal(failed.body.code, "GH_UNAVAILABLE");
  assert.doesNotMatch(failed.stdout + failed.stderr, /secret-token/);
}));

test("uses latest status and handles no checks and invalid arguments", () => fixture((data, invoke) => {
  data[checkPath] = { total_count: 0, check_runs: [] };
  assert.equal(invoke("--json").body.code, "PENDING");
  data[statusPath] = [{ id: 1, context: "provider", state: "failure" }, { id: 2, context: "provider", state: "success" }];
  assert.equal(invoke("--json").body.code, "SUCCESS");
  assert.equal(invoke("--json", "--bad").body.code, "INVALID_ARGUMENTS");
}));

test("reports failed fast job with exact local replay command", () => fixture((data, invoke) => {
  const run = data[checkPath].check_runs[0];
  run.name = "fast";
  data[`repos/${repo}/actions/jobs/20`].name = "fast";
  data[`repos/${repo}/actions/jobs/20`].steps = [{ name: "Run fast checks", conclusion: "failure" }];
  const failed = invoke("--json");
  assert.equal(failed.status, 1);
  assert.equal(failed.body.checks[0].name, "fast");
  assert.equal(failed.body.checks[0].category, "unknown");
  assert.equal(failed.body.checks[0].replay, "make fast-check");
  assert.match(failed.body.checks[0].action, /gh run view 10 --log-failed/);
  assert.match(failed.body.checks[0].action, /make fast-check/);

  data[`repos/${repo}/actions/jobs/20`].steps = [{ name: "Run documentation checks", conclusion: "failure" }];
  assert.equal(invoke("--json").body.checks[0].replay, "make doc-links");
}));

test("reports unknown check action and replay without guessing unsupported jobs", () => fixture((data, invoke) => {
  const run = data[checkPath].check_runs[0];
  run.name = "go-test";
  data[`repos/${repo}/actions/jobs/20`].name = "go-test";
  data[`repos/${repo}/actions/jobs/20`].steps = [{ name: "Run unit tests", conclusion: "failure" }];
  const known = invoke("--json").body.checks[0];
  assert.equal(known.category, "unknown");
  assert.equal(known.replay, "make test-unit");
  assert.match(known.action, /Replay locally with `make test-unit`/);

  data[`repos/${repo}/actions/jobs/20`].steps = [{ name: "Unrecognized step", conclusion: "failure" }];
  data[`repos/${repo}/actions/runs/10`].path = ".github/workflows/unrelated.yml";
  const unknown = invoke("--json").body.checks[0];
  assert.equal(unknown.category, "unknown");
  assert.equal(unknown.replay, null);
  assert.match(unknown.action, /gh run view 10 --log-failed/);
}));

test("reports clean pass with structured check shape", () => fixture((data, invoke) => {
  const run = data[checkPath].check_runs[0];
  run.status = "completed";
  run.conclusion = "success";
  const result = invoke("--json");
  assert.equal(result.status, 0);
  assert.equal(result.body.ok, true);
  assert.equal(result.body.code, "SUCCESS");
  assert.equal(result.body.state, "success");
  assert.deepEqual(Object.keys(result.body), ["ok", "code", "state", "checks", "action"]);
  assert.deepEqual(Object.keys(result.body.checks[0]), ["name", "state", "category", "link", "action", "replay"]);
  assert.equal(result.body.checks[0].state, "success");
  assert.equal(result.body.checks[0].action, null);
  assert.equal(result.body.checks[0].replay, null);
}));

import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./watch-pr-checks.mjs", import.meta.url));
const pr = { number: 12, state: "open", head: { sha: "head", ref: "feature" }, base: { ref: "main", sha: "base" } };
const run = { id: 1, head_sha: "head", name: "go", status: "completed", conclusion: "success", app: { id: 5 }, html_url: "https://github.com/acme/app/actions/runs/1" };
const workflow = { id: 1, workflow_id: 10, run_attempt: 1, head_sha: "head", name: "CI", status: "completed", conclusion: "success" };

function fixture() {
  const dir = mkdtempSync(path.join(tmpdir(), "watch-ci-"));
  const data = {
    "repos/{owner}/{repo}": { full_name: "acme/app" },
    "repos/acme/app/pulls/12": pr,
    "repos/acme/app/pulls?state=open&per_page=100": [[pr]],
    "repos/acme/app/branches/main/protection/required_status_checks": { checks: [{ context: "go", app_id: 5 }] },
    "repos/acme/app/rulesets?includes_parents=true&per_page=100": [[]],
    "repos/acme/app/actions/runs?head_sha=head&per_page=100": [{ workflow_runs: [structuredClone(workflow)] }],
    "repos/acme/app/actions/runs/1/attempts/1/jobs?per_page=100": [{ jobs: [] }],
    "repos/acme/app/commits/head/check-runs?per_page=100": [{ check_runs: [structuredClone(run)] }],
    "repos/acme/app/commits/head/statuses?per_page=100": [[]],
  };
  writeFileSync(path.join(dir, "git"), `#!/usr/bin/env node\nconsole.log(process.argv[2] === 'rev-parse' ? 'head' : 'feature');\n`, { mode: 0o755 });
  writeFileSync(path.join(dir, "gh"), `#!/usr/bin/env node
const fs = require('node:fs');
const data = JSON.parse(fs.readFileSync(process.env.FIXTURE));
if (process.argv[2] === 'pr') {
  if (data.graphqlError) { console.error('GraphQL 504 secret-token'); process.exit(1); }
  console.log(JSON.stringify({number:12})); process.exit(0);
}
const key = process.argv.at(-1);
if (!(key in data)) { console.error('missing endpoint secret-token'); process.exit(1); }
let value = data[key];
if (value && value.sequence) {
  const file = process.env.FIXTURE + '.counts';
  let counts = {}; try { counts = JSON.parse(fs.readFileSync(file)); } catch {}
  const index = counts[key] || 0; counts[key] = index + 1; fs.writeFileSync(file, JSON.stringify(counts));
  value = value.sequence[Math.min(index, value.sequence.length - 1)];
}
console.log(JSON.stringify(value));
`, { mode: 0o755 });
  const invoke = (options = {}) => {
    writeFileSync(path.join(dir, "data.json"), JSON.stringify(data));
    try { rmSync(path.join(dir, "data.json.counts")); } catch {}
    return spawnSync(process.execPath, [...(options.nodeArgs || []), script, ...(options.args || ["--interval", "0.01", "--timeout", "2"])], { encoding: "utf8", timeout: 15000, env: { ...process.env, PATH: `${dir}${path.delimiter}${process.env.PATH}`, GH_PATH: path.join(dir, "gh"), FIXTURE: path.join(dir, "data.json"), ...options.env } });
  };
  return { dir, data, invoke };
}
function check(fn) {
  const f = fixture();
  try { fn(f); } finally { rmSync(f.dir, { recursive: true, force: true }); }
}

test("reports completion for the active head and shows job context", () => check((f) => {
  const result = f.invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /check go.*success.*actions\/runs\/1/);
  assert.match(result.stdout, /CI complete for current head/);
}));

test("omits untrusted links and credentials from check and status output", () => check((f) => {
  const checks = f.data["repos/acme/app/commits/head/check-runs?per_page=100"][0].check_runs;
  checks[0].html_url = "https://attacker.invalid/secret-in-path?token=secret-query";
  f.data["repos/acme/app/commits/head/statuses?per_page=100"] = [[
    { id: 2, context: "external", state: "success", target_url: "https://user:secret-password@github.com/acme/app/actions/runs/2?token=secret-query" },
    { id: 3, context: "wrong-repository", state: "success", target_url: "https://github.com/attacker/app/actions/runs/3" },
    { id: 4, context: "signed-path", state: "success", target_url: "https://github.com/acme/app/actions/runs/4/secret-signed" },
    { id: 5, context: "job", state: "success", target_url: "https://github.com/acme/app/actions/runs/5/job/6" },
  ]];
  const result = f.invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.doesNotMatch(result.stdout + result.stderr, /attacker\.invalid|secret-|attacker\/app/);
  assert.match(result.stdout, /https:\/\/github\.com\/acme\/app\/actions\/runs\/5\/job\/6/);
}));

test("falls back to REST when GraphQL is unavailable without exposing errors", () => check((f) => {
  f.data.graphqlError = true;
  const result = f.invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /using REST/);
  assert.doesNotMatch(result.stderr, /secret-token/);
}));

test("missing, pending and unknown checks never report completion", () => check((f) => {
  const key = "repos/acme/app/commits/head/check-runs?per_page=100";
  for (const checks of [[], [{ ...run, status: "queued", conclusion: null }], [{ ...run, status: "mystery", conclusion: null }]]) {
    f.data[key] = [{ check_runs: checks }];
    const result = f.invoke();
    assert.notEqual(result.status, 0);
    assert.doesNotMatch(result.stdout, /CI complete/);
    assert.match(result.stderr, /Timed out/);
  }
}));

test("failure and cancellation fail; skipped jobs are reported", () => check((f) => {
  const key = "repos/acme/app/commits/head/check-runs?per_page=100";
  for (const conclusion of ["failure", "cancelled", "timed_out", "action_required"]) {
    f.data[key][0].check_runs[0].conclusion = conclusion;
    const result = f.invoke();
    assert.notEqual(result.status, 0);
    assert.match(result.stdout, new RegExp(conclusion));
  }
  f.data[key][0].check_runs[0].conclusion = "skipped";
  const skipped = f.invoke();
  assert.equal(skipped.status, 0, skipped.stderr);
  assert.match(skipped.stdout, /skipped/);
}));

test("rejects stale head, wrong check SHA, inaccessible protection and rulesets", () => check((f) => {
  const prKey = "repos/acme/app/pulls/12";
  f.data[prKey] = { ...pr, head: { ...pr.head, sha: "stale" } };
  assert.notEqual(f.invoke().status, 0);
  f.data[prKey] = pr;
  const key = "repos/acme/app/commits/head/check-runs?per_page=100";
  f.data[key][0].check_runs[0].head_sha = "stale";
  assert.notEqual(f.invoke().status, 0);
  f.data[key][0].check_runs[0].head_sha = "head";
  const protection = "repos/acme/app/branches/main/protection/required_status_checks";
  const saved = f.data[protection];
  delete f.data[protection];
  const error = f.invoke();
  assert.notEqual(error.status, 0);
  assert.doesNotMatch(error.stderr, /secret-token/);
  f.data[protection] = saved;
  f.data["repos/acme/app/rulesets?includes_parents=true&per_page=100"] = [[{ target: "branch", enforcement: "active" }]];
  assert.notEqual(f.invoke().status, 0);
}));

test("reports only changes while pending then completes", () => check((f) => {
  const key = "repos/acme/app/commits/head/check-runs?per_page=100";
  const waiting = [{ check_runs: [{ ...run, status: "in_progress", conclusion: null }] }];
  f.data[key] = { sequence: [waiting, waiting, [{ check_runs: [run] }]] };
  const result = f.invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.equal((result.stdout.match(/in_progress/g) || []).length, 1);
  assert.match(result.stdout, /success/);
}));

test("waits for current head workflow runs even when required checks have passed", () => check((f) => {
  const key = "repos/acme/app/actions/runs?head_sha=head&per_page=100";
  f.data[key] = { sequence: [[{ workflow_runs: [{ ...workflow, head_sha: "old" }] }], [{ workflow_runs: [workflow] }]] };
  const result = f.invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /workflows: none reported/);
  assert.match(result.stdout, /workflow CI.*success/);
  assert.match(result.stdout, /CI complete for current head/);
}));

test("reports a failed job before its workflow completes", () => check((f) => {
  f.data["repos/acme/app/actions/runs?head_sha=head&per_page=100"] = [{ workflow_runs: [{ ...workflow, status: "in_progress", conclusion: null }] }];
  f.data["repos/acme/app/actions/runs/1/attempts/1/jobs?per_page=100"] = [{ jobs: [
    { name: "tests", status: "completed", conclusion: "failure", html_url: "https://github.com/acme/app/actions/runs/1/job/2" },
    { name: "build", status: "in_progress", conclusion: null },
  ] }];
  const result = f.invoke();
  assert.equal(result.status, 1);
  assert.match(result.stdout, /job CI \/ tests: failure.*actions\/runs\/1\/job\/2/);
  assert.match(result.stderr, /Inspect failed workflow: gh run view 1 --log-failed/);
  assert.match(result.stderr, /Inspect failed checks: node scripts\/diagnose-pr-checks\.mjs --json/);
  assert.match(result.stderr, /CI failed/);
  assert.doesNotMatch(result.stderr, /Timed out/);
}));

test("waits for a replacement after startup failure and follows the latest workflow", () => check((f) => {
  const key = "repos/acme/app/actions/runs?head_sha=head&per_page=100";
  const failed = { ...workflow, conclusion: "startup_failure" };
  const replacement = { ...workflow, id: 2, status: "in_progress", conclusion: null };
  f.data[key] = { sequence: [
    [{ workflow_runs: [failed] }],
    [{ workflow_runs: [failed, replacement] }],
    [{ workflow_runs: [failed, { ...replacement, status: "completed", conclusion: "success" }] }],
  ] };
  f.data["repos/acme/app/actions/runs/2/attempts/1/jobs?per_page=100"] = [{ jobs: [] }];
  const result = f.invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /waiting for replacement workflow runs after startup failure/);
  assert.match(result.stdout, /workflow CI \(run 2, attempt 1\): in_progress/);
  assert.match(result.stdout, /CI complete for current head/);
}));

test("times out with a diagnostic for persistent startup failure", () => check((f) => {
  f.data["repos/acme/app/actions/runs?head_sha=head&per_page=100"] = [{ workflow_runs: [{ ...workflow, conclusion: "startup_failure" }] }];
  const result = f.invoke();
  assert.equal(result.status, 3);
  assert.match(result.stderr, /Timed out waiting for replacement after startup failure: CI \(run 1, attempt 1\)/);
  assert.doesNotMatch(result.stdout, /CI complete/);
}));

test("reports failed jobs even when another workflow has a startup failure", () => check((f) => {
  f.data["repos/acme/app/actions/runs?head_sha=head&per_page=100"] = [{ workflow_runs: [
    { ...workflow, conclusion: "startup_failure" },
    { ...workflow, id: 2, workflow_id: 20, name: "Other", status: "in_progress", conclusion: null },
  ] }];
  f.data["repos/acme/app/actions/runs/2/attempts/1/jobs?per_page=100"] = [{ jobs: [{ name: "tests", status: "completed", conclusion: "failure" }] }];
  const result = f.invoke();
  assert.equal(result.status, 1);
  assert.match(result.stdout, /job Other \/ tests: failure/);
  assert.match(result.stderr, /Inspect failed workflow: gh run view 2 --log-failed/);
  assert.doesNotMatch(result.stderr, /gh run view 1 /);
  assert.match(result.stderr, /CI failed/);
}));

test("distinguishes missing workflow timeout from failure", () => check((f) => {
  f.data["repos/acme/app/actions/runs?head_sha=head&per_page=100"] = [{ workflow_runs: [] }];
  const result = f.invoke();
  assert.equal(result.status, 3);
  assert.match(result.stderr, /Timed out waiting for CI/);
  assert.doesNotMatch(result.stderr, /CI failed/);
}));

test("rejects a head change during the watch", () => check((f) => {
  const key = "repos/acme/app/pulls/12";
  f.data[key] = { sequence: [pr, { ...pr, head: { ...pr.head, sha: "new-head" } }] };
  const result = f.invoke();
  assert.notEqual(result.status, 0);
  assert.doesNotMatch(result.stdout, /CI complete/);
}));

test("uses the actual stacked base protection and rejects a missing required check", () => check((f) => {
  f.data["repos/acme/app/pulls/12"] = { ...pr, base: { ref: "feature/parent", sha: "parent" } };
  f.data["repos/acme/app/branches/feature%2Fparent/protection/required_status_checks"] = { checks: [{ context: "parent-check", app_id: 5 }] };
  const result = f.invoke();
  assert.equal(result.status, 3);
  assert.match(result.stdout, /required parent-check: missing/);
  assert.doesNotMatch(result.stdout, /CI complete/);
}));

test("rejects base revision changes during polling and before completion", () => check((f) => {
  const key = "repos/acme/app/pulls/12";
  const changed = { ...pr, base: { ...pr.base, sha: "new-base" } };
  for (const sequence of [[pr, changed], [pr, pr, changed]]) {
    f.data[key] = { sequence };
    const result = f.invoke();
    assert.equal(result.status, 1);
    assert.doesNotMatch(result.stdout, /CI complete/);
  }
}));

test("rejects a head change before completion", () => check((f) => {
  const key = "repos/acme/app/pulls/12";
  f.data[key] = { sequence: [pr, pr, { ...pr, head: { ...pr.head, sha: "new-head" } }] };
  const result = f.invoke();
  assert.equal(result.status, 1);
  assert.doesNotMatch(result.stdout, /CI complete/);
}));

test("default timeout covers the slowest observed shard", () => check((f) => {
  const invalid = f.invoke({ args: ["--timeout", "0"] });
  assert.equal(invalid.status, 2);
  const match = invalid.stderr.match(/default timeout (\d+) seconds/);
  assert.ok(match, invalid.stderr);
  assert.ok(Number(match[1]) >= 45 * 60, `default timeout ${match[1]}s is under 45 minutes`);

  f.data["repos/acme/app/actions/runs?head_sha=head&per_page=100"] = [{ workflow_runs: [] }];
  const preload = path.join(f.dir, "virtual-clock.mjs");
  const clockFile = path.join(f.dir, "clock.txt");
  writeFileSync(preload, `import { writeFileSync } from "node:fs";
const start = Date.now();
let now = start;
const realSetTimeout = globalThis.setTimeout;
Date.now = () => now;
globalThis.setTimeout = (fn, ms, ...args) => realSetTimeout(() => { now += Number(ms) || 0; fn(...args); }, 0);
process.on("exit", () => writeFileSync(process.env.CLOCK_FILE, String(now - start)));
`);
  const result = f.invoke({
    nodeArgs: ["--import", pathToFileURL(preload).href],
    args: ["--interval", "86400"],
    env: { CLOCK_FILE: clockFile },
  });
  assert.equal(result.status, 3, result.stderr);
  const elapsedMs = Number(readFileSync(clockFile, "utf8"));
  assert.ok(elapsedMs >= 45 * 60 * 1000, `default timeout ${elapsedMs / 1000}s is under 45 minutes`);
}));

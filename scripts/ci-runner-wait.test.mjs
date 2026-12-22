import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./ci-runner-wait.mjs", import.meta.url));
const repo = "acme/app";
const runId = 812;
const attempt = 2;
const beforeMidnight = seconds => `2026-12-19T23:59:${seconds}Z`;
const afterMidnight = seconds => `2026-12-20T00:00:${String(seconds).padStart(2, "0")}Z`;
const run = {
  id: runId, run_attempt: attempt, path: ".github/workflows/ci.yml", head_sha: "a".repeat(40),
  status: "completed", conclusion: "success", created_at: beforeMidnight(50), run_started_at: beforeMidnight(43),
};

function job(id, name, times, extra) {
  const [created_at, started_at, completed_at] = times;
  return { id, name, run_id: runId, run_attempt: attempt, status: "completed", conclusion: "success", runner_id: 123, created_at, started_at, completed_at, ...extra };
}

const changes = job(10, "changes", [beforeMidnight(55), afterMidnight(5), afterMidnight(15)]);
const root = job(11, "browser-regression (root, ssr-regression.test.mjs)", [afterMidnight(10), afterMidnight(20), afterMidnight(55)]);
const clients = job(12, "browser-regression (clients, ssr-regression-clients.test.mjs)", [afterMidnight(25), afterMidnight(25), afterMidnight(55)]);
const page = (...jobs) => [{ jobs, total_count: jobs.length }];

function fixture(t) {
  const dir = mkdtempSync(path.join(tmpdir(), "ci-runner-wait-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const gh = path.join(dir, "gh");
  const data = path.join(dir, "data.json");
  writeFileSync(gh, `#!/usr/bin/env node
const fixture = JSON.parse(require('node:fs').readFileSync(process.env.FIXTURE));
const args = process.argv.slice(2).join(' ');
const endpoint = 'repos/${repo}/actions/runs/${runId}/attempts/${attempt}';
if (args === 'api --method GET ' + endpoint && fixture.run) console.log(JSON.stringify(fixture.run));
else if (args === 'api --method GET --paginate --slurp ' + endpoint + '/jobs?per_page=100' && fixture.pages) console.log(JSON.stringify(fixture.pages));
else { console.error('private-response'); process.exitCode = 1; }
`, { mode: 0o755 });
  return (pages, metadata = run, args = [repo, runId, attempt]) => {
    writeFileSync(data, JSON.stringify({ run: metadata, pages }));
    return spawnSync(process.execPath, [script, ...args], {
      encoding: "utf8", timeout: 10000, env: { ...process.env, GH_PATH: gh, FIXTURE: data },
    });
  };
}

function output(result) {
  assert.equal(result.status, 0, result.stderr);
  return JSON.parse(result.stdout);
}

function rejects(result, message) {
  assert.equal(result.status, 2, result.stderr);
  assert.equal(result.stdout, "");
  assert.match(result.stderr, message);
}

function durations(row) {
  return [row.runToJobCreationSeconds, row.runnerWaitSeconds, row.executionSeconds];
}

test("uses the exact attempt and separates readiness, runner wait, and execution across midnight and pages", t => {
  const invoke = fixture(t);
  const other = { ...clients, id: 9, name: "browser-smoke (webmcp-smoke)" };
  const report = output(invoke([{ jobs: [changes, other], total_count: 4 }, { jobs: [root, clients], total_count: 4 }]));
  assert.equal(report.run.attempt, 2);
  assert.deepEqual(durations(report.changes), [5, 10, 10]);
  assert.deepEqual(report.browserRegression.map(row => [row.id, ...durations(row)]), [[12, 35, 0, 30], [11, 20, 5, 35]]);
  assert.equal(report.browserRegression[1].dependencyCompletedAt, afterMidnight(15));
  assert.equal(report.browserRegression[1].eligibleAt, "2026-12-20T00:00:15.000Z");
  assert.equal(report.browserRegression[0].eligibleAt, "2026-12-20T00:00:25.000Z");
});

test("reports queued jobs without counting placeholder starts, and in-progress jobs without fabricating execution", t => {
  const invoke = fixture(t);
  const queued = { ...clients, status: "queued", conclusion: null, runner_id: null, completed_at: null };
  const inProgress = { ...root, status: "in_progress", conclusion: null, completed_at: null };
  const report = output(invoke(page(changes, queued, inProgress), { ...run, status: "in_progress", conclusion: null }));
  assert.deepEqual(report.browserRegression.map(row => [row.status, row.startedAt, ...durations(row)]), [
    ["queued", null, 35, null, null], ["in_progress", afterMidnight(20), 20, 5, null],
  ]);
  const waitingChanges = { ...changes, status: "queued", conclusion: null, runner_id: null, started_at: null, completed_at: null };
  const pending = output(invoke(page(waitingChanges, queued), { ...run, status: "in_progress", conclusion: null }));
  assert.equal(pending.browserRegression[0].eligibleAt, null);
  const notCreated = output(invoke(page(), { ...run, status: "queued", conclusion: null }));
  assert.equal(notCreated.changes, null);
  assert.deepEqual(notCreated.browserRegression, []);
});

test("distinguishes cancelled jobs with and without runner time and records skipped matrix expansion", t => {
  const invoke = fixture(t);
  const cancelledBeforeStart = { ...clients, runner_id: null, conclusion: "cancelled" };
  const cancelledAfterStart = { ...root, conclusion: "cancelled" };
  const cancelled = output(invoke(page(changes, cancelledBeforeStart, cancelledAfterStart), { ...run, conclusion: "cancelled" }));
  assert.deepEqual(cancelled.browserRegression.map(row => [row.conclusion, ...durations(row)]), [
    ["cancelled", 35, null, null], ["cancelled", 20, 5, 35],
  ]);
  const skipped = { ...clients, name: "browser-regression", runner_id: null, conclusion: "skipped" };
  const report = output(invoke(page(changes, skipped)));
  assert.deepEqual(report.browserRegression.map(row => [row.conclusion, ...durations(row)]), [["skipped", 35, null, null]]);
  assert.equal(report.browserRegression[0].eligibleAt, null);
});

test("fails closed on missing, impossible, or reused timestamps and dependency metadata", t => {
  const invoke = fixture(t);
  rejects(invoke(page(changes, root), { ...run, created_at: undefined }), /run attempt created_at/);
  rejects(invoke(page(changes, { ...root, created_at: "2026-02-30T00:00:00Z" })), /created_at/);
  rejects(invoke(page(changes, { ...root, completed_at: null })), /completion time/);
  rejects(invoke(page(changes, { ...root, started_at: beforeMidnight(56) })), /runner start time/);
  rejects(invoke(page(changes, { ...root, started_at: afterMidnight(12) })), /dependency completion/);
  rejects(invoke(page(root)), /Missing changes/);
  rejects(invoke(page(changes, { ...root, runner_id: null })), /runner start time/);
});

test("rejects incomplete, duplicate, or wrong-attempt pages without returning partial timings", t => {
  const invoke = fixture(t);
  rejects(invoke([{ jobs: [changes, root], total_count: 3 }]), /Incomplete workflow job pages/);
  rejects(invoke([{ jobs: [changes], total_count: 2 }, { jobs: [changes], total_count: 2 }]), /duplicate/);
  rejects(invoke(page(changes, { ...root, run_attempt: 1 })), /mismatched/);
  rejects(invoke(page(changes, root), { ...run, run_attempt: 1 }), /requested CI workflow run and attempt/);
  rejects(invoke(page(changes, root), { ...run, path: ".github/workflows/release.yml" }), /requested CI workflow run and attempt/);
});

test("requires an explicit run and attempt, and does not relay raw API errors", t => {
  const invoke = fixture(t);
  rejects(invoke(page(changes, root), run, [repo, runId]), /Usage:/);
  const result = invoke(null);
  rejects(result, /GitHub Actions metadata unavailable/);
  assert.doesNotMatch(result.stderr, /private-response/);
});

import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./pre-pr-check.sh", import.meta.url));
const repoRoot = fileURLToPath(new URL("..", import.meta.url));

function fake(dir, name, content) {
  const path = join(dir, name);
  writeFileSync(path, `#!/bin/sh\n${content}\n`);
  chmodSync(path, 0o755);
}

test("pre-pr defaults to fast checks, refuses dirty trees, and reports failures", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pre-pr-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  fake(dir, "git", 'case "$1" in rev-parse) echo abc123;; status) [ "$DIRTY" != 1 ] || echo dirty;; esac');
  fake(dir, "make", 'echo "$1" >> "$CALLS"; [ "$1" != "$FAIL" ]');
  const calls = join(dir, "calls");
  const run = (env, args = []) => spawnSync("sh", [script, ...args], { encoding: "utf8", env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, CALLS: calls, ...env } });

  let result = run({});
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(readFileSync(calls, "utf8").trim().split("\n"), ["generated-parity", "lint", "fast-tests-after-parity", "test-go", "build", "deps-check"]);
  assert.match(result.stdout, /All local checks passed at abc123/);
  assert.match(result.stdout, /Not run: race/);
  assert.match(result.stdout, /make full-check/);
  assert.match(result.stdout, /check-current-pr-ux-review\.mjs --local --json/);

  writeFileSync(calls, "");
  result = run({ FAIL: "generated-parity" });
  assert.equal(result.status, 1);
  assert.equal(readFileSync(calls, "utf8").trim(), "generated-parity");

  writeFileSync(calls, "");
  result = run({ FAIL: "fast-tests-after-parity" });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Failed checks: fast-tests/);
  assert.doesNotMatch(readFileSync(calls, "utf8"), /^(?:frontend-deps|race|workflow-check|secret-check|scaffold-smoke)$/m);

  writeFileSync(calls, "");
  result = run({ DIRTY: "1" });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /clean working tree/);
  assert.equal(readFileSync(calls, "utf8"), "");
});

test("--full preserves the heavy pre-pr checks and skips duplicate frontend-build", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pre-pr-full-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  fake(dir, "git", 'case "$1" in rev-parse) echo abc123;; status) :;; esac');
  fake(dir, "make", 'echo "$1" >> "$CALLS"; [ "$1" != "$FAIL" ]');
  const calls = join(dir, "calls");
  const run = (env) => spawnSync("sh", [script, "--full"], { encoding: "utf8", env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, CALLS: calls, ...env } });

  let result = run({});
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(readFileSync(calls, "utf8").trim().split("\n"), [
    "frontend-deps",
    "lint",
    "test-unit",
    "race",
    "test-go",
    "deps-check",
    "workflow-check",
    "generate-check",
    "build",
    "secret-check",
    "scaffold-smoke",
  ]);
  assert.match(result.stdout, /Not run: PostgreSQL/);

  writeFileSync(calls, "");
  result = run({ FAIL: "lint" });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Failed checks: lint/);
  assert.match(readFileSync(calls, "utf8"), /^frontend-build$/m);

  writeFileSync(calls, "");
  result = spawnSync("sh", [script, "--unknown"], { encoding: "utf8", env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, CALLS: calls } });
  assert.equal(result.status, 2);
  assert.match(result.stderr, /Usage:/);
});

test("validates a supplied PR body file and reports its failure", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pre-pr-body-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  fake(dir, "git", 'case "$1" in rev-parse) echo abc123;; status) :;; esac');
  fake(dir, "make", 'exit 0');
  const nodeCalls = join(dir, "node-calls");
  fake(dir, "node", 'printf "%s" "$*" >> "$NODE_CALLS"\nprintf "\\n" >> "$NODE_CALLS"\n[ "$FAIL_NODE" != 1 ]');
  const run = (env) => spawnSync("sh", [script], {
    encoding: "utf8",
    env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, NODE_CALLS: nodeCalls, PR_BODY_FILE: "/tmp/pr-body.md", ...env },
  });
  let result = run({});
  assert.equal(result.status, 0, result.stderr);
  assert.match(readFileSync(nodeCalls, "utf8"), /scripts\/check-current-pr-ux-review\.mjs --local --body-file \/tmp\/pr-body\.md/);
  assert.match(result.stdout, /PR UX review body validated/);
  result = run({ FAIL_NODE: "1" });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Failed checks:.*pr-ux-review/);
});

test("fast-check dry run keeps heavy targets and commands out", () => {
  const result = spawnSync("make", ["-n", "fast-check"], { cwd: repoRoot, encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  const output = result.stdout;
  const parity = "node scripts/check-generated-parity.mjs";
  assert.equal(output.split(parity).length, 2);
  assert.ok(output.indexOf(parity) < output.indexOf("npm run build"));
  for (const expected of [
    /cd frontend && npm run build/,
    /cd frontend && npx tsc --noEmit/,
    /cd frontend && npm test/,
    /go test -timeout 30m \.\/\.\.\./,
    /go vet \.\/\.\.\./,
    /go mod verify/,
  ]) {
    assert.match(output, expected);
  }
  for (const forbidden of [
    /\bnpm ci\b/,
    /\bplaywright\b/i,
    /\bdocker\b/i,
    /\bpostgres(?:ql)?\b/i,
    /\bstorybook\b/i,
    /\bscaffold-smoke\b/,
    /\b(?:race|secret-check|vuln-check|workflow-check|fuzz-smoke)\b/,
    /\b(?:browser-smoke|browser-regression(?:-file|-assistant)?|accessibility-smoke)\b/,
    /^\s*sh\s+scripts\/(?:webmcp-smoke|starter-webmcp-smoke)\.sh/m,
    /^\s*go test\b[^\n]*\s-race\b/m,
    /^\s*go run\b[^\n]*@/m,
  ]) {
    assert.doesNotMatch(output, forbidden);
  }
});

test("full-check dry run preserves heavy pre-pr coverage", () => {
  const result = spawnSync("make", ["-n", "full-check"], { cwd: repoRoot, encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  const output = result.stdout;
  for (const expected of [
    /cd frontend && npm ci/,
    /go test -race/,
    /go run github\.com\/zricethezav\/gitleaks/,
    /go run github\.com\/rhysd\/actionlint/,
    /sh scripts\/scaffold-smoke\.sh/,
    /cd frontend && npm run build/,
  ]) {
    assert.match(output, expected);
  }
});

test("frontend-build builds without installing and missing deps points to frontend-deps", (t) => {
  let result = spawnSync("make", ["-n", "frontend-build"], { cwd: repoRoot, encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /cd frontend && npm run build/);
  assert.doesNotMatch(result.stdout, /\bnpm ci\b/);

  result = spawnSync("make", ["-n", "frontend-deps"], { cwd: repoRoot, encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /cd frontend && npm ci/);

  const dir = mkdtempSync(join(tmpdir(), "frontend-deps-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  result = spawnSync("make", ["-f", join(repoRoot, "Makefile"), "frontend-build"], { cwd: dir, encoding: "utf8" });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr + result.stdout, /make frontend-deps/);
});

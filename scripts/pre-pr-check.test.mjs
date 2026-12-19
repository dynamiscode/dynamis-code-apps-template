import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./pre-pr-check.sh", import.meta.url));

test("collects failures, refuses dirty trees, and reports successful checks", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pre-pr-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const fake = (name, content) => {
    const path = join(dir, name);
    writeFileSync(path, `#!/bin/sh\n${content}\n`);
    chmodSync(path, 0o755);
  };
  fake("git", 'case "$1" in rev-parse) echo abc123;; status) [ "$DIRTY" != 1 ] || echo dirty;; esac');
  fake("make", 'echo "$1" >> "$CALLS"; [ "$1" != "$FAIL" ]');
  const calls = join(dir, "calls");
  const run = (env) => spawnSync("sh", [script], { encoding: "utf8", env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, CALLS: calls, ...env } });
  let result = run({ FAIL: "lint" });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Failed checks: lint/);
  assert.match(readFileSync(calls, "utf8"), /scaffold-smoke/);
  assert.match(readFileSync(calls, "utf8"), /^frontend-build$/m);
  result = run({ DIRTY: "1" });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /clean working tree/);
  writeFileSync(calls, "");
  result = run({});
  assert.equal(result.status, 0);
  assert.doesNotMatch(readFileSync(calls, "utf8"), /^frontend-build$/m);
  assert.match(result.stdout, /All local checks passed at abc123/);
  assert.match(result.stdout, /Not run: PostgreSQL/);
  assert.match(result.stdout, /check-current-pr-ux-review\.mjs --local --json/);
});

test("validates a supplied PR body file and reports its failure", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pre-pr-body-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const fake = (name, content) => {
    const path = join(dir, name);
    writeFileSync(path, `#!/bin/sh\n${content}\n`);
    chmodSync(path, 0o755);
  };
  fake("git", 'case "$1" in rev-parse) echo abc123;; status) :;; esac');
  fake("make", 'exit 0');
  const nodeCalls = join(dir, "node-calls");
  fake("node", 'printf "%s" "$*" >> "$NODE_CALLS"\nprintf "\\n" >> "$NODE_CALLS"\n[ "$FAIL_NODE" != 1 ]');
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

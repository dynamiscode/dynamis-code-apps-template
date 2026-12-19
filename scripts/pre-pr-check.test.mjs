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

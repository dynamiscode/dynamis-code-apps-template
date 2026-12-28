import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const hook = fileURLToPath(new URL("../.githooks/pre-push", import.meta.url));

test("pre-push routes docs, narrow paths, and safe defaults", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pre-push-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const git = (...args) => {
    const result = spawnSync("git", args, { cwd: dir, encoding: "utf8" });
    assert.equal(result.status, 0, result.stderr);
    return result.stdout.trim();
  };
  git("init", "-q");
  git("config", "user.name", "Test");
  git("config", "user.email", "test@example.com");
  git("config", "core.hooksPath", "/dev/null");
  mkdirSync(join(dir, "docs"));
  writeFileSync(join(dir, "docs", "initial.md"), "initial\n");
  git("add", ".");
  git("commit", "-qm", "initial");
  const base = git("rev-parse", "HEAD");
  writeFileSync(join(dir, "docs", "odd\nname.md"), "docs\n");
  git("add", ".");
  git("commit", "-qm", "documentation");
  const docs = git("rev-parse", "HEAD");
  const bin = join(dir, "bin");
  mkdirSync(bin);
  const calls = join(dir, "calls");
  writeFileSync(calls, "");
  writeFileSync(join(bin, "make"), '#!/bin/sh\nprintf "%s\\n" "$*" >> "$CALLS"\nexit "${MAKE_EXIT:-0}"\n');
  chmodSync(join(bin, "make"), 0o755);
  const update = (local, remote) => `refs/heads/main ${local} refs/heads/main ${remote}\n`;
  const baseEnv = { ...process.env };
  delete baseEnv.NODE_TEST_CONTEXT;
  const run = (input, env = {}) => spawnSync("sh", [hook], {
    cwd: dir, input, encoding: "utf8",
    env: { ...baseEnv, PATH: `${bin}:${process.env.PATH}`, CALLS: calls, ...env },
  });
  const expectRun = (input, commands, env = {}) => {
    writeFileSync(calls, "");
    const result = run(input, env);
    assert.equal(result.status, 0, result.stderr);
    assert.equal(readFileSync(calls, "utf8"), `${commands}\n`);
  };
  const expectHint = (input, env = {}) => {
    writeFileSync(calls, "");
    const result = run(input, env);
    assert.equal(result.status, 0, result.stderr);
    assert.equal(readFileSync(calls, "utf8"), "");
    assert.match(result.stdout, /No path-specific pre-push checks selected/);
  };
  const defaultCommand = "migration-history-check migration-history-guard generate-check scaffold-preflight-quick";
  const expectDefault = (input, env = {}, status = 0) => {
    writeFileSync(calls, "");
    const result = run(input, env);
    assert.equal(result.status, status, result.stderr);
    assert.equal(readFileSync(calls, "utf8"), `${defaultCommand}\n`);
    assert.doesNotMatch(
      `${result.stdout}\n${result.stderr}`,
      /\b(?:workflow-check|secret-check|vuln-check|actionlint|gitleaks|npx|npm ci|playwright|postgres|browser|scaffold-smoke)\b/i,
    );
  };

  const docsOnly = run(update(docs, base));
  assert.equal(docsOnly.status, 0, docsOnly.stderr);
  assert.match(docsOnly.stdout, /Skipping pre-push checks/);
  assert.equal(readFileSync(calls, "utf8"), "");

  expectDefault("");
  expectDefault(update(docs, "0".repeat(40)));
  expectDefault(update("0".repeat(40), base));
  expectDefault(update(docs, "not-a-sha"));
  expectDefault(update(docs, "f".repeat(40)));
  expectDefault(update(base, docs));
  expectDefault(update(docs, base) + update(docs, "f".repeat(40)));
  expectDefault(update(docs, "f".repeat(40)), { MAKE_EXIT: "7" }, 7);

  git("mv", "docs/initial.md", "moved.md");
  git("commit", "-qm", "move out of docs");
  expectHint(update(git("rev-parse", "HEAD"), docs));

  mkdirSync(join(dir, "scripts"), { recursive: true });
  writeFileSync(
    join(dir, "scripts", "ux-review-workflow.test.mjs"),
    `import { execFileSync } from "node:child_process";
import { writeFileSync } from "node:fs";
process.chdir("scratch");
const git = (...args) => execFileSync("git", args);
git("init", "-q");
git("config", "user.name", "Scratch");
writeFileSync("sample", "1");
git("add", "sample");
`,
  );
  mkdirSync(join(dir, ".github", "workflows"), { recursive: true });
  writeFileSync(join(dir, ".github", "workflows", "demo.yml"), "name: demo\n");
  git("add", ".github/workflows/demo.yml");
  git("commit", "-qm", "workflow");
  const workflowPush = update(git("rev-parse", "HEAD"), git("rev-parse", "HEAD^"));
  writeFileSync(calls, "");
  mkdirSync(join(dir, "scratch"));
  const gitDir = join(dir, ".git");
  const index = join(gitDir, "index");
  const config = join(gitDir, "config");
  const originalIndex = readFileSync(index);
  const originalConfig = readFileSync(config);
  const workflow = run(workflowPush, { GIT_DIR: gitDir, GIT_INDEX_FILE: index });
  assert.ok(readFileSync(config).equals(originalConfig), "workflow changed parent config");
  assert.ok(readFileSync(index).equals(originalIndex), "workflow changed parent index");
  assert.equal(workflow.status, 0, workflow.stderr);
  assert.equal(readFileSync(calls, "utf8"), "ci-policy-check\n");
  assert.equal(git("-C", "scratch", "ls-files"), "sample");

  mkdirSync(join(dir, "internal", "platform", "database", "migrations"), { recursive: true });
  writeFileSync(join(dir, "internal", "platform", "database", "migrations", "000001_demo.sql"), "select 1;\n");
  git("add", "internal/platform/database/migrations/000001_demo.sql");
  git("commit", "-qm", "migration");
  const migrationPush = update(git("rev-parse", "HEAD"), git("rev-parse", "HEAD^"));
  expectRun(migrationPush, "migration-history-check migration-history-guard");
  const failed = run(migrationPush, { MAKE_EXIT: "7" });
  assert.equal(failed.status, 7);
});

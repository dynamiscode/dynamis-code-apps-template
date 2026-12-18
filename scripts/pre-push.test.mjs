import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const hook = fileURLToPath(new URL("../.githooks/pre-push", import.meta.url));

test("pre-push skips only known documentation-only updates", (t) => {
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
  writeFileSync(join(bin, "make"), '#!/bin/sh\nprintf "%s\\n" "$*" >> "$CALLS"\nexit "${MAKE_EXIT:-0}"\n');
  chmodSync(join(bin, "make"), 0o755);
  const update = (local, remote) => `refs/heads/main ${local} refs/heads/main ${remote}\n`;
  const run = (input, env = {}) => spawnSync("sh", [hook], {
    cwd: dir, input, encoding: "utf8",
    env: { ...process.env, PATH: `${bin}:${process.env.PATH}`, CALLS: calls, ...env },
  });
  const expectRun = (input, commands = "migration-history-check migration-history-guard generate-check scaffold-preflight-quick") => {
    writeFileSync(calls, "");
    const result = run(input);
    assert.equal(result.status, 0, result.stderr);
    assert.equal(readFileSync(calls, "utf8"), `${commands}\n`);
  };

  assert.match(run(update(docs, base)).stdout, /Skipping pre-push checks/);
  expectRun("");
  expectRun(update(docs, "0".repeat(40)));
  expectRun(update("0".repeat(40), base));
  expectRun(update(docs, "not-a-sha"));
  expectRun(update(docs, "f".repeat(40)));
  expectRun(update(base, docs));
  expectRun(update(docs, base) + update(docs, "f".repeat(40)));
  assert.equal(run(update(docs, "f".repeat(40)), { MAKE_EXIT: "7" }).status, 7);

  git("mv", "docs/initial.md", "moved.md");
  git("commit", "-qm", "move out of docs");
  expectRun(update(git("rev-parse", "HEAD"), docs));

  mkdirSync(join(dir, ".github", "workflows"), { recursive: true });
  writeFileSync(join(dir, ".github", "workflows", "demo.yml"), "name: demo\n");
  git("add", ".github/workflows/demo.yml");
  git("commit", "-qm", "workflow");
  expectRun(update(git("rev-parse", "HEAD"), git("rev-parse", "HEAD^")), "workflow-check");
});

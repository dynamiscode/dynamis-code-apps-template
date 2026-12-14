import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./change-check.mjs", import.meta.url));
const gitBinary = execFileSync("which", ["git"], { encoding: "utf8" }).trim();

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), "change-check-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const repo = join(root, "repo");
  const bin = join(root, "bin");
  const calls = join(root, "calls");
  mkdirSync(repo);
  mkdirSync(bin);
  writeFileSync(calls, "");
  const git = (...args) => execFileSync(gitBinary, args, { cwd: repo, stdio: "pipe", encoding: "utf8" }).trim();
  const put = (path, content = "change") => {
    const file = join(repo, path);
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, content);
  };
  const fake = (name, body) => {
    const file = join(bin, name);
    writeFileSync(file, `#!/bin/sh\n${body}\n`);
    chmodSync(file, 0o755);
  };
  fake("git", `if [ "$FAIL_GIT" = "$1" ]; then exit 9; fi\nexec '${gitBinary}' "$@"`);
  for (const name of ["make", "go", "docker"]) {
    fake(name, `printf '${name}' >> "$CALLS"\nprintf ' <%s>' "$@" >> "$CALLS"\nprintf '\\n' >> "$CALLS"\n[ "$FAIL_CHECK" != '${name}' ]`);
  }
  git("init", "-q");
  git("config", "user.email", "test@example.com");
  git("config", "user.name", "Test");
  put("internal/one/one.go", "package one\n");
  put("docs/old name.md", "before");
  git("add", ".");
  git("commit", "-qm", "base");
  const base = git("rev-parse", "HEAD");
  git("update-ref", "refs/remotes/origin/main", base);
  const run = (args = [], env = {}) => spawnSync(process.execPath, [script, ...args], {
    cwd: repo, encoding: "utf8", env: { ...process.env, PATH: `${bin}:${process.env.PATH}`, CALLS: calls, ...env },
  });
  return { repo, put, git, base, run, calls: () => readFileSync(calls, "utf8") };
}

test("unions staged, unstaged and untracked paths without splitting whitespace", (t) => {
  const f = fixture(t);
  f.put("internal/one/one.go", "package one\n// staged\n");
  f.git("add", "internal/one/one.go");
  f.put("internal/one/one.go", "package one\n// unstaged\n");
  f.put("frontend/a file.ts", "untracked");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /go <test> <\.\/internal\/one>/);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <browser-regression>/);
  assert.match(f.calls(), /make <accessibility-smoke>/);
  assert.match(f.calls(), /make <webmcp-smoke>/);
  assert.match(result.stdout, /merge-base with origin\/main/);
  assert.match(result.stdout, /Hosted CI is authoritative/);
});

test("default merge-base includes committed changes", (t) => {
  const f = fixture(t);
  f.put("frontend/committed.ts");
  f.git("add", ".");
  f.git("commit", "-qm", "stack");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <accessibility-smoke>/);
  assert.match(f.calls(), /make <webmcp-smoke>/);
});

test("frontend server changes select scaffold smoke", (t) => {
  const f = fixture(t);
  f.put("frontend/src/server/handler.ts");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <scaffold-smoke>/);
});

test("explicit base includes committed stack and renames and deletions retain both sides", (t) => {
  const f = fixture(t);
  f.git("mv", "docs/old name.md", "docs/new name.md");
  f.put("frontend/committed.ts", "committed");
  f.git("add", ".");
  f.git("commit", "-qm", "stack");
  const result = f.run(["--base", f.base]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <doc-links>/);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <browser-regression>/);
  assert.match(result.stdout, /Committed changes:/);
});

test("unknown rename and deleted Go package select broad checks", (t) => {
  const f = fixture(t);
  f.git("mv", "docs/old name.md", "unknown name.txt");
  f.git("rm", "internal/one/one.go");
  rmSync(join(f.repo, "internal/one"), { recursive: true, force: true });
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <-k> <ci-local>[\s\S]*make <-k> <browser-smoke>[\s\S]*make <scaffold-smoke>/);
  assert.match(result.stdout, /unknown name\.txt/);
});

test("rename from an unknown path still triggers broad fallback", (t) => {
  const f = fixture(t);
  f.put("mystery.txt");
  f.git("add", "mystery.txt");
  f.git("commit", "-qm", "unknown file");
  const base = f.git("rev-parse", "HEAD");
  f.git("mv", "mystery.txt", "docs/known.md");
  f.git("commit", "-qm", "rename");
  const result = f.run(["--base", base]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <-k> <ci-local>[\s\S]*make <-k> <browser-smoke>[\s\S]*make <scaffold-smoke>/);
});

test("changed lockfiles run an isolated Linux npm install and failures do not skip checks", (t) => {
  const f = fixture(t);
  f.put("frontend/package.json", "{}");
  f.put("frontend/package-lock.json", "{}");
  let result = f.run([], { FAIL_CHECK: "docker" });
  assert.notEqual(result.status, 0);
  assert.match(f.calls(), /docker <run> <--rm> <-i> <--platform> <linux\/amd64>/);
  assert.match(f.calls(), /make <frontend-check>/);
  result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /no workspace mount or credentials/);
  assert.match(f.calls(), /make <frontend-check>/);
});

test("reports multiple failed checks and continues with later checks", (t) => {
  const f = fixture(t);
  f.put("internal/one/one.go", "package one\n// changed\n");
  f.put("frontend/new.ts");
  const result = f.run([], { FAIL_CHECK: "make" });
  assert.notEqual(result.status, 0);
  assert.match(f.calls(), /make <frontend-check>[\s\S]*make <browser-regression>[\s\S]*make <accessibility-smoke>[\s\S]*make <webmcp-smoke>/);
  assert.match(result.stderr, /Failed checks:[\s\S]*make frontend-check[\s\S]*make browser-regression[\s\S]*make webmcp-smoke/);
});

test("starter changes select scaffold preflight", (t) => {
  const f = fixture(t);
  f.put("internal/scaffold/starter/base/frontend/a.ts", "change");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <scaffold-preflight-quick>/);
  assert.match(f.calls(), /make <scaffold-smoke>/);
  assert.match(f.calls(), /make <starter-webmcp-smoke>/);
});

test("invalid bases, git errors, and check failures fail closed", (t) => {
  const f = fixture(t);
  assert.notEqual(f.run(["--base", "not-a-revision"]).status, 0);
  assert.notEqual(f.run(["--base"]).status, 0);
  assert.notEqual(f.run([], { FAIL_GIT: "diff" }).status, 0);
  assert.notEqual(f.run([], { FAIL_GIT: "merge-base" }).status, 0);
  f.put("frontend/new.ts");
  assert.notEqual(f.run([], { FAIL_CHECK: "make" }).status, 0);
});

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

function assertNoHeavyChecks(calls) {
  assert.doesNotMatch(calls, /make <ci-local>/);
  assert.doesNotMatch(calls, /make <browser-smoke>/);
  assert.doesNotMatch(calls, /make <browser-regression>/);
  assert.doesNotMatch(calls, /make <accessibility-smoke>/);
  assert.doesNotMatch(calls, /make <webmcp-smoke>/);
  assert.doesNotMatch(calls, /make <scaffold-smoke>/);
  assert.doesNotMatch(calls, /make <starter-webmcp-smoke>/);
  assert.doesNotMatch(calls, /docker/);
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
  assert.match(f.calls(), /make <frontend-test>/);
  assertNoHeavyChecks(f.calls());
  assert.match(result.stdout, /merge-base with origin\/main/);
  assert.match(result.stdout, /Hosted CI is authoritative/);
});

test("default merge-base includes committed frontend changes", (t) => {
  const f = fixture(t);
  f.put("frontend/committed.ts");
  f.git("add", ".");
  f.git("commit", "-qm", "stack");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <frontend-test>/);
  assertNoHeavyChecks(f.calls());
});

test("documentation changes select only doc checks", (t) => {
  const f = fixture(t);
  f.put("docs/guide.md", "# Guide\n");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <doc-links>/);
  assert.match(f.calls(), /make <repo-reference-check>/);
  assert.doesNotMatch(f.calls(), /make <fast-check>/);
  assert.doesNotMatch(f.calls(), /make <frontend-check>/);
  assert.doesNotMatch(f.calls(), /go <test>/);
  assertNoHeavyChecks(f.calls());
});

test("ordinary Go changes run only their package tests", (t) => {
  const f = fixture(t);
  f.put("internal/one/one.go", "package one\n// changed\n");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.equal(f.calls(), "go <test> <./internal/one>\n");
});

test("frontend source changes run typecheck and frontend tests without heavy checks", (t) => {
  const f = fixture(t);
  f.put("frontend/src/server/handler.ts");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <frontend-test>/);
  assert.doesNotMatch(f.calls(), /scaffold-smoke/);
  assertNoHeavyChecks(f.calls());
});

test("lockfile changes skip Docker install and still run frontend checks", (t) => {
  const f = fixture(t);
  f.put("frontend/package-lock.json", "{}");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /skipping container dependency install/);
  assert.match(result.stdout, /full-check/);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <frontend-test>/);
  assertNoHeavyChecks(f.calls());
});

test("scaffold template and starter changes select only scaffold preflight", (t) => {
  for (const path of [
    "internal/scaffold/starter/base/frontend/a.ts",
    "internal/scaffold/starter/base/internal/appmodules/generated/activation_fixture_off.go",
  ]) {
    const f = fixture(t);
    f.put(path);
    const result = f.run();
    assert.equal(result.status, 0, result.stderr);
    assert.equal(f.calls(), "make <scaffold-preflight-quick>\n");
  }
});

test("Go scaffold package changes run their package tests", (t) => {
  const f = fixture(t);
  f.put("internal/scaffold/generate.go");
  f.put("cmd/scaffold/main.go");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.equal(f.calls(), "go <test> <./cmd/scaffold> <./internal/scaffold>\n");
});

test("rename retains docs checks and fast-fallbacks the unknown side", (t) => {
  const f = fixture(t);
  f.git("mv", "docs/old name.md", "unknown name.txt");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <doc-links>/);
  assert.match(f.calls(), /make <repo-reference-check>/);
  assert.match(f.calls(), /make <fast-check>/);
  assert.match(result.stdout, /Fast fallback for: "unknown name\.txt"/);
  assert.match(result.stdout, /run make full-check/);
  assertNoHeavyChecks(f.calls());
});

test("deleted Go package uses fast fallback instead of broad checks", (t) => {
  const f = fixture(t);
  f.git("rm", "internal/one/one.go");
  rmSync(join(f.repo, "internal/one"), { recursive: true, force: true });
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.equal(f.calls(), "make <fast-check>\n");
  assert.match(result.stdout, /Fast fallback for: "internal\/one\/one\.go"/);
  assert.match(result.stdout, /run make full-check/);
  assertNoHeavyChecks(f.calls());
});

test("explicit base includes committed stack and rename sides", (t) => {
  const f = fixture(t);
  f.git("mv", "docs/old name.md", "docs/new name.md");
  f.put("frontend/committed.ts", "committed");
  f.git("add", ".");
  f.git("commit", "-qm", "stack");
  const result = f.run(["--base", f.base]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <doc-links>/);
  assert.match(f.calls(), /make <frontend-check>/);
  assert.match(f.calls(), /make <frontend-test>/);
  assertNoHeavyChecks(f.calls());
  assert.match(result.stdout, /Committed changes:/);
});

test("rename from an unknown path still triggers fast fallback", (t) => {
  const f = fixture(t);
  f.put("mystery.txt");
  f.git("add", "mystery.txt");
  f.git("commit", "-qm", "unknown file");
  const base = f.git("rev-parse", "HEAD");
  f.git("mv", "mystery.txt", "docs/known.md");
  f.git("commit", "-qm", "rename");
  const result = f.run(["--base", base]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(f.calls(), /make <doc-links>/);
  assert.match(f.calls(), /make <fast-check>/);
  assert.match(result.stdout, /run make full-check/);
  assertNoHeavyChecks(f.calls());
});

test("unknown paths select fast fallback with a full-check hint", (t) => {
  const f = fixture(t);
  f.put("mystery.txt");
  const result = f.run();
  assert.equal(result.status, 0, result.stderr);
  assert.equal(f.calls(), "make <fast-check>\n");
  assert.match(result.stdout, /Fast fallback for: "mystery\.txt"/);
  assert.match(result.stdout, /run make full-check/);
  assertNoHeavyChecks(f.calls());
});

test("reports multiple failed checks and continues with later checks", (t) => {
  const f = fixture(t);
  f.put("frontend/new.ts");
  const result = f.run([], { FAIL_CHECK: "make" });
  assert.notEqual(result.status, 0);
  assert.match(f.calls(), /make <frontend-check>[\s\S]*make <frontend-test>/);
  assert.match(result.stderr, /Failed checks:[\s\S]*make frontend-check[\s\S]*make frontend-test/);
  assertNoHeavyChecks(f.calls());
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

test("unmerged conflicts fail closed before running checks", (t) => {
  const f = fixture(t);
  const branch = f.git("rev-parse", "--abbrev-ref", "HEAD");
  f.git("checkout", "-qb", "side");
  f.put("docs/old name.md", "theirs\n");
  f.git("commit", "-qam", "theirs");
  f.git("checkout", "-q", branch);
  f.put("docs/old name.md", "ours\n");
  f.git("commit", "-qam", "ours");
  const merge = spawnSync(gitBinary, ["merge", "side"], { cwd: f.repo, encoding: "utf8" });
  assert.notEqual(merge.status, 0);
  const result = f.run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Unmerged paths must be resolved before checking/);
  assert.equal(f.calls(), "");
});

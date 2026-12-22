import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));
const checker = fileURLToPath(new URL("./check-ci-policy.mjs", import.meta.url));

function fixture(t) {
  const dir = mkdtempSync(join(tmpdir(), "ci-policy-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  mkdirSync(join(dir, ".github"), { recursive: true });
  cpSync(join(repoRoot, ".github/workflows"), join(dir, ".github/workflows"), { recursive: true });
  mkdirSync(join(dir, "scripts"), { recursive: true });
  cpSync(join(repoRoot, "Makefile"), join(dir, "Makefile"));
  cpSync(join(repoRoot, "scripts/pre-pr-check.sh"), join(dir, "scripts/pre-pr-check.sh"));
  return dir;
}

function run(root) {
  return spawnSync(process.execPath, [checker, "--root", root], { encoding: "utf8" });
}

function appendWorkflow(root, file, content) {
  const path = join(root, ".github/workflows", file);
  writeFileSync(path, `${readFileSync(path, "utf8").trimEnd()}\n\n${content}`);
}

function replaceFile(root, file, find, replace) {
  const path = join(root, file);
  const text = readFileSync(path, "utf8");
  assert.ok(text.includes(find), `fixture missing ${find}`);
  writeFileSync(path, text.replace(find, replace));
}

test("current repository satisfies CI policy", () => {
  const first = run(repoRoot);
  assert.equal(first.status, 0, first.stderr);
  assert.match(first.stdout, /^CI policy checked\.$/m);
  const second = run(repoRoot);
  assert.equal(second.stdout, first.stdout);
});

test("rejects playwright install in fast workflow but allows it in a full workflow", (t) => {
  const fastRoot = fixture(t);
  appendWorkflow(
    fastRoot,
    "ci.yml",
    `  browser-fast:
    runs-on: ubuntu-24.04
    steps:
      - name: Install Playwright
        run: cd frontend && npx playwright install --with-deps chromium
`,
  );
  let result = run(fastRoot);
  assert.notEqual(result.status, 0);
  for (const expected of [".github/workflows/ci.yml", "browser-fast", "playwright", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }

  const gatedRoot = fixture(t);
  appendWorkflow(
    gatedRoot,
    "ci.yml",
    `  browser-gated:
    needs: [changes]
    if: needs.changes.outputs.full == 'true'
    runs-on: ubuntu-24.04
    steps:
      - run: cd frontend && npx playwright install --with-deps chromium
`,
  );
  result = run(gatedRoot);
  assert.equal(result.status, 0, result.stderr);

  const fullRoot = fixture(t);
  writeFileSync(
    join(fullRoot, ".github/workflows/full-tier.yml"),
    `name: Full CI
on:
  workflow_dispatch:
  schedule:
    - cron: '0 6 * * 1'
jobs:
  browser:
    runs-on: ubuntu-24.04
    steps:
      - name: Install Playwright
        run: cd frontend && npx playwright install --with-deps chromium
`,
  );
  result = run(fullRoot);
  assert.equal(result.status, 0, result.stderr);
});

test("rejects heavy jobs whose gate also allows ordinary pull requests", (t) => {
  const root = fixture(t);
  appendWorkflow(
    root,
    "ci.yml",
    `  browser-pr-or:
    needs: [changes]
    if: needs.changes.outputs.full == 'true' || github.event_name == 'pull_request'
    runs-on: ubuntu-24.04
    steps:
      - run: cd frontend && npx playwright install --with-deps chromium
`,
  );
  const result = run(root);
  assert.notEqual(result.status, 0);
  for (const expected of [".github/workflows/ci.yml", "browser-pr-or", "playwright", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }
});

test("rejects heavy commands and matrices in fast jobs", (t) => {
  const commandRoot = fixture(t);
  replaceFile(
    commandRoot,
    ".github/workflows/ci.yml",
    "        run: make fast-check",
    "        run: npx playwright install --with-deps chromium && make fast-check",
  );
  let result = run(commandRoot);
  assert.notEqual(result.status, 0);
  for (const expected of ["ci.yml", "job 'fast'", "playwright", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }

  const matrixRoot = fixture(t);
  appendWorkflow(
    matrixRoot,
    "ci.yml",
    `  matrix-fast:
    runs-on: ubuntu-24.04
    strategy:
      matrix:
        target: [a, b]
    steps:
      - run: echo ok
`,
  );
  result = run(matrixRoot);
  assert.notEqual(result.status, 0);
  for (const expected of ["ci.yml", "matrix-fast", "matrix", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }
});

test("rejects non-allowlisted automatic PR workflows and unrestricted heavy workflows", (t) => {
  const autoRoot = fixture(t);
  writeFileSync(
    join(autoRoot, ".github/workflows/auto-pr.yml"),
    `name: Auto PR
on:
  pull_request:
jobs:
  check:
    runs-on: ubuntu-24.04
    steps:
      - run: echo ok
`,
  );
  let result = run(autoRoot);
  assert.notEqual(result.status, 0);
  for (const expected of [".github/workflows/auto-pr.yml", "check", "non-allowlisted", "path tier"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }

  const heavyRoot = fixture(t);
  writeFileSync(
    join(heavyRoot, ".github/workflows/heavy.yml"),
    `name: Heavy
on:
  pull_request:
jobs:
  install:
    runs-on: ubuntu-24.04
    steps:
      - run: npx playwright install --with-deps chromium
`,
  );
  result = run(heavyRoot);
  assert.notEqual(result.status, 0);
  for (const expected of [".github/workflows/heavy.yml", "install", "playwright", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }
});

test("rejects heavy targets wired into fast-check, lint, and pre-pr", (t) => {
  const fastRoot = fixture(t);
  replaceFile(
    fastRoot,
    "Makefile",
    "fast-check: ci-policy-check lint fast-tests test-go build deps-check",
    "fast-check: ci-policy-check race lint fast-tests test-go build deps-check",
  );
  let result = run(fastRoot);
  assert.notEqual(result.status, 0);
  for (const expected of ["Makefile", "fast-check", "race", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }

  const lintRoot = fixture(t);
  replaceFile(
    lintRoot,
    "Makefile",
    "lint: ci-policy-check fmt-check",
    "lint: ci-policy-check workflow-check fmt-check",
  );
  result = run(lintRoot);
  assert.notEqual(result.status, 0);
  for (const expected of ["Makefile", "lint", "workflow-check", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }

  const prePrRoot = fixture(t);
  replaceFile(
    prePrRoot,
    "scripts/pre-pr-check.sh",
    'targets="lint fast-tests test-go build deps-check"',
    'targets="lint fast-tests browser-smoke test-go build deps-check"',
  );
  result = run(prePrRoot);
  assert.notEqual(result.status, 0);
  for (const expected of ["scripts/pre-pr-check.sh", "pre-pr", "browser-smoke", "path tier", "full workflow"]) {
    assert.ok(result.stderr.includes(expected), `missing ${expected} in:\n${result.stderr}`);
  }
});

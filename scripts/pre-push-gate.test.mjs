import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./pre-push-gate.mjs", import.meta.url));

function fixture(t) {
  const root = realpathSync(mkdtempSync(join(tmpdir(), "pre-push-gate-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const bin = join(root, "bin");
  const calls = join(root, "calls");
  mkdirSync(bin);
  mkdirSync(join(root, "frontend"));
  writeFileSync(calls, "");
  const tsc = join(root, "frontend", "node_modules", ".bin", "tsc");
  mkdirSync(join(root, "frontend", "node_modules", ".bin"), { recursive: true });
  writeFileSync(tsc, [
    "#!/bin/sh",
    `printf '%s' 'tsc' >> "$CALLS"`,
    `printf ' cwd=%s' "$PWD" >> "$CALLS"`,
    `for arg in "$@"; do printf ' arg=%s' "$arg" >> "$CALLS"; done`,
    `printf '\\n' >> "$CALLS"`,
    `if [ -n "\${FAIL_TSC}" ]; then exit "\${FAIL_TSC}"; fi`,
    "",
  ].join("\n"));
  chmodSync(tsc, 0o755);
  const fake = (name) => {
    const upper = name.toUpperCase();
    writeFileSync(join(bin, name), [
      "#!/bin/sh",
      `printf '%s' '${name}' >> "$CALLS"`,
      `printf ' cwd=%s' "$PWD" >> "$CALLS"`,
      `for arg in "$@"; do printf ' arg=%s' "$arg" >> "$CALLS"; done`,
      `printf '\\n' >> "$CALLS"`,
      `if [ -n "\${FAIL_${upper}}" ]; then exit "\${FAIL_${upper}}"; fi`,
      "",
    ].join("\n"));
    chmodSync(join(bin, name), 0o755);
  };
  fake("make");
  fake("bash");
  fake("node");
  const run = (input = "", args = [], env = {}) => {
    writeFileSync(calls, "");
    return spawnSync(process.execPath, [script, ...args], {
      cwd: root,
      input,
      encoding: "utf8",
      env: { ...process.env, PATH: `${bin}:${process.env.PATH}`, CALLS: calls, ...env },
    });
  };
  const lines = () => readFileSync(calls, "utf8").split("\n").filter(Boolean);
  return { root, tsc, run, lines };
}

test("skips documentation-only and empty updates", (t) => {
  const { run, lines } = fixture(t);
  for (const input of ["", "docs\n", "docs/guide.md\n", "docs/a.md\ndocs/b.md\n"]) {
    const result = run(input);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /Skipping pre-push checks/);
    assert.deepEqual(lines(), []);
  }
});

test("frontend changes run only local typecheck without downloading tools", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of ["frontend/src/routes/index.tsx", "frontend/package-lock.json"]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [
      `tsc cwd=${join(root, "frontend")} arg=--noEmit`,
    ]);
  }
});

test("missing local TypeScript fails with an offline frontend-deps message", (t) => {
  const { root, tsc, run, lines } = fixture(t);
  rmSync(tsc);
  const result = run("frontend/src/routes/index.tsx\n");
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /frontend\/node_modules\/\.bin\/tsc is missing/);
  assert.match(result.stderr, /make frontend-deps/);
  assert.doesNotMatch(result.stderr, /npx/i);
  assert.deepEqual(lines(), []);
});

test("API, contract and generated changes run only generate-check", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of [
    "api/private-ui-openapi.json",
    "api/modules/catalog.json",
    "api/contract.gen.go",
    "internal/mcpserver/testdata/clients-tools-v1.json",
  ]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`make cwd=${root} arg=generate-check`]);
  }
});

test("migration and database changes run only migration checks", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of [
    "internal/platform/database/migrations/000001_initial.sql",
    "internal/platform/database/migrate.go",
    "internal/appmodules/core/migrations/migrations/000002_second.sql",
    "scripts/check-migration-history.sh",
  ]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [
      `make cwd=${root} arg=migration-history-check arg=migration-history-guard`,
    ]);
  }
});

test("scaffold and starter changes run only scaffold preflight", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of [
    "internal/scaffold/generate.go",
    "internal/scaffold/starter/base/frontend/src/app.tsx",
    "cmd/scaffold/main.go",
  ]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`make cwd=${root} arg=scaffold-preflight-quick`]);
  }
});

test("CI path filter changes run its regression test", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of ["scripts/ci-paths.sh", "scripts/test-ci-paths.sh"]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`bash cwd=${root} arg=scripts/test-ci-paths.sh`]);
  }
});

test("unions applicable checks and runs each once", (t) => {
  const { root, run, lines } = fixture(t);
  const result = run([
    "frontend/src/routes/index.tsx",
    "frontend/src/server/private-ui-schema.d.ts",
    "api/openapi.json",
    "internal/platform/database/migrations/000001_initial.sql",
    "internal/scaffold/generate.go",
    "scripts/ci-paths.sh",
  ].join("\n") + "\n");
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(lines(), [
    `tsc cwd=${join(root, "frontend")} arg=--noEmit`,
    `make cwd=${root} arg=generate-check`,
    `make cwd=${root} arg=migration-history-check arg=migration-history-guard`,
    `make cwd=${root} arg=scaffold-preflight-quick`,
    `bash cwd=${root} arg=scripts/test-ci-paths.sh`,
  ]);
});

test("workflow changes run CI policy and UX workflow tests", (t) => {
  const { root, run, lines } = fixture(t);
  const result = run(".github/workflows/ci.yml\n");
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=ci-policy-check`,
    `node cwd=${root} arg=--test arg=scripts/ux-review-workflow.test.mjs`,
  ]);
});

test("ordinary Go, script, secret-sensitive and unknown paths run no checks", (t) => {
  const { run, lines } = fixture(t);
  for (const input of [
    "internal/appmodules/root/root.go\n",
    "scripts/example.test.mjs\n",
    ".gitleaks.toml\n",
    ".env.example\n",
    "moved.md\n",
    "tooling/new-config.toml\n",
  ]) {
    const result = run(input);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /No path-specific pre-push checks selected/);
    assert.match(result.stdout, /make full-check/);
    assert.deepEqual(lines(), []);
  }
  const invalid = run("", ["--bogus"]);
  assert.equal(invalid.status, 2);
  assert.match(invalid.stderr, /Usage:/);
  assert.deepEqual(lines(), []);
});

test("--default runs only offline required fallback checks", (t) => {
  const { root, run, lines } = fixture(t);
  const result = run("", ["--default"]);
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=migration-history-check arg=migration-history-guard arg=generate-check arg=scaffold-preflight-quick`,
  ]);
  assert.doesNotMatch(
    `${result.stdout}\n${result.stderr}`,
    /\b(?:workflow-check|secret-check|vuln-check|actionlint|gitleaks|npx|npm ci|playwright|postgres|browser|scaffold-smoke)\b/i,
  );

  const failed = run("", ["--default"], { FAIL_MAKE: "7" });
  assert.equal(failed.status, 7);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=migration-history-check arg=migration-history-guard arg=generate-check arg=scaffold-preflight-quick`,
  ]);
});

test("runs every selected check and preserves the failing status", (t) => {
  const { root, run, lines } = fixture(t);
  const result = run("internal/platform/database/migrations/000001_initial.sql\napi/openapi.json\n", [], { FAIL_MAKE: "7" });
  assert.equal(result.status, 7);
  assert.match(result.stderr, /Failed pre-push checks/);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=generate-check`,
    `make cwd=${root} arg=migration-history-check arg=migration-history-guard`,
  ]);

  const frontend = run("frontend/src/routes/index.tsx\napi/openapi.json\n", [], { FAIL_TSC: "4" });
  assert.equal(frontend.status, 4);
  assert.deepEqual(lines(), [
    `tsc cwd=${join(root, "frontend")} arg=--noEmit`,
    `make cwd=${root} arg=generate-check`,
  ]);
});

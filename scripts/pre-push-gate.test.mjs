import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const script = fileURLToPath(new URL("./pre-push-gate.mjs", import.meta.url));
const DEFAULT_MAKE = "arg=migration-history-check arg=migration-history-guard arg=generate-check arg=scaffold-preflight-quick";

function fixture(t) {
  const root = realpathSync(mkdtempSync(join(tmpdir(), "pre-push-gate-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const bin = join(root, "bin");
  const calls = join(root, "calls");
  mkdirSync(bin);
  mkdirSync(join(root, "frontend"));
  writeFileSync(calls, "");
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
  fake("npx");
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
  return { root, run, lines };
}

test("skips documentation-only and empty updates", (t) => {
  const { run, lines } = fixture(t);
  for (const input of ["", "docs/guide.md\n", "docs/a.md\ndocs/b.md\n"]) {
    const result = run(input);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /Skipping pre-push checks/);
    assert.deepEqual(lines(), []);
  }
});

test("workflow changes run only workflow-check", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of [".github/workflows/ci.yml", "scripts/check-action-pins.sh"]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`make cwd=${root} arg=workflow-check`]);
  }
});

test("frontend and OpenAPI changes run tsc in frontend plus generated checks", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of ["frontend/src/routes/index.tsx", "api/private-ui-openapi.json", "api/modules/catalog.json"]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [
      `npx cwd=${join(root, "frontend")} arg=tsc arg=--noEmit`,
      `make cwd=${root} arg=generate-check`,
    ]);
  }
});

test("test and secret-sensitive changes run secret-check", (t) => {
  const { root, run, lines } = fixture(t);
  for (const path of ["scripts/example.test.mjs", ".gitleaks.toml", ".env.example"]) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`make cwd=${root} arg=secret-check`]);
  }
});

test("Go, scaffold and migration changes run the existing default checks", (t) => {
  const { root, run, lines } = fixture(t);
  const paths = [
    "internal/appmodules/root/root.go",
    "internal/scaffold/generate.go",
    "internal/scaffold/starter/base/go.mod.tmpl",
    "cmd/scaffold/main.go",
    "internal/platform/database/migrations/000001_initial.sql",
  ];
  for (const path of paths) {
    const result = run(`${path}\n`);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`make cwd=${root} ${DEFAULT_MAKE}`]);
  }
});

test("unions classes and runs generated checks once", (t) => {
  const { root, run, lines } = fixture(t);
  const mixed = run([
    "frontend/src/routes/index.tsx",
    "scripts/example.test.mjs",
    ".github/workflows/ci.yml",
  ].join("\n") + "\n");
  assert.equal(mixed.status, 0, mixed.stderr);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=workflow-check`,
    `npx cwd=${join(root, "frontend")} arg=tsc arg=--noEmit`,
    `make cwd=${root} arg=secret-check`,
    `make cwd=${root} arg=generate-check`,
  ]);

  const frontendAndShared = run("frontend/src/routes/index.tsx\ninternal/appmodules/root/root.go\n");
  assert.equal(frontendAndShared.status, 0, frontendAndShared.stderr);
  assert.deepEqual(lines(), [
    `npx cwd=${join(root, "frontend")} arg=tsc arg=--noEmit`,
    `make cwd=${root} ${DEFAULT_MAKE}`,
  ]);

  const goTest = run("internal/intake/token_test.go\n");
  assert.equal(goTest.status, 0, goTest.stderr);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=secret-check`,
    `make cwd=${root} ${DEFAULT_MAKE}`,
  ]);
});

test("unknown paths and --default run the existing default checks", (t) => {
  const { root, run, lines } = fixture(t);
  for (const [input, args] of [["moved.md\n", []], ["", ["--default"]], ["docs/guide.md\n", ["--default"]]]) {
    const result = run(input, args);
    assert.equal(result.status, 0, result.stderr);
    assert.deepEqual(lines(), [`make cwd=${root} ${DEFAULT_MAKE}`]);
  }
  const invalid = run("", ["--bogus"]);
  assert.equal(invalid.status, 2);
  assert.match(invalid.stderr, /Usage:/);
  assert.deepEqual(lines(), []);
});

test("runs every selected check and preserves the failing status", (t) => {
  const { root, run, lines } = fixture(t);
  const result = run(".github/workflows/ci.yml\nscripts/example.test.mjs\n", [], { FAIL_MAKE: "7" });
  assert.equal(result.status, 7);
  assert.match(result.stderr, /Failed pre-push checks/);
  assert.deepEqual(lines(), [
    `make cwd=${root} arg=workflow-check`,
    `make cwd=${root} arg=secret-check`,
  ]);

  const frontend = run("frontend/src/routes/index.tsx\n", [], { FAIL_NPX: "4" });
  assert.equal(frontend.status, 4);
  assert.deepEqual(lines(), [
    `npx cwd=${join(root, "frontend")} arg=tsc arg=--noEmit`,
    `make cwd=${root} arg=generate-check`,
  ]);
});

import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import { findUnwiredTests } from "./check-test-wiring.mjs";

function fixture(t, { makefile = "", testScript = "find src -name '*.test.*'", ci = "" } = {}) {
  const root = mkdtempSync(path.join(tmpdir(), "test-wiring-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const put = (file, content = "") => {
    const full = path.join(root, file);
    mkdirSync(path.dirname(full), { recursive: true });
    writeFileSync(full, content);
  };
  put("Makefile", makefile);
  put("frontend/package.json", JSON.stringify({ scripts: { test: testScript } }));
  put(".github/workflows/ci.yml", ci);
  return { root, put };
}

test("accepts frontend/src discovery and explicitly wired root tests", (t) => {
  const f = fixture(t, {
    makefile: [
      "SCRIPT_TESTS := scripts/variable.test.mjs # explicit test list",
      "check:",
      "\t@node --test $(SCRIPT_TESTS) 'scripts/hash#name.test.mjs' \\",
      "\t\tscripts/example.test.mjs # direct test",
      "browser: ; cd frontend && node --test ssr-regression.test.mjs",
    ].join("\n"),
    ci: "jobs:\n  browser-regression:\n    strategy:\n      matrix:\n        include:\n          - name: root\n            target: 'ssr-regression.test.mjs' # root shard\n",
  });
  f.put("frontend/src/a.test.mjs");
  f.put("scripts/example.test.mjs");
  f.put("scripts/hash#name.test.mjs");
  f.put("scripts/variable.test.mjs");
  f.put("frontend/ssr-regression.test.mjs");
  assert.deepEqual(findUnwiredTests(f.root), []);
});

test("rejects a frontend/src test when discovery lacks find src", (t) => {
  const f = fixture(t, { testScript: "node --test src/a.test.mjs" });
  f.put("frontend/src/a.test.mjs");
  const errors = findUnwiredTests(f.root);
  assert.equal(errors.length, 1);
  assert.match(errors[0], /not discovered by frontend\/package\.json scripts\.test/);
});

test("rejects frontend discovery mentioned only in the test script's shell comment", (t) => {
  const f = fixture(t, { testScript: "node --test src/a.test.mjs # find src -name '*.test.*'" });
  f.put("frontend/src/a.test.mjs");
  assert.deepEqual(findUnwiredTests(f.root), [
    "frontend/src/a.test.mjs: frontend/src tests are not discovered by frontend/package.json scripts.test",
  ]);
});

test("rejects test references in Makefile comments", (t) => {
  const f = fixture(t, {
    makefile: [
      "# node --test scripts/standalone.test.mjs",
      "# no wiring \\",
      "\tnode --test scripts/continued.test.mjs",
      "SCRIPT_TESTS :=# scripts/assignment.test.mjs",
      "check:",
      "\t@# node --test scripts/recipe.test.mjs",
      "\tnode --test $(SCRIPT_TESTS) # scripts/inline.test.mjs",
    ].join("\n"),
  });
  const files = ["assignment", "continued", "inline", "recipe", "standalone"]
    .map((name) => `scripts/${name}.test.mjs`);
  for (const file of files) f.put(file);
  assert.deepEqual(findUnwiredTests(f.root), files.map(
    (file) => `${file}: not referenced by Makefile; wire it into a check target`,
  ));
});

test("rejects a script test absent from the Makefile", (t) => {
  const f = fixture(t);
  f.put("scripts/orphan.test.mjs");
  assert.deepEqual(findUnwiredTests(f.root), ["scripts/orphan.test.mjs: not referenced by Makefile; wire it into a check target"]);
});

test("rejects browser shard references in workflow comments", (t) => {
  const f = fixture(t, {
    makefile: "browser-regression:\n\tcd frontend && node --test ssr-regression-standalone.test.mjs ssr-regression-inline.test.mjs\n",
    ci: [
      "jobs:",
      "  browser-regression:",
      "    strategy:",
      "      matrix:",
      "        include:",
      "          - name: root",
      "            # target: ssr-regression-standalone.test.mjs",
      "            target: ssr-regression.test.mjs # ssr-regression-inline.test.mjs",
    ].join("\n"),
  });
  const files = ["inline", "standalone"].map((name) => `frontend/ssr-regression-${name}.test.mjs`);
  for (const file of files) f.put(file);
  assert.deepEqual(findUnwiredTests(f.root), files.map(
    (file) => `${file}: not listed in .github/workflows/ci.yml browser-regression shards`,
  ));
});

test("rejects a browser regression file missing from the CI shard matrix", (t) => {
  const f = fixture(t, { makefile: "browser-regression:\n\tnode --test ssr-regression-new.test.mjs\n" });
  f.put("frontend/ssr-regression-new.test.mjs");
  const errors = findUnwiredTests(f.root);
  assert.equal(errors.length, 1);
  assert.match(errors[0], /not listed in \.github\/workflows\/ci\.yml browser-regression shards/);
});

test("rejects a non-regression SSR browser file missing from the CI shard matrix", (t) => {
  const f = fixture(t, { makefile: "browser-regression:\n\tnode --test ssr-reconciliation-safety.test.mjs\n" });
  f.put("frontend/ssr-reconciliation-safety.test.mjs");
  assert.deepEqual(findUnwiredTests(f.root), [
    "frontend/ssr-reconciliation-safety.test.mjs: not listed in .github/workflows/ci.yml browser-regression shards",
  ]);
});

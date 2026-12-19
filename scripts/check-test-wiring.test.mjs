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
    makefile: "check:\n\tnode --test scripts/example.test.mjs\n\nbrowser:\n\tnode --test ssr-regression.test.mjs\n",
    ci: "target: ssr-regression.test.mjs\n",
  });
  f.put("frontend/src/a.test.mjs");
  f.put("scripts/example.test.mjs");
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

test("rejects a script test absent from the Makefile", (t) => {
  const f = fixture(t);
  f.put("scripts/orphan.test.mjs");
  assert.deepEqual(findUnwiredTests(f.root), ["scripts/orphan.test.mjs: not referenced by Makefile; wire it into a check target"]);
});

test("rejects a browser regression file missing from the CI shard matrix", (t) => {
  const f = fixture(t, { makefile: "browser-regression:\n\tnode --test ssr-regression-new.test.mjs\n" });
  f.put("frontend/ssr-regression-new.test.mjs");
  const errors = findUnwiredTests(f.root);
  assert.equal(errors.length, 1);
  assert.match(errors[0], /not listed in \.github\/workflows\/ci\.yml browser-regression shards/);
});

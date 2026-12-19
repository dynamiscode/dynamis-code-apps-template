import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import { findMissingReferences } from "./check-repo-references.mjs";

function fixture(t) {
  const root = mkdtempSync(path.join(tmpdir(), "repo-reference-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(path.join(root, "cmd/server"), { recursive: true });
  mkdirSync(path.join(root, "cmd/scaffold"), { recursive: true });
  mkdirSync(path.join(root, "scripts"), { recursive: true });
  mkdirSync(path.join(root, "frontend/src"), { recursive: true });
  mkdirSync(path.join(root, "docs"), { recursive: true });
  writeFileSync(path.join(root, "scripts/existing.sh"), "#!/bin/sh\n");
  writeFileSync(path.join(root, "frontend/package.json"), "{}");
  writeFileSync(path.join(root, "frontend/src/app.tsx"), "export {};\n");
  writeFileSync(path.join(root, "AGENTS.md"), "Run `node scripts/existing.sh` and check `frontend/package.json`.\n");
  return { root, write: (file, content) => writeFileSync(path.join(root, file), content) };
}

test("accepts existing literal and alternation references", (t) => {
  const f = fixture(t);
  f.write("docs/guide.md", "Run `go run ./cmd/server`, `go run ./cmd/scaffold`, and `node scripts/existing.sh`.\n");
  f.write("scripts/check.mjs", "const paths = /^(cmd\\/(server|scaffold)\\/|frontend\\/src\\/)/;\n");
  assert.deepEqual(findMissingReferences(f.root), []);
});

test("rejects missing command, script, and frontend paths", (t) => {
  const f = fixture(t);
  f.write("docs/guide.md", "Run `go run ./cmd/old` and `sh scripts/gone.sh`; edit `frontend/src/missing.tsx`.\n");
  const errors = findMissingReferences(f.root);
  assert.equal(errors.length, 3);
  assert.match(errors.join("\n"), /docs\/guide\.md:1: missing repository path cmd\/old/);
  assert.match(errors.join("\n"), /missing repository path scripts\/gone\.sh/);
  assert.match(errors.join("\n"), /missing repository path frontend\/src\/missing\.tsx/);
});

test("rejects a stale name inside a regex command alternation", (t) => {
  const f = fixture(t);
  f.write("scripts/check.mjs", "const paths = /^(cmd\\/(server|browsersmoke)\\/)/;\n");
  assert.deepEqual(findMissingReferences(f.root), ["scripts/check.mjs:1: missing repository path cmd/browsersmoke"]);
});

test("ignores generated and placeholder frontend paths", (t) => {
  const f = fixture(t);
  f.write("docs/guide.md", "Dependencies live in `frontend/node_modules/x`, output in `frontend/.output/x`, and `<name>` is a placeholder.\n");
  assert.deepEqual(findMissingReferences(f.root), []);
});

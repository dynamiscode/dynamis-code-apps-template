import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
import test from "node:test";

const checker = fileURLToPath(new URL("./check-doc-link-anchors.mjs", import.meta.url));

test("accepts heading, duplicate, and HTML anchors", () => {
  const root = fixture();
  try {
    writeFileSync(path.join(root, "README.md"), [
      "# Home",
      "[heading](page.md#hello-world)",
      "[duplicate](page.md#repeat-1)",
      "[inline HTML](page.md#visible-title)",
      "[malformed opener](page.md#script)",
      "[HTML id](page.md#explicit-anchor)",
      "[same page](#home)",
      "[external](https://example.com/page#external)",
    ].join("\n"));
    writeFileSync(path.join(root, "page.md"), [
      "# Home",
      "## Hello, world!",
      "## Repeat",
      "## Repeat",
      '## <span title="> ignored">Visible title</span>',
      "## [<script](1)",
      '<span id="explicit-anchor"></span>',
    ].join("\n"));

    const result = runChecker(root);
    assert.equal(result.status, 0, result.stderr);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("rejects a missing Markdown anchor", () => {
  const root = fixture();
  try {
    writeFileSync(path.join(root, "README.md"), "[missing](page.md#not-there)\n");
    writeFileSync(path.join(root, "page.md"), "# Existing section\n");

    const result = runChecker(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /broken Markdown anchor: README\.md -> page\.md#not-there/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("ignores nested dependency documentation", () => {
  const root = fixture();
  try {
    const dependency = path.join(root, "frontend", "node_modules", "example");
    mkdirSync(dependency, { recursive: true });
    writeFileSync(path.join(root, "README.md"), "# Project\n");
    writeFileSync(path.join(dependency, "README.md"), "[missing](missing.md)\n");
    const shell = fileURLToPath(new URL("./check-doc-links.sh", import.meta.url));
    const result = spawnSync("sh", [shell], { cwd: root, encoding: "utf8" });
    assert.equal(result.status, 0, result.stderr);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

function fixture() {
  return mkdtempSync(path.join(tmpdir(), "doc-link-anchors-"));
}

function runChecker(root) {
  return spawnSync(process.execPath, [checker, root], { encoding: "utf8" });
}

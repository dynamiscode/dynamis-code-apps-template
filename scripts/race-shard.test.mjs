import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

test("remaining shard runs new profiles and skips separately sharded profiles", (t) => {
  const workflow = readFileSync(new URL("../.github/workflows/ci.yml", import.meta.url), "utf8");
  const match = workflow.match(/-skip '(\^TestGenerateCatalogProfile\/[^']+)' \.\/cmd\/template-init/);
  assert.ok(match);
  const dir = mkdtempSync(join(tmpdir(), "race-shard-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  writeFileSync(join(dir, "go.mod"), "module example.test/shard\n\ngo 1.24\n");
  writeFileSync(join(dir, "shard_test.go"), `package shard
import "testing"
func TestGenerateCatalogProfile(t *testing.T) {
  for _, name := range []string{"omitted", "included", "clients", "both", "new-profile"} {
    t.Run(name, func(t *testing.T) {})
  }
}
func TestOther(t *testing.T) {}
`);
  const output = execFileSync("go", ["test", "-v", "-skip", match[1], "."], { cwd: dir, encoding: "utf8" });
  assert.match(output, /=== RUN   TestGenerateCatalogProfile\/new-profile/);
  assert.match(output, /=== RUN   TestOther/);
  for (const name of ["omitted", "included", "clients", "both"]) {
    assert.doesNotMatch(output, new RegExp(`=== RUN   TestGenerateCatalogProfile/${name}\\n`));
  }
});

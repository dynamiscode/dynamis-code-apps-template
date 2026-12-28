import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import test from "node:test";

const checker = fileURLToPath(new URL("./check-review-images.mjs", import.meta.url));

test("rejects tracked evidence even when referenced, allowing local captures and app assets", (t) => {
  const root = mkdtempSync(path.join(tmpdir(), "tracked-images-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const git = (...args) => {
    const result = spawnSync("git", args, { cwd: root, encoding: "utf8" });
    assert.equal(result.status, 0, result.stderr);
  };
  git("init", "-q");
  const captures = ["ux-evidence/old/a.PNG", "docs/ux-evidence/b.avif", "docs/evidence/c.webp", "docs/reviews/d.svg"];
  captures.push("docs/ux-tasks.md", "docs/ux-review-810.md", "docs/pr-42-evidence.md", "ux-evidence/money/README.md");
  captures.push("ux-evidence/session/evidence.md", "docs/evidence/review.md");
  captures.push("ux-evidence/session/results.JSON", "docs/reviews/run.log");
  const assets = ["frontend/public/icon.png", "frontend/.storybook/visual-baselines/page.png",
    "docs/design/review.md", "docs/design/interaction.md", "ux-evidence/README.md"];
  for (const name of [...captures, ...assets]) {
    mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
    writeFileSync(path.join(root, name), name);
  }
  writeFileSync(path.join(root, "README.md"), captures.map(name => "[view](" + name + ")").join("\n"));
  const run = () => spawnSync(process.execPath, [checker, root], { encoding: "utf8" });
  git("add", ...assets);
  assert.equal(run().status, 0);
  const commit = () => git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture");
  commit();
  git("add", "-f", ...captures);
  const result = run();
  assert.equal(result.status, 1);
  for (const name of captures) assert.ok(result.stderr.includes(name), result.stderr);
  commit();
  const pr = spawnSync(process.execPath, [checker, root, "--pr-merge"], { encoding: "utf8" });
  assert.equal(pr.status, 1);
  for (const name of captures) assert.ok(pr.stderr.includes(name), pr.stderr);
  git("rm", "-q", ...captures);
  assert.equal(run().status, 0);
});

test("rejects unreferenced review images and reports duplicates", () => {
  const root = mkdtempSync(path.join(tmpdir(), "review-images-"));
  try {
    mkdirSync(path.join(root, "docs/reviews"), { recursive: true });
    writeFileSync(path.join(root, "docs/reviews/a.png"), "same");
    writeFileSync(path.join(root, "docs/reviews/b.png"), "same");
    writeFileSync(path.join(root, "docs/reviews/review.md"), "[before](a.png)\n");
    const result = spawnSync(process.execPath, [checker, root], { encoding: "utf8" });
    assert.equal(result.status, 1);
    assert.match(result.stderr, /unreferenced review image: docs\/reviews\/b.png/);
    assert.match(result.stderr, /duplicate review images: docs\/reviews\/a.png, docs\/reviews\/b.png/);
    writeFileSync(path.join(root, "docs/reviews/review.md"), "[before](a.png) [after](b.png)\n");
    const referenced = spawnSync(process.execPath, [checker, root], { encoding: "utf8" });
    assert.equal(referenced.status, 0, referenced.stderr);
    assert.match(referenced.stderr, /duplicate review images/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("recognizes Markdown references and HTML images, excluding fenced examples", () => {
  const root = mkdtempSync(path.join(tmpdir(), "review-images-"));
  try {
    mkdirSync(path.join(root, "docs/reviews"), { recursive: true });
    for (const name of ["a.png", "b.png", "c.png", "orphan.png"]) {
      writeFileSync(path.join(root, "docs/reviews", name), name);
    }
    writeFileSync(path.join(root, "README.md"), "[root](docs/reviews/a.png)\n");
    writeFileSync(path.join(root, "docs/reviews/review.md"), [
      "![picture][view]", "[view]: b.png", '<img src="c.png">',
      "```md", "[example](orphan.png)", "```",
    ].join("\n"));
    const result = spawnSync(process.execPath, [checker, root], { encoding: "utf8" });
    assert.equal(result.status, 1);
    assert.match(result.stderr, /unreferenced review image: docs\/reviews\/orphan.png/);
    assert.doesNotMatch(result.stderr, /unreferenced review image: docs\/reviews\/(a|b|c).png/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

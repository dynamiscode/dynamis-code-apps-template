import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";
import { decodePng, diffImages, encodePng } from "./visual-regression.mjs";

const script = fileURLToPath(new URL("./visual-regression.mjs", import.meta.url));
const blank = (width, height, [r, g, b, a] = [10, 20, 30, 255]) => {
  const data = new Uint8Array(width * height * 4);
  for (let i = 0; i < width * height; i++) data.set([r, g, b, a], i * 4);
  return { width, height, data };
};

test("png roundtrip preserves pixels", () => {
  const img = blank(4, 3);
  img.data.set([255, 0, 128, 64], 4); // second pixel differs
  const decoded = decodePng(encodePng(img));
  assert.deepEqual([...decoded.data], [...img.data]);
  assert.equal(decoded.width, 4);
  assert.equal(decoded.height, 3);
});

test("diff ignores sub-threshold noise and counts a real break", () => {
  const base = blank(4, 1);
  const noisy = blank(4, 1);
  noisy.data[0] += 8; // below default threshold 16
  assert.equal(diffImages(noisy, base, 16).diffPixels, 0);
  const broken = blank(4, 1);
  broken.data[1] += 100; // one channel of one pixel changes hard
  const result = diffImages(broken, base, 16);
  assert.equal(result.diffPixels, 1);
  assert.equal(result.ratio, 0.25);
});

test("diff reports dimension mismatch", () => {
  assert.equal(diffImages(blank(2, 2), blank(3, 2), 16).dimensionMismatch, true);
});

test("fails clearly when the server is down", (t) => {
  const dir = mkdtempSync(path.join(tmpdir(), "visual-test-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const result = spawnSync(process.execPath, [script], {
    encoding: "utf8",
    timeout: 20000,
    env: { ...process.env, UI_VISUAL_BASE_URL: "http://127.0.0.1:59999", UI_VISUAL_BASELINE_DIR: dir },
  });
  assert.equal(result.status, 2);
  assert.match(result.stderr, /server not reachable at http:\/\/127\.0\.0\.1:59999/);
});

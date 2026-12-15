// Visual regression check (P19): screenshot fixed routes in headless Chrome
// with Playwright and diff against stored baselines.
//
// Baselines live OUTSIDE the repo (/tmp/ui-visual-baseline by default) so
// PNG churn never dirties the tree; CI/teams that want tracked baselines can
// point UI_VISUAL_BASELINE_DIR at a repo directory explicitly.
//
// Usage:
//   node scripts/visual-regression.mjs [--update]
//   UI_VISUAL_BASE_URL=http://127.0.0.1:58190 A11Y_EMAIL=... A11Y_PASSWORD=... \
//     node scripts/visual-regression.mjs          # check against baselines
//   node scripts/visual-regression.mjs --update   # (re)write baselines
//
// Env: UI_VISUAL_BASE_URL (default http://127.0.0.1:58190), CHROME_PATH,
// UI_VISUAL_BASELINE_DIR (default /tmp/ui-visual-baseline),
// UI_VISUAL_PIXEL_THRESHOLD (per-channel 0-255, default 16),
// UI_VISUAL_MAX_DIFF_RATIO (default 0.001 = 0.1% of pixels).
// Without A11Y_EMAIL/A11Y_PASSWORD only the public /login route is captured;
// clients/settings are reported as SKIPPED, never silently faked.
// Exit: 0 all compared routes within threshold, 1 diff/missing baseline,
// 2 server/browser/config error.
import { deflateSync, inflateSync } from "node:zlib";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { launchBrowser, VIEWPORT, settle, fixedRoutes, signIn, assertServerUp } from "./browser-utils.mjs";

// --- PNG codec (dependency-free: node:zlib inflate/deflate + own unfilter) ---
// Supports 8-bit non-interlaced gray/gray+alpha/RGB/RGBA/palette, which is
// what Chrome screenshots emit. Anything else fails loudly.
const CRC_TABLE = (() => {
  const table = new Int32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c;
  }
  return table;
})();

function crc32(buf) {
  let c = 0xffffffff;
  for (let i = 0; i < buf.length; i++) c = CRC_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function pngChunk(type, data) {
  const out = Buffer.alloc(12 + data.length);
  out.writeUInt32BE(data.length, 0);
  out.write(type, 4, "ascii");
  data.copy(out, 8);
  out.writeUInt32BE(crc32(out.subarray(4, 8 + data.length)), 8 + data.length);
  return out;
}

export function encodePng({ width, height, data }) {
  const raw = Buffer.alloc(height * (1 + width * 4));
  for (let y = 0; y < height; y++) {
    Buffer.from(data.buffer, data.byteOffset + y * width * 4, width * 4).copy(raw, y * (1 + width * 4) + 1);
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  return Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    pngChunk("IHDR", ihdr),
    pngChunk("IDAT", deflateSync(raw, { level: 6 })),
    pngChunk("IEND", Buffer.alloc(0)),
  ]);
}

export function decodePng(buffer) {
  if (!Buffer.isBuffer(buffer) || buffer.length < 8 || buffer.readUInt32BE(0) !== 0x89504e47) {
    throw new Error("not a PNG file");
  }
  let width, height, bitDepth, colorType, interlace;
  let palette = null;
  const idat = [];
  for (let off = 8; off + 8 <= buffer.length; ) {
    const len = buffer.readUInt32BE(off);
    const type = buffer.toString("ascii", off + 4, off + 8);
    const data = buffer.subarray(off + 8, off + 8 + len);
    if (type === "IHDR") {
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
      bitDepth = data[8];
      colorType = data[9];
      interlace = data[12];
    } else if (type === "PLTE") {
      palette = data;
    } else if (type === "IDAT") {
      idat.push(data);
    } else if (type === "IEND") {
      break;
    }
    off += 12 + len;
  }
  if (bitDepth !== 8 || interlace !== 0) {
    throw new Error(`unsupported PNG (bitDepth=${bitDepth}, interlace=${interlace}); only 8-bit non-interlaced screenshots are supported`);
  }
  const channels = { 0: 1, 2: 3, 3: 1, 4: 2, 6: 4 }[colorType];
  if (!channels) throw new Error(`unsupported PNG color type ${colorType}`);
  const raw = inflateSync(Buffer.concat(idat));
  const stride = width * channels;
  const rows = [];
  let prev = new Uint8Array(stride);
  for (let y = 0; y < height; y++) {
    const rowStart = y * (stride + 1);
    const filter = raw[rowStart];
    const row = Uint8Array.from(raw.subarray(rowStart + 1, rowStart + 1 + stride));
    for (let x = 0; x < stride; x++) {
      const left = x >= channels ? row[x - channels] : 0;
      const up = prev[x];
      const upLeft = x >= channels ? prev[x - channels] : 0;
      let predictor = 0;
      if (filter === 1) predictor = left;
      else if (filter === 2) predictor = up;
      else if (filter === 3) predictor = Math.floor((left + up) / 2);
      else if (filter === 4) {
        const p = left + up - upLeft;
        const pa = Math.abs(p - left);
        const pb = Math.abs(p - up);
        const pc = Math.abs(p - upLeft);
        predictor = pa <= pb && pa <= pc ? left : pb <= pc ? up : upLeft;
      } else if (filter !== 0) {
        throw new Error(`unsupported PNG filter type ${filter}`);
      }
      row[x] = (row[x] + predictor) & 0xff;
    }
    rows.push(row);
    prev = row;
  }
  const data = new Uint8Array(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const src = rows[y].subarray(x * channels, (x + 1) * channels);
      const dst = (y * width + x) * 4;
      if (colorType === 0) {
        data[dst] = data[dst + 1] = data[dst + 2] = src[0];
        data[dst + 3] = 255;
      } else if (colorType === 3) {
        if (!palette) throw new Error("palette PNG without PLTE chunk");
        data[dst] = palette[src[0] * 3];
        data[dst + 1] = palette[src[0] * 3 + 1];
        data[dst + 2] = palette[src[0] * 3 + 2];
        data[dst + 3] = 255;
      } else if (colorType === 4) {
        data[dst] = data[dst + 1] = data[dst + 2] = src[0];
        data[dst + 3] = src[1];
      } else if (colorType === 2) {
        data[dst] = src[0];
        data[dst + 1] = src[1];
        data[dst + 2] = src[2];
        data[dst + 3] = 255;
      } else {
        data.set(src, dst);
      }
    }
  }
  return { width, height, data };
}

export function diffImages(actual, baseline, pixelThreshold) {
  if (actual.width !== baseline.width || actual.height !== baseline.height) {
    return { dimensionMismatch: true, actualSize: `${actual.width}x${actual.height}`, baselineSize: `${baseline.width}x${baseline.height}` };
  }
  const total = actual.width * actual.height;
  const diffData = new Uint8Array(total * 4);
  let diffPixels = 0;
  for (let i = 0; i < total; i++) {
    const o = i * 4;
    const delta = Math.max(
      Math.abs(actual.data[o] - baseline.data[o]),
      Math.abs(actual.data[o + 1] - baseline.data[o + 1]),
      Math.abs(actual.data[o + 2] - baseline.data[o + 2]),
      Math.abs(actual.data[o + 3] - baseline.data[o + 3]),
    );
    const diff = delta > pixelThreshold;
    if (diff) diffPixels++;
    // Diff image: red = differing pixel, white = same.
    diffData[o] = diff ? 255 : 255;
    diffData[o + 1] = diff ? 0 : 255;
    diffData[o + 2] = diff ? 0 : 255;
    diffData[o + 3] = 255;
  }
  return { diffPixels, total, ratio: diffPixels / total, diffImage: { width: actual.width, height: actual.height, data: diffData } };
}

// --- CLI ---
async function captureRoute(page, baseUrl, route) {
  await page.goto(`${baseUrl}${route.path}`);
  await page.addStyleTag({ content: "*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important}" }).catch(() => {});
  await settle(page);
  return page.screenshot();
}

async function main(argv) {
  if (argv.includes("--help")) {
    console.log("Usage: node scripts/visual-regression.mjs [--update]\nScreenshots /login (+/clients, /settings when A11Y_EMAIL/A11Y_PASSWORD set) and diffs against baselines in $UI_VISUAL_BASELINE_DIR (default /tmp/ui-visual-baseline). --update rewrites baselines. Exit: 0 pass, 1 diff/missing baseline, 2 server/browser error.");
    return 0;
  }
  const update = argv.includes("--update");
  const baseUrl = (process.env.UI_VISUAL_BASE_URL || "http://127.0.0.1:58190").replace(/\/$/, "");
  const baselineDir = process.env.UI_VISUAL_BASELINE_DIR || "/tmp/ui-visual-baseline";
  const pixelThreshold = Number(process.env.UI_VISUAL_PIXEL_THRESHOLD ?? 16);
  const maxDiffRatio = Number(process.env.UI_VISUAL_MAX_DIFF_RATIO ?? 0.001);
  const email = process.env.A11Y_EMAIL || "";
  const password = process.env.A11Y_PASSWORD || "";

  await assertServerUp(baseUrl);
  let browser;
  try {
    browser = await launchBrowser();
  } catch (error) {
    console.error(`visual-regression: ${error.message}`);
    return 2;
  }

  let failed = false;
  try {
    const page = await browser.newPage({ viewport: VIEWPORT });
    let workspacePath = null;
    const shots = [];
    shots.push({ route: fixedRoutes(null)[0], png: await captureRoute(page, baseUrl, fixedRoutes(null)[0]) });
    if (email && password) {
      workspacePath = await signIn(page, baseUrl, email, password);
      for (const route of fixedRoutes(workspacePath).slice(1)) {
        shots.push({ route, png: await captureRoute(page, baseUrl, route) });
      }
    } else {
      console.error("visual-regression: A11Y_EMAIL/A11Y_PASSWORD unset; SKIPPED authed routes (clients, settings) — login only");
    }

    mkdirSync(baselineDir, { recursive: true });
    for (const { route, png } of shots) {
      const baselinePath = path.join(baselineDir, `${route.name}.png`);
      const actual = decodePng(png);
      const label = `${route.name} (${route.path}, ${actual.width}x${actual.height})`;
      if (update || !existsSync(baselinePath)) {
        if (!update) {
          console.error(`${label}: FAIL no baseline at ${baselinePath}; run with --update to create it`);
          failed = true;
          continue;
        }
        writeFileSync(baselinePath, png);
        console.log(`${label}: baseline written to ${baselinePath}`);
        continue;
      }
      const baseline = decodePng(readFileSync(baselinePath));
      const result = diffImages(actual, baseline, pixelThreshold);
      if (result.dimensionMismatch) {
        console.error(`${label}: FAIL size ${result.actualSize} != baseline ${result.baselineSize}`);
        failed = true;
        continue;
      }
      const pct = (result.ratio * 100).toFixed(4);
      if (result.ratio > maxDiffRatio) {
        const diffPath = path.join(baselineDir, `${route.name}.diff.png`);
        writeFileSync(diffPath, encodePng(result.diffImage));
        console.error(`${label}: FAIL ${result.diffPixels}/${result.total} px differ (${pct}%, limit ${(maxDiffRatio * 100).toFixed(4)}%); diff image ${diffPath}`);
        failed = true;
      } else {
        console.log(`${label}: PASS ${result.diffPixels} px differ (${pct}%)`);
      }
    }
  } catch (error) {
    console.error(`visual-regression: ${error.message}`);
    return 2;
  } finally {
    await browser.close();
  }
  return failed ? 1 : 0;
}

const isMain = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;
if (isMain) {
  main(process.argv.slice(2)).then(
    (code) => process.exit(code),
    (error) => {
      console.error(`visual-regression: ${error.message}`);
      process.exit(2);
    },
  );
}

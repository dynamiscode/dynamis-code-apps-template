import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import path from "node:path";

const root = path.resolve(process.argv[2] ?? ".");
const docs = path.join(root, "docs");

function files(dir) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const name = path.join(dir, entry.name);
    return entry.isDirectory() ? files(name) : entry.isFile() ? [name] : [];
  });
}

// Inspect the Git index, including force-added captures. Local drafts stay private.
const roots = ["docs/reviews", "docs/evidence", "docs/ux-evidence", "ux-evidence"];
const image = /\.(png|jpe?g|webp|gif|svg|avif|bmp|tiff?|heic)$/i;
if (existsSync(path.join(root, ".git"))) {
  const tracked = execFileSync("git", ["ls-files", "-z", "--", ...roots], {
    cwd: root, encoding: "utf8", maxBuffer: 8 * 1024 * 1024,
  });
  for (const name of tracked.split("\0")) {
    if (!image.test(name)) continue;
    console.error(`Attach review images to the PR instead of tracking ${JSON.stringify(name)}`);
    process.exitCode = 1;
  }
} else {
  checkStandaloneDocs();
}

function checkStandaloneDocs() {
  const images = roots.flatMap(dir => files(path.join(root, dir)))
    .filter(name => image.test(name)).sort();
  const referenced = new Set();
  const rootMarkdown = readdirSync(root, { withFileTypes: true })
    .filter((entry) => entry.isFile() && entry.name.endsWith(".md"))
    .map((entry) => path.join(root, entry.name));
  for (const file of [...rootMarkdown, ...files(docs).filter((name) => name.endsWith(".md"))]) {
    let fence = "";
    const lines = readFileSync(file, "utf8").split(/\r?\n/).filter((line) => {
      const marker = line.match(/^ {0,3}(`{3,}|~{3,})/);
      if (marker && (!fence || marker[1][0] === fence[0] && marker[1].length >= fence.length)) {
        fence = fence ? "" : marker[1];
        return false;
      }
      return !fence;
    });
    const text = lines.join("\n");
    const definitions = new Map([...text.matchAll(/^ {0,3}\[([^\]]+)\]:\s*(?:<([^>]+)>|(\S+))/gm)]
      .map((match) => [match[1].trim().toLowerCase(), match[2] ?? match[3]]));
    const targets = [
      ...[...text.matchAll(/\]\((?:<([^>]+)>|([^\s)]+))(?:\s+[^)]*)?\)/g)].map((m) => m[1] ?? m[2]),
      ...[...text.matchAll(/\[([^\]]+)\]\[([^\]]*)\]/g)].map((m) => definitions.get((m[2] || m[1]).trim().toLowerCase())),
      ...[...text.matchAll(/<img\b[^>]*\bsrc\s*=\s*["']([^"']+)["']/gi)].map((m) => m[1]),
    ];
    for (const value of targets) {
      const target = value?.split("#", 1)[0];
      if (!target || /^(?:[a-z][a-z\d+.-]*:|\/)/i.test(target)) continue;
      try { referenced.add(path.resolve(path.dirname(file), decodeURIComponent(target))); } catch { /* Invalid links are handled by doc-links. */ }
    }
  }

  let failed = false;
  const hashes = new Map();
  for (const file of images) {
    const relative = path.relative(root, file).split(path.sep).join("/");
    if (!referenced.has(file)) {
      console.error(`unreferenced review image: ${relative}`);
      failed = true;
    }
    const hash = createHash("sha256").update(readFileSync(file)).digest("hex");
    if (hashes.has(hash)) console.error(`duplicate review images: ${hashes.get(hash)}, ${relative}`);
    else hashes.set(hash, relative);
  }
  if (failed) process.exitCode = 1;
}

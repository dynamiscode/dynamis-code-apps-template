#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { basename, dirname, join } from "node:path";

const usage = "Usage: node scripts/change-check.mjs [--base COMMIT]";
const args = process.argv.slice(2);
if (args.length !== 0 && (args.length !== 2 || args[0] !== "--base" || !args[1] || args[1].startsWith("-"))) {
  console.error(usage);
  process.exit(2);
}

try {
  const git = (...argv) => execFileSync("git", argv, { encoding: "buffer", stderr: "inherit" });
  const root = git("rev-parse", "--show-toplevel").toString().replace(/\n$/, "");
  process.chdir(root);
  const readPaths = (...argv) => {
    const output = git(...argv);
    if (output.length && output[output.length - 1] !== 0) throw new Error("Incomplete git path output");
    return output.length ? output.subarray(0, -1).toString("utf8").split("\0") : [];
  };
  const paths = new Set([
    ...readPaths("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", "--"),
    ...readPaths("diff", "--cached", "--no-ext-diff", "--no-renames", "--name-only", "-z", "--"),
    ...readPaths("ls-files", "--others", "--exclude-standard", "-z"),
  ]);
  if (readPaths("diff", "--name-only", "--diff-filter=U", "-z", "--").length) {
    throw new Error("Unmerged paths must be resolved before checking");
  }
  const base = args.length
    ? git("rev-parse", "--verify", "--end-of-options", `${args[1]}^{commit}`).toString().trim()
    : git("merge-base", "origin/main", "HEAD").toString().trim();
  for (const path of readPaths("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base, "HEAD", "--")) paths.add(path);
  console.log(`Committed changes: ${base} to HEAD (${args.length ? "explicit base" : "merge-base with origin/main"}).`);
  console.log("Includes staged, unstaged and untracked non-ignored files.");
  console.log("Excluded: ignored files, PostgreSQL, container checks, vulnerability and CodeQL scans, fuzz, workflow checks and rendered UX review. Dependency installs run only in explicit full-check or hosted CI. Hosted CI is authoritative.");

  const packages = new Set();
  const targets = new Set();
  const lockfileDirs = new Set();
  const fallbackPaths = new Set();
  for (const path of paths) {
    if (basename(path) === "package-lock.json") {
      lockfileDirs.add(dirname(path));
      if (path.startsWith("frontend/")) {
        targets.add("frontend-check");
        targets.add("frontend-test");
      } else {
        fallbackPaths.add(path);
      }
      continue;
    }
    if (path.includes("\ufffd")) {
      fallbackPaths.add(path);
    } else if ((path.startsWith("docs/") && path.endsWith(".md")) || /^[^/]+\.md$/.test(path)) {
      targets.add("doc-links");
      targets.add("repo-reference-check");
    } else if (path.startsWith("frontend/")) {
      targets.add("frontend-check");
      targets.add("frontend-test");
    } else if (path.endsWith(".go") && !path.startsWith("internal/scaffold/starter/")) {
      const dir = dirname(path);
      if (existsSync(join(root, dir))) packages.add(dir === "." ? "." : `./${dir}`);
      else fallbackPaths.add(path);
    } else if (path.startsWith("internal/scaffold/") || path.startsWith("cmd/scaffold/")) {
      targets.add("scaffold-preflight-quick");
    } else {
      fallbackPaths.add(path);
    }
  }
  for (const dir of lockfileDirs) {
    console.log(`Lockfile changed in ${JSON.stringify(dir)}: skipping container dependency install; verify a clean install with make full-check or hosted CI.`);
  }
  if (fallbackPaths.size) {
    for (const path of fallbackPaths) console.log(`Fast fallback for: ${JSON.stringify(path)}`);
    targets.add("fast-check");
    console.log("Unknown or unclassified paths selected make fast-check; run make full-check for full local coverage. Hosted CI is authoritative.");
  }
  const failures = [];
  const run = (label, command, argv) => {
    console.log(`Running: ${label}`);
    try {
      execFileSync(command, argv, { stdio: "inherit" });
    } catch (error) {
      failures.push(label);
      console.error(`Failed: ${label} (${error.message})`);
    }
  };
  const sortedPackages = [...packages].sort();
  if (sortedPackages.length) run(`go test ${sortedPackages.map((part) => JSON.stringify(part)).join(" ")}`, "go", ["test", ...sortedPackages]);
  for (const target of targets) run(`make ${target}`, "make", [target]);
  if (!sortedPackages.length && !targets.size) console.log("No changes selected; no checks run.");
  if (failures.length) {
    console.error(`Failed checks:\n${failures.map((label) => `- ${label}`).join("\n")}`);
    process.exitCode = 1;
  }
} catch (error) {
  console.error(`Change check failed: ${error.message}`);
  process.exit(1);
}

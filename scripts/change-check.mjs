#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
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
  console.log("Excluded: ignored files, PostgreSQL, container checks, vulnerability and CodeQL scans, fuzz, workflow checks and rendered UX review. Dependent Go packages and other checks run only when selected below. Hosted CI is authoritative.");

  const packages = new Set();
  const targets = new Set();
  const lockfiles = new Set();
  let broad = false;
  for (const path of paths) {
    if (basename(path) === "package-lock.json") lockfiles.add(dirname(path));
    if (path.includes("\ufffd")) {
      broad = true;
    } else if (path.startsWith("docs/") && path.endsWith(".md")) {
      targets.add("doc-links");
      targets.add("repo-reference-check");
    } else if (path.startsWith("internal/scaffold/") || path.startsWith("cmd/scaffold/")) {
      targets.add("scaffold-preflight-quick");
      targets.add("scaffold-smoke");
      targets.add("starter-webmcp-smoke");
    } else if (path.startsWith("frontend/")) {
      targets.add("frontend-check");
      targets.add("browser-regression");
      targets.add("accessibility-smoke");
      targets.add("webmcp-smoke");
      targets.add("test-wiring-check");
      if (path.startsWith("frontend/src/server/")) targets.add("scaffold-smoke");
    } else if (/^(internal|cmd|api)\/.+\.go$/.test(path)) {
      const dir = dirname(path);
      if (!existsSync(join(root, dir))) broad = true;
      else packages.add(`./${dir}`);
      if (/^(internal\/(uiapi|ssrtest|realtime)\/|cmd\/(server|webmcpfixture)\/)/.test(path)) targets.add("browser-regression");
    } else {
      console.log(`Broad fallback for: ${JSON.stringify(path)}`);
      broad = true;
    }
  }
  const inputs = [...lockfiles].map((dir) => ({
    dir,
    manifest: readFileSync(join(root, dir, "package.json"), "utf8"),
    lock: readFileSync(join(root, dir, "package-lock.json"), "utf8"),
  }));
  const failures = [];
  const run = (label, command, argv, input) => {
    console.log(`Running: ${label}`);
    try {
      execFileSync(command, argv, input === undefined
        ? { stdio: "inherit" }
        : { input, stdio: ["pipe", "inherit", "inherit"] });
    } catch (error) {
      failures.push(label);
      console.error(`Failed: ${label} (${error.message})`);
    }
  };
  for (const { dir, manifest, lock } of inputs) {
    const install = `const fs = require("fs"); const {spawnSync} = require("child_process"); const data = JSON.parse(fs.readFileSync(0, "utf8")); fs.mkdirSync("/tmp/check"); process.chdir("/tmp/check"); fs.writeFileSync("package.json", data.manifest); fs.writeFileSync("package-lock.json", data.lock); const result = spawnSync("npm", ["ci"], {stdio: "inherit"}); process.exit(result.status ?? 1);`;
    run(`Linux amd64 Node 24 clean npm ci for ${JSON.stringify(dir)} in Docker (no workspace mount or credentials)`,
      "docker", ["run", "--rm", "-i", "--platform", "linux/amd64", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "node:24-bookworm", "node", "-e", install],
      JSON.stringify({ manifest, lock }));
  }
  if (broad) {
    run("make -k ci-local", "make", ["-k", "ci-local"]);
    run("make -k browser-smoke", "make", ["-k", "browser-smoke"]);
    run("make scaffold-smoke", "make", ["scaffold-smoke"]);
  } else {
    if (packages.size) run(`go test ${[...packages].map((part) => JSON.stringify(part)).join(" ")}`, "go", ["test", ...packages]);
    for (const target of targets) run(`make ${target}`, "make", [target]);
    if (!paths.size) console.log("No changes selected; no checks run.");
  }
  if (failures.length) {
    console.error(`Failed checks:\n${failures.map((label) => `- ${label}`).join("\n")}`);
    process.exitCode = 1;
  }
} catch (error) {
  console.error(`Change check failed: ${error.message}`);
  process.exit(1);
}

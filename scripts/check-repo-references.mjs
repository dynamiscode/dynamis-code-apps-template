#!/usr/bin/env node
import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const IGNORED_FRONTEND_SEGMENTS = new Set(["node_modules", ".output", "dist", "coverage"]);
const TEST_FILE = /(?:\.test|\.spec|_test|_spec)\.[^/]+$/;
const HISTORICAL_DOC = /^docs\/(?:capabilities\.md|action-review-|clients-list-evidence-|files-.*evidence|notifications-evidence-|htmx-|migration-concurrency-research|managed-workspace-delegation-research|ui-measurement|decisions\/)/;

function walk(root, directory, files) {
  for (const entry of readdirSync(path.join(root, directory), { withFileTypes: true })) {
    const relative = directory ? `${directory}/${entry.name}` : entry.name;
    if (entry.isDirectory()) {
      if (["node_modules", ".git", ".output", "dist", "coverage"].includes(entry.name)) continue;
      walk(root, relative, files);
    } else if (entry.isFile()) {
      files.push(relative);
    }
  }
}

function scanned(relative) {
  if (relative === "AGENTS.md" || relative === "README.md" || relative === "Makefile") return true;
  if (relative.startsWith("docs/") && relative.endsWith(".md")) return !HISTORICAL_DOC.test(relative);
  if (relative.startsWith(".github/workflows/") && /\.ya?ml$/.test(relative)) return true;
  if (relative.startsWith("scripts/") && /\.(?:sh|mjs|js)$/.test(relative) && !TEST_FILE.test(relative)) return true;
  return /^internal\/assistant\/verify\/[^/]+\.go$/.test(relative);
}

function ignoredFrontend(relative) {
  const first = relative.split("/")[0];
  return IGNORED_FRONTEND_SEGMENTS.has(first) || relative.includes("..");
}

function clean(value) {
  return value.replace(/[.,:;)]+$/, "");
}

export function findMissingReferences(root) {
  const files = [];
  walk(root, "", files);
  const errors = [];
  const seen = new Set();
  const missing = (file, line, reference) => {
    const key = `${file}:${line}:${reference}`;
    if (seen.has(key)) return;
    seen.add(key);
    errors.push(`${file}:${line}: missing repository path ${reference}`);
  };

  for (const file of files.filter(scanned).sort()) {
    const lines = readFileSync(path.join(root, file), "utf8").split(/\r?\n/);
    for (const [index, raw] of lines.entries()) {
      const line = raw.replace(/\\\//g, "/");
      const lineNumber = index + 1;

      for (const match of line.matchAll(/cmd\/\(([^)]+)\)/g)) {
        for (const token of match[1].split("|")) {
          const name = token.replace(/[\\^$]/g, "").replace(/\?.*$/, "");
          if (!/^[A-Za-z0-9_.-]+$/.test(name)) continue;
          if (!existsSync(path.join(root, "cmd", name))) missing(file, lineNumber, `cmd/${name}`);
        }
      }
      for (const match of line.matchAll(/(?<![A-Za-z0-9_./-])(?:\.\/)?cmd\/([A-Za-z0-9_.-]+)/g)) {
        const reference = `cmd/${clean(match[1])}`;
        if (!existsSync(path.join(root, reference))) missing(file, lineNumber, reference);
      }
      for (const match of line.matchAll(/(?<![A-Za-z0-9_./-])(?:\.\/)?scripts\/([A-Za-z0-9_.-]+\.[A-Za-z0-9]+|[A-Za-z0-9_.-]+\/[A-Za-z0-9_./-]+)/g)) {
        const relative = clean(match[1]);
        if (/^[*?[\]{^$]/.test(line.slice(match.index + match[0].length))) continue;
        if (!relative || /[*?{}$<>()\\]/.test(relative)) continue;
        const reference = `scripts/${relative}`;
        if (!existsSync(path.join(root, reference))) missing(file, lineNumber, reference);
      }
      for (const match of line.matchAll(/(?<![A-Za-z0-9_./-])(?:\.\/)?frontend\/([A-Za-z0-9_./-]+)/g)) {
        const relative = clean(match[1]);
        if (/^[*?[\]{^$]/.test(line.slice(match.index + match[0].length))) continue;
        if (!relative || ignoredFrontend(relative) || /[*?{}$<>()\\]/.test(relative)) continue;
        const reference = `frontend/${relative}`;
        if (!existsSync(path.join(root, reference))) missing(file, lineNumber, reference);
      }
    }
  }
  return errors;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
  const errors = findMissingReferences(root);
  if (errors.length) {
    console.error(errors.join("\n"));
    process.exit(1);
  }
  console.log("Repository path references checked.");
}

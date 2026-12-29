#!/usr/bin/env node
import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const TEST_FILE = /(?:\.test|\.spec|_test|_spec)\.[cm]?[jt]sx?$/;
const IGNORED_DIRECTORIES = new Set(["node_modules", ".git", ".output", "dist", "coverage"]);

function walk(root, directory, files) {
  const full = path.join(root, directory);
  if (!existsSync(full)) return;
  for (const entry of readdirSync(full, { withFileTypes: true })) {
    const relative = directory ? `${directory}/${entry.name}` : entry.name;
    if (entry.isDirectory()) {
      if (IGNORED_DIRECTORIES.has(entry.name)) continue;
      walk(root, relative, files);
    } else if (entry.isFile() && TEST_FILE.test(entry.name)) {
      files.push(relative);
    }
  }
}

function readRequired(root, relative) {
  return readFileSync(path.join(root, relative), "utf8");
}

function keepNonComment(token) {
  return token.startsWith("#") ? "" : token;
}

function stripShellComments(text) {
  return text.replace(/\\[\s\S]|"(?:\\[\s\S]|[^"\\])*"|'[^']*'|(?<![^\s;&|()<>])#[^\r\n]*/g, keepNonComment);
}

function makefileReferences(text) {
  const references = [];
  // A continued Makefile comment can cover more than one physical line.
  for (const [line] of text.matchAll(/(?:\\(?:\r?\n|.)|[^\\\r\n]|\\)+/g)) {
    const recipe = /^(\t|[^#:=\r\n]+:[^#=;\r\n]*;)[ \t]*[@+-]*/.exec(line);
    references.push(recipe
      ? recipe[1] + stripShellComments(line.slice(recipe[0].length))
      : line.replace(/\\[\s\S]|#[\s\S]*/g, (token) => token === "\\#" ? "#" : keepNonComment(token)));
  }
  return references.join("\n");
}

// Check literal Makefile references and CI target entries, not execution reachability.
export function findUnwiredTests(root) {
  const files = [];
  for (const directory of ["frontend", "scripts"]) walk(root, directory, files);
  const makefile = makefileReferences(readRequired(root, "Makefile"));
  const packageJson = JSON.parse(readRequired(root, "frontend/package.json"));
  const testScript = stripShellComments(packageJson.scripts?.test ?? "");
  const discoversSrc = /\bfind\s+src\b/.test(testScript) && testScript.includes("*.test.*");
  const ciPath = ".github/workflows/ci.yml";
  const ci = existsSync(path.join(root, ciPath)) ? readRequired(root, ciPath) : "";
  const ciTargets = new Set(Array.from(
    ci.matchAll(/^[ \t]*(?:-[ \t]+)?target:[ \t]+(?:"([^"\r\n]+)"|'([^'\r\n]+)'|([^"'#\s]+))[ \t]*(?:#[^\r\n]*)?$/gm),
    ([, doubleQuoted, singleQuoted, plain]) => doubleQuoted ?? singleQuoted ?? plain,
  ));
  for (const match of ci.matchAll(/\bFILE=(?:"([^"\r\n]+)"|'([^'\r\n]+)'|([^"'#\s]+))/g)) {
    const file = match[1] ?? match[2] ?? match[3];
    if (file) ciTargets.add(path.posix.basename(file));
  }
  const errors = [];

  for (const file of files.sort()) {
    const basename = path.posix.basename(file);
    if (file.startsWith("frontend/src/")) {
      if (!discoversSrc) {
        errors.push(`${file}: frontend/src tests are not discovered by frontend/package.json scripts.test`);
      }
      continue;
    }
    if (!makefile.includes(basename)) {
      errors.push(`${file}: not referenced by Makefile; wire it into a check target`);
    }
    if (/^frontend\/ssr-.*\.test\.[^/]+$/.test(file) && !ciTargets.has(basename)) {
      errors.push(`${file}: not listed in ${ciPath} browser-regression shards`);
    }
  }
  return errors;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
  const errors = findUnwiredTests(root);
  if (errors.length) {
    console.error(errors.join("\n"));
    process.exit(1);
  }
  console.log("Test wiring checked.");
}

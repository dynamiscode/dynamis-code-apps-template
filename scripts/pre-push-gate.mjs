#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

const usage = "Usage: node scripts/pre-push-gate.mjs [--default] (changed paths on stdin)";
const args = process.argv.slice(2);
if (args.length && (args.length !== 1 || args[0] !== "--default")) {
  console.error(usage);
  process.exit(2);
}

const root = process.cwd();
const forceDefault = args[0] === "--default";
const paths = forceDefault
  ? []
  : readFileSync(0, "utf8").split("\n").filter((path) => path !== "");

const isDocs = (path) => path === "docs" || path.startsWith("docs/");
const isFrontend = (path) => path.startsWith("frontend/");
const isMigrationOrDatabase = (path) =>
  /(?:^|\/)migrations\//.test(path) ||
  path.endsWith(".sql") ||
  path.startsWith("internal/platform/database/") ||
  path.startsWith("scripts/check-numeric-history/") ||
  path === "scripts/check-migration-history.sh";
const isGeneratedContract = (path) =>
  path.startsWith("api/") ||
  /(?:^|\/)contract\.gen\.go$/.test(path) ||
  path === "frontend/src/server/private-ui-schema.d.ts" ||
  path === "internal/scaffold/starter/base/frontend/src/server/private-ui-schema.d.ts" ||
  path === "internal/mcpserver/testdata/clients-tools-v1.json" ||
  path === "internal/scaffold/starter/capabilities/agent/app/internal/mcpserver/testdata/clients-tools-v1.json";
const isScaffold = (path) =>
  path.startsWith("internal/scaffold/") || path.startsWith("cmd/scaffold/");
const isCiPaths = (path) => path === "scripts/ci-paths.sh" || path === "scripts/test-ci-paths.sh";
const isWorkflow = (path) => path.startsWith(".github/workflows/");
const classes = new Set();
for (const path of paths) {
  if (isDocs(path)) continue;
  if (isFrontend(path)) classes.add("frontend");
  if (isGeneratedContract(path)) classes.add("generated");
  if (isMigrationOrDatabase(path)) classes.add("migration");
  if (isScaffold(path)) classes.add("scaffold");
  if (isCiPaths(path)) classes.add("ci-paths");
  if (isWorkflow(path)) classes.add("workflow");
}

if (!forceDefault && !paths.some((path) => !isDocs(path))) {
  console.log("Skipping pre-push checks: pushed changes only affect docs.");
  process.exit(0);
}

const commands = [];
if (forceDefault) {
  commands.push({
    label: "make migration-history-check migration-history-guard generate-check scaffold-preflight-quick",
    command: "make",
    args: ["migration-history-check", "migration-history-guard", "generate-check", "scaffold-preflight-quick"],
  });
}
if (classes.has("frontend")) {
  commands.push({
    label: "cd frontend && ./node_modules/.bin/tsc --noEmit",
    command: join(root, "frontend", "node_modules", ".bin", "tsc"),
    args: ["--noEmit"],
    cwd: join(root, "frontend"),
    missingMessage: "frontend/node_modules/.bin/tsc is missing; run 'make frontend-deps' to install local dependencies (pre-push never downloads tools).",
  });
}
if (classes.has("generated")) {
  commands.push({ label: "make generate-check", command: "make", args: ["generate-check"] });
}
if (classes.has("migration")) {
  commands.push({
    label: "make migration-history-check migration-history-guard",
    command: "make",
    args: ["migration-history-check", "migration-history-guard"],
  });
}
if (classes.has("scaffold")) {
  commands.push({
    label: "make scaffold-preflight-quick",
    command: "make",
    args: ["scaffold-preflight-quick"],
  });
}
if (classes.has("ci-paths")) {
  commands.push({
    label: "bash scripts/test-ci-paths.sh",
    command: "bash",
    args: ["scripts/test-ci-paths.sh"],
  });
}
if (classes.has("workflow")) {
  commands.push({ label: "make ci-policy-check", command: "make", args: ["ci-policy-check"] });
  commands.push({
    label: "node --test scripts/ux-review-workflow.test.mjs",
    command: "node",
    args: ["--test", "scripts/ux-review-workflow.test.mjs"],
  });
}
if (!commands.length) {
  console.log("No path-specific pre-push checks selected; run make change-check or make full-check (hosted CI remains authoritative).");
  process.exit(0);
}

let failureStatus = 0;
const failures = [];
for (const { label, command, args: argv, cwd, missingMessage } of commands) {
  console.log(`Running: ${label}`);
  if (missingMessage && !existsSync(command)) {
    failures.push(label);
    if (!failureStatus) failureStatus = 1;
    console.error(`Failed: ${label} (${missingMessage})`);
    continue;
  }
  const result = spawnSync(command, argv, { stdio: "inherit", cwd });
  if (result.error) {
    failures.push(label);
    if (!failureStatus) failureStatus = 1;
    console.error(`Failed: ${label} (${result.error.message})`);
  } else if (result.status !== 0) {
    failures.push(label);
    if (!failureStatus) failureStatus = result.status || 1;
    console.error(`Failed: ${label} (${result.status === null ? result.signal : result.status})`);
  }
}
if (failures.length) {
  console.error(`Failed pre-push checks:\n${failures.map((label) => `- ${label}`).join("\n")}`);
  process.exitCode = failureStatus;
}

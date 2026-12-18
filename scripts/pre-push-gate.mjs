#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const DEFAULT_TARGETS = [
  "migration-history-check",
  "migration-history-guard",
  "generate-check",
  "scaffold-preflight-quick",
];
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
const isWorkflow = (path) =>
  /^\.github\/(?:workflows|actions)\//.test(path) ||
  /^scripts\/(?:check-action-pins|test-check-action-pins|test-release-workflow-nonpublishing)\.sh$/.test(path);
const isFrontendOrOpenApi = (path) =>
  path.startsWith("frontend/") || (path.startsWith("api/") && path.endsWith(".json"));
const isTest = (path) =>
  /(?:^|\/)(?:test|tests|__tests__)\//.test(path) ||
  /(?:^|\/)(?:test_[^/]*|test-[^/]*|[^/]*_test\.go|[^/]*\.(?:test|spec)\.[cm]?[jt]sx?)$/.test(path);
const isSecretSensitive = (path) =>
  path === ".gitleaks.toml" || path.startsWith(".env") || /secret/i.test(path);
const isShared = (path) =>
  path.endsWith(".go") ||
  /^(?:go\.mod|go\.sum)$/.test(path) ||
  path.startsWith("internal/scaffold/") ||
  path.startsWith("cmd/scaffold/") ||
  /(?:^|\/)migrations\//.test(path) ||
  path.endsWith(".sql");

const classes = new Set();
if (forceDefault) classes.add("shared");
for (const path of paths) {
  if (isDocs(path)) continue;
  let matched = false;
  if (isWorkflow(path)) {
    classes.add("workflow");
    matched = true;
  }
  if (isFrontendOrOpenApi(path)) {
    classes.add("frontend");
    matched = true;
  }
  if (isTest(path) || isSecretSensitive(path)) {
    classes.add("secret");
    matched = true;
  }
  if (isShared(path)) {
    classes.add("shared");
    matched = true;
  }
  if (!matched) classes.add("shared");
}

if (!classes.size) {
  console.log("Skipping pre-push checks: pushed changes only affect docs.");
  process.exit(0);
}

const commands = [];
if (classes.has("workflow")) {
  commands.push({ label: "make workflow-check", command: "make", args: ["workflow-check"] });
}
if (classes.has("frontend")) {
  commands.push({
    label: "cd frontend && npx tsc --noEmit",
    command: "npx",
    args: ["tsc", "--noEmit"],
    cwd: join(root, "frontend"),
  });
}
if (classes.has("secret")) {
  commands.push({ label: "make secret-check", command: "make", args: ["secret-check"] });
}
if (classes.has("shared")) {
  commands.push({
    label: `make ${DEFAULT_TARGETS.join(" ")}`,
    command: "make",
    args: DEFAULT_TARGETS,
  });
} else if (classes.has("frontend")) {
  commands.push({ label: "make generate-check", command: "make", args: ["generate-check"] });
}

let failureStatus = 0;
const failures = [];
for (const { label, command, args: argv, cwd } of commands) {
  console.log(`Running: ${label}`);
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

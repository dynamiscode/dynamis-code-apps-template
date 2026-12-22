#!/usr/bin/env node
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");

// Fast workflows may trigger automatically on ordinary pull requests. Map their
// pull_request-triggered fast jobs with lightweight checks only.
const FAST_PR_WORKFLOWS = new Set(["ci.yml", "dependabot-auto-merge.yml"]);

const HEAVY_TARGETS = new Set([
  "frontend-deps",
  "test-unit",
  "race",
  "secret-check",
  "vuln-check",
  "workflow-check",
  "fuzz-smoke",
  "docker-smoke",
  "image",
  "accessibility-smoke",
  "browser-smoke",
  "browser-regression",
  "browser-regression-file",
  "browser-regression-assistant",
  "webmcp-smoke",
  "starter-webmcp-smoke",
  "scaffold-smoke",
  "scaffold-generate-smoke",
  "test-postgres",
  "test-postgres-routing",
  "ci-local",
  "verify",
  "full-check",
]);

const HEAVY_COMMANDS = [
  { label: "npm ci", pattern: /\bnpm\s+ci\b/ },
  { label: "playwright", pattern: /\bplaywright\b/i },
  { label: "docker", pattern: /\bdocker\b/i },
  { label: "postgres", pattern: /\bpostgres(?:ql)?\b/i },
  { label: "storybook", pattern: /\bstorybook\b/i },
  { label: "scaffold-smoke", pattern: /\bscaffold-(?:generate-)?smoke\b/ },
  {
    label: "browser smoke",
    pattern: /\b(?:browser-smoke|browser-regression(?:-file|-assistant)?|accessibility-smoke|webmcp-smoke|starter-webmcp-smoke)\b/,
  },
  { label: "go test -race", pattern: /\bgo\s+test\b[^\n]*\s-race\b/ },
  { label: "downloaded Go tool", pattern: /\bgo\s+run\b[^\n]*@/ },
  {
    label: "security scan",
    pattern: /\b(?:trivy|anchore|sbom|codeql|gitleaks|govulncheck|vuln-check|secret-check)\b/i,
  },
  { label: "workflow-check", pattern: /\bworkflow-check\b/ },
  { label: "fuzz smoke", pattern: /\bfuzz-smoke\b/ },
  { label: "postgres tests", pattern: /\btest-postgres(?:-routing)?\b/ },
];

function stripYamlComment(line) {
  return line.replace(/(^|\s)#.*$/, "$1");
}

function parseWorkflow(text) {
  const lines = text.split(/\r?\n/);
  const triggers = new Set();
  const onIndex = lines.findIndex((line) => /^on:\s*(?:#.*)?$/.test(line) || /^on:\s*\S/.test(line));
  if (onIndex >= 0) {
    const inline = lines[onIndex].replace(/^on:\s*/, "").trim();
    if (inline) {
      const flow = /^\[(.*)\]$/.exec(inline);
      if (flow) {
        for (const item of flow[1].split(",")) {
          const name = item.trim().replace(/^['"]|['"]$/g, "");
          if (name) triggers.add(name);
        }
      } else {
        triggers.add(inline.replace(/^['"]|['"]$/g, "").split(/\s/)[0]);
      }
    } else {
      for (let i = onIndex + 1; i < lines.length; i += 1) {
        const line = lines[i];
        if (!line.trim() || line.trim().startsWith("#")) continue;
        if (!/^\s/.test(line)) break;
        const match = /^  ([A-Za-z0-9_-]+):/.exec(line);
        if (match) triggers.add(match[1]);
      }
    }
  }

  const jobs = [];
  const jobsIndex = lines.findIndex((line) => /^jobs:\s*(?:#.*)?$/.test(line));
  if (jobsIndex >= 0) {
    let current = null;
    for (let i = jobsIndex + 1; i < lines.length; i += 1) {
      const line = lines[i];
      if (!line.trim() || line.trim().startsWith("#")) {
        if (current) current.lines.push(line);
        continue;
      }
      if (!/^\s/.test(line)) break;
      const match = /^  ([A-Za-z0-9_-]+):\s*(?:#.*)?$/.exec(line);
      if (match) {
        if (current) jobs.push(current);
        current = { id: match[1], lines: [line] };
        continue;
      }
      if (current) current.lines.push(line);
    }
    if (current) jobs.push(current);
  }

  return {
    triggers,
    jobs: jobs.map((job) => ({
      id: job.id,
      text: job.lines.map((line) => (/^\s{6,}/.test(line) ? line : stripYamlComment(line))).join("\n"),
    })),
  };
}

function jobIf(job) {
  const lines = job.text.split(/\r?\n/);
  const parts = [];
  for (let i = 0; i < lines.length; i += 1) {
    const match = /^    if:\s*(.*)$/.exec(lines[i]);
    if (!match) continue;
    let value = match[1].trim();
    if (/^[>|][+-]?$/.test(value)) {
      const block = [];
      for (let j = i + 1; j < lines.length; j += 1) {
        const line = lines[j];
        if (line.trim() && !/^\s{6,}/.test(line)) break;
        if (line.trim() && !line.trim().startsWith("#")) block.push(line.trim());
        i = j;
      }
      value = block.join(" ");
    }
    if (value) parts.push(value);
  }
  return parts.join(" ");
}

function tokenizeCondition(condition) {
  const tokens = [];
  let i = 0;
  while (i < condition.length) {
    const ch = condition[i];
    if (/\s/.test(ch)) {
      i += 1;
      continue;
    }
    const op = ["&&", "||", "==", "!="].find((candidate) => condition.startsWith(candidate, i));
    if (op) {
      tokens.push({ type: "op", value: op });
      i += op.length;
      continue;
    }
    if ("()!,".includes(ch)) {
      tokens.push({ type: ch });
      i += 1;
      continue;
    }
    if (ch === "'" || ch === '"') {
      let j = i + 1;
      let value = "";
      while (j < condition.length && condition[j] !== ch) {
        if (condition[j] === "\\" && j + 1 < condition.length) {
          value += condition[j + 1];
          j += 2;
        } else {
          value += condition[j];
          j += 1;
        }
      }
      if (j >= condition.length) throw new Error("unterminated string");
      tokens.push({ type: "string", value });
      i = j + 1;
      continue;
    }
    const match = /^[A-Za-z0-9_*.-]+/.exec(condition.slice(i));
    if (!match) throw new Error("unexpected character");
    tokens.push({ type: "ident", value: match[0] });
    i += match[0].length;
  }
  return tokens;
}

function parseCondition(condition) {
  const tokens = tokenizeCondition(condition);
  let pos = 0;
  const peek = () => tokens[pos];
  const expect = (type) => {
    const token = tokens[pos];
    if (!token || token.type !== type) throw new Error(`expected ${type}`);
    pos += 1;
    return token;
  };
  const parsePrimary = () => {
    const token = peek();
    if (!token) throw new Error("unexpected end");
    if (token.type === "(") {
      pos += 1;
      const node = parseOr();
      expect(")");
      return node;
    }
    if (token.type === "string") {
      pos += 1;
      return { type: "string", value: token.value };
    }
    if (token.type === "ident") {
      pos += 1;
      if (peek() && peek().type === "(") {
        pos += 1;
        const args = [];
        if (peek() && peek().type !== ")") {
          for (;;) {
            args.push(parseOr());
            if (peek() && peek().type === ",") {
              pos += 1;
              continue;
            }
            break;
          }
        }
        expect(")");
        return { type: "call", name: token.value, args };
      }
      return { type: "path", path: token.value };
    }
    throw new Error("unexpected token");
  };
  const parseComparison = () => {
    const left = parsePrimary();
    const token = peek();
    if (token && token.type === "op" && (token.value === "==" || token.value === "!=")) {
      pos += 1;
      return { type: "compare", op: token.value, left, right: parsePrimary() };
    }
    return left;
  };
  const parseUnary = () => {
    if (peek() && peek().type === "!") {
      pos += 1;
      return { type: "not", node: parseUnary() };
    }
    return parseComparison();
  };
  const parseAnd = () => {
    let node = parseUnary();
    while (peek() && peek().type === "op" && peek().value === "&&") {
      pos += 1;
      node = { type: "and", left: node, right: parseUnary() };
    }
    return node;
  };
  function parseOr() {
    let node = parseAnd();
    while (peek() && peek().type === "op" && peek().value === "||") {
      pos += 1;
      node = { type: "or", left: node, right: parseAnd() };
    }
    return node;
  }
  const ast = parseOr();
  if (pos !== tokens.length) throw new Error("trailing tokens");
  return ast;
}

// Evaluate a job condition for an ordinary unlabelled pull request. Returns
// false only when the condition is provably inactive there.
function conditionScalar(node) {
  if (node.type === "string") return { known: true, value: node.value };
  if (node.type === "path") {
    if (node.path === "github.event_name") return { known: true, value: "pull_request" };
    if (node.path === "needs.changes.outputs.full") return { known: true, value: "false" };
  }
  return { known: false };
}

function evaluateCondition(node) {
  switch (node.type) {
    case "or": {
      const left = evaluateCondition(node.left);
      const right = evaluateCondition(node.right);
      if (left === true || right === true) return true;
      if (left === false && right === false) return false;
      return null;
    }
    case "and": {
      const left = evaluateCondition(node.left);
      const right = evaluateCondition(node.right);
      if (left === false || right === false) return false;
      if (left === true && right === true) return true;
      return null;
    }
    case "not": {
      const value = evaluateCondition(node.node);
      return value === null ? null : !value;
    }
    case "compare": {
      const left = conditionScalar(node.left);
      const right = conditionScalar(node.right);
      if (!left.known || !right.known) return null;
      return node.op === "==" ? left.value === right.value : left.value !== right.value;
    }
    case "call": {
      if (node.name === "always" && node.args.length === 0) return true;
      if (node.name === "contains" && node.args.length === 2) {
        const haystack = node.args[0];
        const needle = conditionScalar(node.args[1]);
        if (
          haystack.type === "path" &&
          /^github\.event\.pull_request\.labels\./.test(haystack.path) &&
          needle.known &&
          needle.value === "full-ci"
        ) {
          return false;
        }
      }
      return null;
    }
    default:
      return null;
  }
}

function jobIsFullGated(job) {
  const condition = jobIf(job);
  if (!condition) return false;
  try {
    return evaluateCondition(parseCondition(condition)) === false;
  } catch {
    return false;
  }
}

function heavyReason(job) {
  if (/^    strategy:/m.test(job.text) || /^ {6,}matrix:/m.test(job.text)) return "matrix";
  if (/^    services:/m.test(job.text)) return "services";
  if (/^    container:/m.test(job.text)) return "container";
  const stripped = job.text
    .split(/\r?\n/)
    .map((line) => stripYamlComment(line))
    .join("\n");
  for (const { label, pattern } of HEAVY_COMMANDS) {
    if (pattern.test(stripped)) return label;
  }
  return null;
}

function parseMakefile(text) {
  const targets = new Map();
  let current = [];
  const lines = text.split(/\r?\n/);
  for (let i = 0; i < lines.length; i += 1) {
    let line = lines[i];
    if (line.startsWith("\t")) {
      let recipe = line.slice(1);
      while (/\\\s*$/.test(recipe) && i + 1 < lines.length) {
        recipe = recipe.replace(/\\\s*$/, " ") + lines[(i += 1)].replace(/^\t?/, "");
      }
      for (const name of current) targets.get(name).recipes.push(recipe);
      continue;
    }
    let logical = line;
    while (/\\\s*$/.test(logical) && i + 1 < lines.length) {
      logical = logical.replace(/\\\s*$/, " ") + lines[(i += 1)].trim();
    }
    const trimmed = logical.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const match = /^([A-Za-z0-9_.-]+(?:\s+[A-Za-z0-9_.-]+)*):(?!=)(.*)$/.exec(logical);
    if (match) {
      const names = match[1].trim().split(/\s+/);
      const rest = match[2];
      const semicolon = rest.indexOf(";");
      const deps = (semicolon >= 0 ? rest.slice(0, semicolon) : rest)
        .split(/\s+/)
        .filter((dep) => dep && !dep.startsWith("$"));
      current = [];
      for (const name of names) {
        if (name.startsWith(".")) continue;
        if (!targets.has(name)) targets.set(name, { prereqs: [], recipes: [] });
        targets.get(name).prereqs.push(...deps);
        current.push(name);
      }
      if (semicolon >= 0) {
        const inline = rest.slice(semicolon + 1).trim();
        if (inline) for (const name of current) targets.get(name).recipes.push(inline);
      }
      continue;
    }
    current = [];
  }
  return targets;
}

function targetClosure(targets, roots) {
  const seen = new Set();
  const stack = [...roots];
  while (stack.length) {
    const name = stack.pop();
    if (seen.has(name)) continue;
    seen.add(name);
    const node = targets.get(name);
    if (!node) continue;
    for (const dep of node.prereqs) stack.push(dep);
  }
  return seen;
}

function prePrFastTargets(root) {
  const scriptPath = join(root, "scripts/pre-pr-check.sh");
  if (!existsSync(scriptPath)) return null;
  const text = readFileSync(scriptPath, "utf8");
  const fastCase = /(?:^|\n)[ \t]*""\)[ \t]*\r?\n([\s\S]*?)\r?\n[ \t]*;;/.exec(text);
  const match = fastCase && /targets="([^"]*)"/.exec(fastCase[1]);
  return match ? match[1].split(/\s+/).filter(Boolean) : null;
}

function commandLabel(text) {
  for (const { label, pattern } of HEAVY_COMMANDS) {
    if (pattern.test(text)) return label;
  }
  return null;
}

function checkWorkflowFile(file, text, errors) {
  const parsed = parseWorkflow(text);
  const hasPr = parsed.triggers.has("pull_request") || parsed.triggers.has("pull_request_target");
  const fastAllowlisted = FAST_PR_WORKFLOWS.has(file);
  const jobInfos = parsed.jobs.map((job) => ({
    ...job,
    fullGated: jobIsFullGated(job),
    reason: heavyReason(job),
  }));

  if (fastAllowlisted && hasPr) {
    for (const job of jobInfos) {
      if (job.fullGated) continue;
      if (job.reason) {
        errors.push(
          `.github/workflows/${file}: job '${job.id}' uses heavy ${job.reason} in a fast job; move it to a full workflow or gate the job on full-ci.`,
        );
      }
    }
  } else if (hasPr) {
    if (!jobInfos.length) {
      errors.push(
        `.github/workflows/${file}: non-allowlisted automatic PR workflow has no jobs; move it to a full workflow or gate on full-ci.`,
      );
    }
    for (const job of jobInfos) {
      if (job.fullGated) continue;
      if (job.reason) {
        errors.push(
          `.github/workflows/${file}: job '${job.id}' uses heavy ${job.reason} on ordinary pull requests; move it to a full workflow or gate the job on full-ci.`,
        );
      } else {
        errors.push(
          `.github/workflows/${file}: job '${job.id}' is in a non-allowlisted automatic PR workflow; move it to a full workflow or gate the job on full-ci.`,
        );
      }
    }
  }

  const hasHeavyJob = jobInfos.some((job) => job.reason);
  if (hasHeavyJob && !hasPr) {
    const restricted = ["schedule", "workflow_dispatch", "push", "release"].some((trigger) =>
      parsed.triggers.has(trigger),
    );
    if (!restricted) {
      const first = jobInfos.find((job) => job.reason);
      errors.push(
        `.github/workflows/${file}: job '${first.id}' is a heavy workflow without a label/schedule/dispatch restriction; move it to a full workflow or gate the job on full-ci and add workflow_dispatch/schedule.`,
      );
    }
  }
}

function checkRepo(root) {
  const errors = [];
  const workflowDir = join(root, ".github/workflows");
  if (!existsSync(workflowDir)) {
    errors.push(".github/workflows: directory is missing; restore workflows and gate heavy jobs on full-ci.");
  } else {
    const workflowFiles = readdirSync(workflowDir, { withFileTypes: true })
      .filter((entry) => entry.isFile() && /\.ya?ml$/.test(entry.name))
      .map((entry) => entry.name)
      .sort();
    for (const file of workflowFiles) {
      checkWorkflowFile(file, readFileSync(join(workflowDir, file), "utf8"), errors);
    }
    const ciPath = join(workflowDir, "ci.yml");
    if (!existsSync(ciPath)) {
      errors.push(".github/workflows/ci.yml: fast CI workflow is missing; run make fast-check from a fast workflow.");
    } else {
      const ci = parseWorkflow(readFileSync(ciPath, "utf8"));
      const fastJob = ci.jobs.find((job) => job.id === "fast");
      if (!fastJob || !/\bmake\s+fast-check\b/.test(fastJob.text)) {
        errors.push(
          ".github/workflows/ci.yml: job 'fast' does not run make fast-check; wire the fast CI job to make fast-check.",
        );
      }
    }
  }

  const makefilePath = join(root, "Makefile");
  if (!existsSync(makefilePath)) {
    errors.push("Makefile: missing; wire the CI policy guard into make fast-check.");
    return errors;
  }
  const targets = parseMakefile(readFileSync(makefilePath, "utf8"));

  for (const rootTarget of ["fast-check", "lint", "pre-pr"]) {
    if (!targets.has(rootTarget)) {
      errors.push(`Makefile: required target '${rootTarget}' is missing; keep fast-check, lint, and pre-pr lightweight.`);
      continue;
    }
    const names = targetClosure(targets, [rootTarget]);
    for (const name of names) {
      if (HEAVY_TARGETS.has(name)) {
        errors.push(
          `Makefile: target '${rootTarget}' wires heavy target '${name}'; move it to full-check/full workflow or gate on full-ci.`,
        );
      }
      for (const recipe of targets.get(name).recipes) {
        const label = commandLabel(recipe);
        if (label) {
          errors.push(
            `Makefile: target '${rootTarget}' runs heavy command '${label}' through '${name}'; move it to full-check/full workflow or gate on full-ci.`,
          );
        }
      }
    }
  }

  const fastClosure = targetClosure(targets, ["fast-check"]);
  const wiresGuard = [...fastClosure].some((name) =>
    targets.get(name).recipes.some((recipe) => /\bnode\s+scripts\/check-ci-policy\.mjs\b/.test(recipe)),
  );
  if (!wiresGuard) {
    errors.push(
      "Makefile: target 'fast-check' does not run scripts/check-ci-policy.mjs; wire the CI policy guard into make fast-check.",
    );
  }

  const prePrTargets = prePrFastTargets(root);
  if (prePrTargets === null) {
    errors.push(
      "scripts/pre-pr-check.sh: missing fast target list for pre-pr; keep pre-pr on fast targets and gate heavy checks on full-ci.",
    );
  } else {
    for (const name of prePrTargets) {
      if (HEAVY_TARGETS.has(name)) {
        errors.push(
          `scripts/pre-pr-check.sh: target 'pre-pr' wires heavy target '${name}'; move it to full-check/full workflow or gate on full-ci.`,
        );
      }
      const node = targets.get(name);
      if (!node) continue;
      for (const recipe of node.recipes) {
        const label = commandLabel(recipe);
        if (label) {
          errors.push(
            `scripts/pre-pr-check.sh: target 'pre-pr' runs heavy command '${label}' through '${name}'; move it to full-check/full workflow or gate on full-ci.`,
          );
        }
      }
    }
  }

  return errors;
}

function main() {
  const args = process.argv.slice(2);
  let root = repoRoot;
  if (args.length === 2 && args[0] === "--root" && args[1]) {
    root = resolve(args[1]);
  } else if (args.length === 1 && args[0].startsWith("--root=")) {
    root = resolve(args[0].slice("--root=".length));
  } else if (args.length !== 0) {
    console.error("Usage: node scripts/check-ci-policy.mjs [--root DIR]");
    process.exit(2);
  }

  const errors = checkRepo(root);
  if (errors.length) {
    console.error(errors.join("\n"));
    process.exit(1);
  }
  console.log("CI policy checked.");
}

main();

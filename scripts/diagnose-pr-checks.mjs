#!/usr/bin/env node
import { execFileSync } from "node:child_process";

const args = process.argv.slice(2);
const json = args.includes("--json");
const usage = "node scripts/diagnose-pr-checks.mjs [--json]";

function stop(code, message, action) {
  throw { code, message, action };
}
function command(file, argv, code, action) {
  try {
    return execFileSync(file, argv, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout: 30000, maxBuffer: 4 * 1024 * 1024 }).trim();
  } catch {
    stop(code, `${file === "git" ? "Git" : "GitHub CLI"} metadata unavailable.`, action);
  }
}
function api(endpoint) {
  const result = command(process.env.GH_PATH || "gh", ["api", endpoint], "GH_UNAVAILABLE", "Check `gh auth status` and repository access, then retry.");
  try { return JSON.parse(result); } catch { stop("INVALID_METADATA", "GitHub returned invalid metadata.", "Retry the diagnostic; check GitHub CLI access if it persists."); }
}
function git(...argv) {
  return command("git", argv, "GIT_UNAVAILABLE", "Check the current Git repository and branch, then retry.");
}
function safeName(value) {
  if (typeof value !== "string" || !value || value.length > 200 || /[\x00-\x1f\x7f]/.test(value)) stop("INVALID_METADATA", "A check has an invalid name.", "Inspect checks with `gh pr checks`.");
  return value;
}
function safeLink(value, repo) {
  try {
    const url = new URL(value);
    if (url.protocol === "https:" && url.host === "github.com" && !url.username && !url.password && !url.search && !url.hash && new RegExp(`^/${repo.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/actions/runs/\\d+(?:/job/\\d+)?$`).test(url.pathname)) return url.href;
  } catch { /* Untrusted or missing link. */ }
  return null;
}
function statusOf(status, conclusion) {
  if (["queued", "in_progress", "waiting", "requested", "pending"].includes(status)) return "pending";
  if (status !== "completed" || typeof conclusion !== "string") stop("INVALID_METADATA", "A check has an unknown state.", "Inspect checks with `gh pr checks`.");
  if (["success", "neutral", "skipped"].includes(conclusion)) return "success";
  if (["failure", "cancelled", "timed_out", "action_required", "stale", "startup_failure"].includes(conclusion)) return "failure";
  stop("INVALID_METADATA", "A check has an unknown conclusion.", "Inspect checks with `gh pr checks`.");
}
const localReplayTargets = {
  "go-lint": "make lint",
  "go-test": "make test-unit",
  "go-build": "make build",
  "go-checks": "make deps-check workflow-check generate-check",
  "go-race": "make race",
  "scaffold-smoke": "make scaffold-smoke",
  "template-smoke": "make scaffold-smoke",
  "postgres": "make test-postgres",
  "postgres-shards": "make test-postgres",
  "accessibility": "make accessibility-smoke",
  "browser-smoke": "make browser-smoke",
  "browser-regression": "make browser-regression",
};
function replayFor(jobName, workflow, head, failedStep) {
  if (workflow.id !== undefined && workflow.head_sha !== head) return null;
  if (workflow.path === ".github/workflows/ux-review.yml" && jobName === "ux-review" && failedStep === "Require browser UX evidence") {
    return "node scripts/check-current-pr-ux-review.mjs --local --json";
  }
  if (workflow.path !== ".github/workflows/ci.yml") return null;
  if (jobName === "fast") return failedStep === "Run documentation checks" ? "make doc-links" : "make fast-check";
  return localReplayTargets[jobName] ?? null;
}
function failureFor(run, repo, link, head) {
  if (run.app?.slug && run.app.slug !== "github-actions") return { category: "external", replay: null };
  if (run.app?.slug !== "github-actions" || !link) return { category: "unknown", replay: null };
  const match = link.match(/\/actions\/runs\/(\d+)\/job\/(\d+)$/);
  if (!match) return { category: "unknown", replay: null };
  const job = api(`repos/${repo}/actions/jobs/${match[2]}`);
  if (job.id !== Number(match[2]) || job.run_id !== Number(match[1]) || job.name !== run.name || job.status !== "completed" || !Array.isArray(job.steps)) stop("INVALID_METADATA", "Job metadata does not match the failed check.", "Inspect checks with `gh pr checks`.");
  const failed = job.steps.filter((step) => step.conclusion === "failure");
  if (failed.length !== 1) return { category: "unknown", replay: null };
  if (["Set up job", "Complete job"].includes(failed[0].name) || /^Run actions\/(checkout|setup-node|setup-go)@/.test(failed[0].name)) return { category: "setup", replay: null };
  const workflow = api(`repos/${repo}/actions/runs/${match[1]}`);
  if (workflow.id !== Number(match[1])) return { category: "unknown", replay: null };
  if (["accessibility", "ux-review"].includes(run.name) && failed[0].name === "Require browser UX evidence") {
    const expected = run.name === "accessibility" ? ".github/workflows/ci.yml" : ".github/workflows/ux-review.yml";
    if (workflow.head_sha !== head || workflow.event !== "pull_request" || workflow.path !== expected) return { category: "unknown", replay: null };
    return { category: "ux_review", replay: "node scripts/check-current-pr-ux-review.mjs --local --json" };
  }
  return { category: "unknown", replay: replayFor(job.name, workflow, head, failed[0].name) };
}
function actionFor(category, link, replay) {
  if (category === "ux_review") return "Run `node scripts/check-current-pr-ux-review.mjs --local --json`. Do not open a browser just to diagnose; this preflight does not prove UX.";
  const run = link?.match(/\/actions\/runs\/(\d+)/)?.[1];
  const inspect = run ? `Run \`gh run view ${run} --log-failed\` to inspect the failed job; do not print raw logs or secrets.` : "Run `gh pr checks` to inspect the check and its provider.";
  return replay ? `${inspect} Replay locally with \`${replay}\`.` : inspect;
}
function prMatches(pr, head, branch) {
  return pr?.state === "open" && pr.head?.sha === head && pr.head?.ref === branch;
}
function diagnose() {
  if (args.some((arg) => arg !== "--json") || args.length > 1) stop("INVALID_ARGUMENTS", "Invalid arguments.", `Use \`${usage}\`.`);
  const head = git("rev-parse", "--verify", "HEAD^{commit}");
  const branch = git("branch", "--show-current");
  if (!/^[a-f\d]{40}$/i.test(head) || !branch) stop("GIT_UNAVAILABLE", "A current branch and commit are required.", "Check out the PR branch and retry.");
  const repo = api("repos/{owner}/{repo}")?.full_name;
  if (typeof repo !== "string" || !/^[\w.-]+\/[\w.-]+$/.test(repo)) stop("INVALID_METADATA", "Repository metadata unavailable.", "Check `gh repo view` and retry.");
  const lookup = command(process.env.GH_PATH || "gh", ["pr", "view", "--json", "number"], "PR_UNAVAILABLE", "Check for an open PR on this branch with `gh pr status`, and check authentication.");
  let number;
  try { number = JSON.parse(lookup).number; } catch { stop("INVALID_METADATA", "Invalid PR metadata.", "Check `gh pr status` and retry."); }
  if (!Number.isSafeInteger(number) || number < 1) stop("PR_UNAVAILABLE", "No current PR could be identified.", "Check for an open PR on this branch with `gh pr status`.");
  const prPath = `repos/${repo}/pulls/${number}`;
  if (!prMatches(api(prPath), head, branch)) stop("STALE_HEAD", "PR head does not match the current branch and HEAD.", "Update the branch or push HEAD, then retry.");
  const checks = api(`repos/${repo}/commits/${head}/check-runs?per_page=100`);
  const statuses = api(`repos/${repo}/commits/${head}/statuses?per_page=100`);
  if (!Array.isArray(checks?.check_runs) || !Number.isSafeInteger(checks.total_count) || checks.total_count !== checks.check_runs.length || checks.total_count >= 100 || !Array.isArray(statuses) || statuses.length >= 100) stop("INVALID_METADATA", "Check metadata is incomplete or exceeds the diagnostic limit.", "Inspect checks with `gh pr checks`.");
  const latest = new Map();
  for (const run of checks.check_runs) {
    if (run.head_sha !== head || !Number.isSafeInteger(run.id) || run.id < 1) stop("INVALID_METADATA", "A check has invalid head or identity.", "Inspect checks with `gh pr checks`.");
    const name = safeName(run.name);
    const key = `${name}\0${run.app?.id ?? ""}`;
    if (!latest.has(key) || latest.get(key).id < run.id) latest.set(key, run);
  }
  const items = [];
  for (const run of latest.values()) {
    const state = statusOf(run.status, run.conclusion);
    const link = safeLink(run.html_url, repo);
    const failure = state === "failure" ? failureFor(run, repo, link, head) : null;
    items.push({ name: run.name, state, category: failure?.category ?? null, link, action: failure ? actionFor(failure.category, link, failure.replay) : null, replay: failure?.replay ?? null });
  }
  const latestStatuses = new Map();
  for (const status of statuses) {
    const name = safeName(status.context);
    if (!Number.isSafeInteger(status.id) || status.id < 1) stop("INVALID_METADATA", "A status has invalid identity.", "Inspect checks with `gh pr checks`.");
    if (!latestStatuses.has(name) || latestStatuses.get(name).id < status.id) latestStatuses.set(name, status);
  }
  for (const status of latestStatuses.values()) {
    const state = status.state === "success" ? "success" : status.state === "pending" ? "pending" : ["failure", "error"].includes(status.state) ? "failure" : null;
    if (!state) stop("INVALID_METADATA", "A status has an unknown state.", "Inspect checks with `gh pr checks`.");
    const link = safeLink(status.target_url, repo);
    items.push({ name: status.context, state, category: state === "failure" ? "unknown" : null, link, action: state === "failure" ? actionFor("unknown", link, null) : null, replay: null });
  }
  if (git("rev-parse", "--verify", "HEAD^{commit}") !== head || git("branch", "--show-current") !== branch || !prMatches(api(prPath), head, branch)) stop("STALE_HEAD", "PR head or current branch changed during diagnosis.", "Retry on the current PR head.");
  const state = items.some((item) => item.state === "failure") ? "failure" : !items.length || items.some((item) => item.state === "pending") ? "pending" : "success";
  return { ok: state === "success", code: state.toUpperCase(), state, checks: items, action: state === "pending" ? "Run `node scripts/watch-pr-checks.mjs` to follow required checks." : state === "success" ? "Observed checks succeeded; use `node scripts/watch-pr-checks.mjs` to verify required checks. This does not prove UX." : "Inspect each failed check using its action." };
}

try {
  const result = diagnose();
  if (json) console.log(JSON.stringify(result));
  else {
    console.log(`${result.state}: observed PR checks`);
    for (const item of result.checks) console.log(`${item.state}: ${item.name}${item.category ? ` [${item.category}]` : ""}${item.link ? ` ${item.link}` : ""}${item.action ? `\n  ${item.action}` : ""}${item.replay ? `\n  Replay locally: ${item.replay}` : ""}`);
    console.log(result.action);
  }
  if (!result.ok) process.exitCode = 1;
} catch (error) {
  const result = { ok: false, code: error.code || "INVALID_METADATA", message: error.message || "Diagnostic metadata unavailable.", action: error.action || "Retry the diagnostic." };
  if (json) console.log(JSON.stringify(result));
  else console.error(`${result.code}: ${result.message} ${result.action}`);
  process.exitCode = 2;
}

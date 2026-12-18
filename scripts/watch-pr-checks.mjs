#!/usr/bin/env node
import { execFileSync } from "node:child_process";

const args = process.argv.slice(2);
const DEFAULT_TIMEOUT_SECONDS = 2700;
const usage = `Usage: node scripts/watch-pr-checks.mjs [--interval SECONDS] [--timeout SECONDS] (default timeout ${DEFAULT_TIMEOUT_SECONDS} seconds)`;
let interval = 15;
let timeout = DEFAULT_TIMEOUT_SECONDS;
for (let i = 0; i < args.length; i += 2) {
  const value = Number(args[i + 1]);
  if (!["--interval", "--timeout"].includes(args[i]) || !Number.isFinite(value) || value <= 0) {
    console.error(usage);
    process.exit(2);
  }
  if (args[i] === "--interval") interval = value;
  else timeout = value;
}

function command(file, argv) {
  try {
    return execFileSync(file, argv, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout: 30000 }).trim();
  } catch {
    throw new Error(`${file === "git" ? "git" : "gh"} command failed`);
  }
}
function gh(...argv) { return command(process.env.GH_PATH || "gh", argv); }
function api(endpoint, pages = false) {
  const response = gh("api", ...(pages ? ["--paginate", "--slurp"] : []), endpoint);
  try { return JSON.parse(response); } catch { throw new Error("Invalid GitHub API response"); }
}
function message(error) {
  return error.message;
}
function paged(endpoint) {
  const pages = api(endpoint, true);
  if (!Array.isArray(pages)) throw new Error(`Invalid paginated response: ${endpoint}`);
  return pages;
}
function safeLink(value, repo) {
  try {
    const url = new URL(value);
    const prefix = `/${repo}/actions/runs/`;
    if (url.protocol !== "https:" || url.host !== "github.com" || url.username || url.password || url.search || url.hash || !url.pathname.startsWith(prefix)) return "";
    if (!/^\d+(?:\/job\/\d+)?$/.test(url.pathname.slice(prefix.length))) return "";
    return url.href;
  } catch { return ""; }
}
function latest(map, key, item) {
  const previous = map.get(key);
  if (!previous || item.id > previous.id) map.set(key, item);
}

try {
  const localHead = command("git", ["rev-parse", "HEAD"]);
  const branch = command("git", ["branch", "--show-current"]);
  if (!branch) throw new Error("A checked-out PR branch is required");
  const repo = api("repos/{owner}/{repo}").full_name;
  if (!repo) throw new Error("Cannot determine repository");
  let number;
  try {
    number = JSON.parse(gh("pr", "view", "--json", "number")).number;
  } catch (error) {
    console.error(`PR lookup unavailable (${message(error)}); using REST`);
    const matches = paged(`repos/${repo}/pulls?state=open&per_page=100`).flat().filter((pr) => pr.head?.ref === branch && pr.head?.sha === localHead);
    if (matches.length !== 1) throw new Error("Cannot uniquely identify an open PR for the current branch and HEAD");
    number = matches[0].number;
  }
  if (!Number.isInteger(number)) throw new Error("Invalid PR number");
  const prPath = `repos/${repo}/pulls/${number}`;
  const initial = api(prPath);
  if (initial.state !== "open" || initial.head?.sha !== localHead || initial.head?.ref !== branch || !initial.base?.ref || !initial.base?.sha) throw new Error("PR head or base does not match the current branch and HEAD");
  const base = encodeURIComponent(initial.base.ref);
  const protection = api(`repos/${repo}/branches/${base}/protection/required_status_checks`);
  if (!Array.isArray(protection.checks) && !Array.isArray(protection.contexts)) throw new Error("Required checks unavailable");
  const rulesets = paged(`repos/${repo}/rulesets?includes_parents=true&per_page=100`).flat();
  if (rulesets.some((rule) => rule.enforcement === "active" && rule.target === "branch")) throw new Error("Active branch rulesets may add required checks; cannot determine completeness safely");
  const required = (protection.checks || protection.contexts.map((context) => ({ context }))).map((check) => ({ name: check.context, app: check.app_id }));
  if (!required.length || required.some((check) => !check.name)) throw new Error("No required checks could be established");
  console.log(`Watching ${repo} PR #${number} head ${localHead}`);
  const deadline = Date.now() + timeout * 1000;
  let previous = new Map();
  for (;;) {
    const pr = api(prPath);
    if (pr.state !== "open" || pr.head?.sha !== localHead || pr.head?.ref !== branch || pr.base?.ref !== initial.base.ref || pr.base?.sha !== initial.base.sha) throw new Error("PR head, base or state changed; restart the watcher");
    const workflows = new Map();
    for (const page of paged(`repos/${repo}/actions/runs?head_sha=${localHead}&per_page=100`)) {
      if (!Array.isArray(page.workflow_runs)) throw new Error("Invalid workflow runs response");
      for (const workflow of page.workflow_runs) {
        if (workflow.head_sha !== localHead) continue;
        if (!Number.isSafeInteger(workflow.id) || !Number.isSafeInteger(workflow.workflow_id) || !Number.isSafeInteger(workflow.run_attempt) || typeof workflow.name !== "string" || typeof workflow.status !== "string") throw new Error("Invalid workflow run");
        const previous = workflows.get(workflow.workflow_id);
        if (!previous || workflow.id > previous.id || (workflow.id === previous.id && workflow.run_attempt > previous.run_attempt)) workflows.set(workflow.workflow_id, workflow);
      }
    }
    const jobs = [];
    for (const workflow of workflows.values()) {
      for (const page of paged(`repos/${repo}/actions/runs/${workflow.id}/attempts/${workflow.run_attempt}/jobs?per_page=100`)) {
        if (!Array.isArray(page.jobs)) throw new Error("Invalid workflow jobs response");
        for (const job of page.jobs) jobs.push({ ...job, workflow: workflow.name, workflowRunId: workflow.id });
      }
    }
    const runs = new Map();
    for (const page of paged(`repos/${repo}/commits/${localHead}/check-runs?per_page=100`)) {
      if (!Array.isArray(page.check_runs)) throw new Error("Invalid check runs response");
      for (const run of page.check_runs) {
        if (run.head_sha !== localHead) throw new Error(`Check ${run.name} has the wrong SHA`);
        latest(runs, `${run.name}\0${run.app?.id ?? ""}`, run);
      }
    }
    const statuses = new Map();
    for (const status of paged(`repos/${repo}/commits/${localHead}/statuses?per_page=100`).flat()) latest(statuses, status.context, status);
    const current = new Map();
    if (!workflows.size) current.set("workflows", "none reported");
    const startupFailures = [...workflows.values()].filter((workflow) => workflow.status === "completed" && workflow.conclusion === "startup_failure");
    current.set("watcher", !workflows.size ? "waiting for workflow runs" : startupFailures.length ? "waiting for replacement workflow runs after startup failure" : "checking CI");
    for (const workflow of workflows.values()) current.set(`workflow ${workflow.name} (run ${workflow.id}, attempt ${workflow.run_attempt})`, `${workflow.status === "completed" ? workflow.conclusion || "unknown" : workflow.status} ${safeLink(workflow.html_url, repo)}`.trim());
    for (const job of jobs) current.set(`job ${job.workflow} / ${job.name}`, `${job.status === "completed" ? job.conclusion || "unknown" : job.status} ${safeLink(job.html_url, repo)}`.trim());
    for (const run of runs.values()) current.set(`check ${run.name} (app ${run.app?.id ?? "unknown"})`, `${run.status === "completed" ? run.conclusion || "unknown" : run.status} ${safeLink(run.html_url, repo)}`.trim());
    for (const status of statuses.values()) current.set(`status ${status.context}`, `${status.state} ${safeLink(status.target_url, repo)}`.trim());
    for (const check of required) {
      const found = [...runs.values()].some((run) => run.name === check.name && (check.app == null || check.app === -1 || run.app?.id === check.app)) || ((check.app == null || check.app === -1) && statuses.has(check.name));
      if (!found) current.set(`required ${check.name}`, "missing");
    }
    if (!runs.size && !statuses.size) current.set("checks", "none reported");
    for (const [name, state] of current) if (previous.get(name) !== state) console.log(`${name}: ${state}`);
    for (const name of previous.keys()) if (!current.has(name)) console.log(`${name}: removed`);
    previous = current;
    const failed = [...workflows.values()].some((workflow) => workflow.status === "completed" && !["success", "skipped", "neutral", "startup_failure"].includes(workflow.conclusion)) || [...jobs, ...runs.values()].some((run) => run.status === "completed" && !["success", "skipped", "neutral"].includes(run.conclusion)) || [...statuses.values()].some((status) => ["failure", "error"].includes(status.state));
    if (failed) {
      const failedRuns = new Set();
      for (const workflow of workflows.values()) {
        if (workflow.status === "completed" && !["success", "skipped", "neutral", "startup_failure"].includes(workflow.conclusion)) failedRuns.add(workflow.id);
      }
      for (const job of jobs) {
        if (job.status === "completed" && !["success", "skipped", "neutral"].includes(job.conclusion)) failedRuns.add(job.workflowRunId);
      }
      for (const id of failedRuns) console.error(`Inspect failed workflow: gh run view ${id} --log-failed`);
      console.error("Inspect failed checks: node scripts/diagnose-pr-checks.mjs --json");
      throw new Error("CI failed or was cancelled");
    }
    const pending = !workflows.size || startupFailures.length > 0 || [...workflows.values(), ...jobs].some((run) => run.status !== "completed") || [...current.values()].some((state) => /^(missing|none reported|queued|in_progress|pending|requested|waiting|expected|unknown)\b/.test(state)) || [...runs.values()].some((run) => run.status !== "completed") || [...statuses.values()].some((status) => status.state !== "success");
    if (!pending) {
      const finalProtection = api(`repos/${repo}/branches/${base}/protection/required_status_checks`);
      const finalRulesets = paged(`repos/${repo}/rulesets?includes_parents=true&per_page=100`).flat();
      if (JSON.stringify(finalProtection) !== JSON.stringify(protection) || finalRulesets.some((rule) => rule.enforcement === "active" && rule.target === "branch")) throw new Error("Required checks changed during the watch; restart the watcher");
      const final = api(prPath);
      if (final.state !== "open" || final.head?.sha !== localHead || final.head?.ref !== branch || final.base?.ref !== initial.base.ref || final.base?.sha !== initial.base.sha) throw new Error("PR changed before completion; restart the watcher");
      console.log("CI complete for current head");
      break;
    }
    const remaining = deadline - Date.now();
    if (remaining <= 0) {
      console.error(startupFailures.length
        ? `CI watcher: Timed out waiting for replacement after startup failure: ${startupFailures.map((workflow) => `${workflow.name} (run ${workflow.id}, attempt ${workflow.run_attempt})`).join(", ")}. Check workflow configuration, PR mergeability and retry availability.`
        : "CI watcher: Timed out waiting for CI");
      process.exitCode = 3;
      break;
    }
    await new Promise((resolve) => setTimeout(resolve, Math.min(interval * 1000, remaining)));
  }
} catch (error) {
  console.error(`CI watcher: ${message(error)}`);
  process.exitCode = 1;
}

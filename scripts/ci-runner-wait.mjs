#!/usr/bin/env node
import { execFileSync } from "node:child_process";

const usage = "Usage: node scripts/ci-runner-wait.mjs OWNER/REPO RUN_ID ATTEMPT";
const activeStatuses = new Set(["queued", "in_progress", "waiting", "requested", "pending"]);
const browserName = /^browser-regression(?: \([^\r\n]+\))?$/;

function requireMetadata(condition, message) {
  if (!condition) throw new Error(message);
}

function positiveInteger(value) {
  return Number.isSafeInteger(value) && value > 0;
}

function timestamp(value, label, nullable = false) {
  if (nullable && value === null) return null;
  const match = typeof value === "string" && /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,3}))?Z$/.exec(value);
  const ms = match ? Date.parse(value) : NaN;
  requireMetadata(Number.isFinite(ms) && new Date(ms).toISOString() === `${match[1]}.${(match[2] ?? "").padEnd(3, "0")}Z`,
    `Invalid or missing ${label}.`);
  return ms;
}

function state({ status, conclusion }, label) {
  requireMetadata(status === "completed" ? typeof conclusion === "string" && /^[a-z_]+$/.test(conclusion) : activeStatuses.has(status) && conclusion === null,
    `Invalid or missing ${label} status or conclusion.`);
}

function api(endpoint, ...options) {
  let raw;
  try {
    raw = execFileSync(process.env.GH_PATH || "gh", ["api", "--method", "GET", ...options, endpoint], {
      encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout: 30000, maxBuffer: 16 * 1024 * 1024,
    });
  } catch {
    throw new Error("GitHub Actions metadata unavailable. Check `gh auth status` and repository access, then retry.");
  }
  try { return JSON.parse(raw); } catch { throw new Error("GitHub returned invalid JSON."); }
}

function attemptJobs(pages, run) {
  const total = pages?.[0]?.total_count;
  requireMetadata(Array.isArray(pages) && Number.isSafeInteger(total) && total >= 0, "Missing workflow job count.");
  const ids = new Set();
  const tracked = [];
  for (const page of pages) {
    requireMetadata(page?.total_count === total && Array.isArray(page.jobs), "Invalid or changing workflow job pages. Retry the report.");
    for (const job of page.jobs) {
      requireMetadata(positiveInteger(job?.id) && !ids.has(job.id) && job.run_id === run.id && job.run_attempt === run.run_attempt && typeof job.name === "string" && job.name.length > 0,
        "Missing, duplicate, or mismatched workflow job metadata.");
      ids.add(job.id);
      if (job.name === "changes" || browserName.test(job.name)) tracked.push(job);
    }
  }
  requireMetadata(ids.size === total, "Incomplete workflow job pages. Retry the report.");
  return tracked;
}

function timing(job, runCreated, changes) {
  const label = `job ${job.id}`;
  state(job, label);
  const created = timestamp(job.created_at, `${label} created_at`);
  const recordedStart = timestamp(job.started_at, `${label} started_at`, true);
  const completed = timestamp(job.completed_at, `${label} completed_at`, true);
  requireMetadata(job.runner_id === null || positiveInteger(job.runner_id), `Invalid or missing ${label} runner_id.`);
  requireMetadata(created >= runCreated && (job.status === "completed" ? completed !== null && completed >= created : completed === null),
    `Inconsistent creation or completion time for ${label}.`);

  // GitHub can fill started_at for jobs that never acquired a runner.
  const unstarted = job.status !== "in_progress" && (job.status !== "completed" ||
    (job.runner_id === null && ["skipped", "cancelled", "startup_failure"].includes(job.conclusion)));
  const started = unstarted ? null : recordedStart;
  requireMetadata(unstarted || (job.runner_id !== null && started !== null && started >= created && (completed === null || completed >= started)),
    `Missing or inconsistent runner start time for ${label}.`);

  let eligible = null;
  if (job.name === "changes") {
    eligible = created;
  } else if (changes?.report.conclusion === "success" && job.conclusion !== "skipped") {
    const ready = Math.max(created, changes.completed);
    if (completed === null || completed >= ready) eligible = ready;
  }
  requireMetadata(started === null || (eligible !== null && started >= eligible),
    `Missing or inconsistent changes dependency completion for ${label}.`);
  return {
    completed,
    report: {
      id: job.id, name: job.name, status: job.status, conclusion: job.conclusion,
      createdAt: job.created_at, startedAt: started === null ? null : job.started_at, completedAt: job.completed_at,
      runnerId: job.runner_id,
      runToJobCreationSeconds: (created - runCreated) / 1000,
      dependencyCompletedAt: changes?.report.completedAt ?? null,
      eligibleAt: eligible === null ? null : new Date(eligible).toISOString(),
      runnerWaitSeconds: started === null ? null : (started - eligible) / 1000,
      executionSeconds: started === null || completed === null ? null : (completed - started) / 1000,
    },
  };
}

function report(repository, id, attempt) {
  const endpoint = `repos/${repository}/actions/runs/${id}/attempts/${attempt}`;
  const run = api(endpoint);
  requireMetadata(run?.id === id && run.run_attempt === attempt && run.path === ".github/workflows/ci.yml" && /^[0-9a-f]{40}$/i.test(run.head_sha),
    "GitHub did not return the requested CI workflow run and attempt.");
  state(run, "run");
  const created = timestamp(run.created_at, "run attempt created_at");
  const jobs = attemptJobs(api(`${endpoint}/jobs?per_page=100`, "--paginate", "--slurp"), run);
  const changesJobs = jobs.filter(job => job.name === "changes");
  const browserJobs = jobs.filter(job => browserName.test(job.name));
  requireMetadata(changesJobs.length <= 1 && new Set(browserJobs.map(job => job.name)).size === browserJobs.length,
    "Ambiguous changes or browser-regression jobs in this attempt.");
  requireMetadata(run.conclusion !== "success" || (changesJobs.length === 1 && browserJobs.length > 0),
    "Missing changes or browser-regression jobs in a successful CI attempt.");
  requireMetadata(run.status !== "completed" || jobs.every(job => job.status === "completed"),
    "A completed CI attempt still has active jobs. Retry the report.");
  const changes = changesJobs.length ? timing(changesJobs[0], created) : null;
  return {
    run: { repository, id, attempt, headSha: run.head_sha, status: run.status, conclusion: run.conclusion, createdAt: run.created_at },
    changes: changes?.report ?? null,
    browserRegression: browserJobs.sort((a, b) => a.name.localeCompare(b.name)).map(job => timing(job, created, changes).report),
  };
}

const args = process.argv.slice(2);
if (args.length === 1 && args[0] === "--help") {
  console.log(usage);
} else {
  const [repository, runId, runAttempt] = args;
  const [id, attempt] = [runId, runAttempt].map(Number);
  if (args.length !== 3 || !/^[\w-]+\/(?!\.{1,2}$)[\w.-]+$/.test(repository) ||
    !/^[1-9]\d*$/.test(runId) || !/^[1-9]\d*$/.test(runAttempt) || !positiveInteger(id) || !positiveInteger(attempt)) {
    console.error(usage);
    process.exitCode = 2;
  } else {
    try {
      console.log(JSON.stringify(report(repository, id, attempt), null, 2));
    } catch (error) {
      console.error(`ci-runner-wait: ${error.message}`);
      process.exitCode = 2;
    }
  }
}

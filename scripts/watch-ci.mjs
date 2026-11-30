import { execFileSync } from "node:child_process";

const args = process.argv.slice(2);
if (args.includes("--help")) {
  console.log("Usage: node scripts/watch-ci.mjs OWNER/REPO [HEAD_SHA] [--watch]\nReports the latest observed Actions run per workflow on HEAD. --watch polls for up to 10 minutes. Exit: 0 success/skipped, 1 pending/failure, 2 error.");
  process.exit(0);
}
const watch = args.at(-1) === "--watch";
if (watch) args.pop();
if (args.length < 1 || args.length > 2 || !/^[\w.-]+\/[\w.-]+$/.test(args[0]) || (args[1] && !/^[a-f\d]{40}$/i.test(args[1]))) {
  console.error("Usage: node scripts/watch-ci.mjs OWNER/REPO [HEAD_SHA] [--watch]");
  process.exit(2);
}

const [repo] = args;
const pendingStatuses = new Set(["queued", "in_progress", "waiting", "requested", "pending"]);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function api(endpoint) {
  let output;
  try {
    output = execFileSync(process.env.GH_PATH || "gh", ["api", "--paginate", "--slurp", endpoint], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout: 30000, maxBuffer: 16 * 1024 * 1024 });
  } catch {
    throw new Error("GitHub API request failed; check gh authentication and repository access");
  }
  return JSON.parse(output);
}

function snapshot(head) {
  const pages = api(`repos/${repo}/actions/runs?head_sha=${head}&per_page=100`);
  if (!Array.isArray(pages)) throw new Error("Invalid workflow runs response");
  const latest = new Map();
  for (const page of pages) {
    if (!Array.isArray(page.workflow_runs)) throw new Error("Invalid workflow runs response");
    for (const run of page.workflow_runs) {
      if (run.head_sha !== head) continue;
      if (!Number.isSafeInteger(run.id) || !Number.isSafeInteger(run.workflow_id) || !Number.isSafeInteger(run.run_attempt) || typeof run.name !== "string" || typeof run.status !== "string") throw new Error("Invalid workflow run");
      const previous = latest.get(run.workflow_id);
      if (!previous || run.id > previous.id || (run.id === previous.id && run.run_attempt > previous.run_attempt)) latest.set(run.workflow_id, run);
    }
  }
  const runs = [...latest.values()].sort((a, b) => a.name.localeCompare(b.name) || a.workflow_id - b.workflow_id);
  let pending = !runs.length;
  let failed = false;
  const lines = [];
  for (const run of runs) {
    let state;
    if (pendingStatuses.has(run.status)) {
      state = "pending";
      pending = true;
    } else if (run.status === "completed" && typeof run.conclusion === "string") {
      state = run.conclusion;
      if (state !== "success" && state !== "skipped" && state !== "neutral") failed = true;
    } else {
      throw new Error("Invalid workflow run status or conclusion");
    }
    lines.push(`${state}: ${run.name.replace(/[\r\n\t]/g, " ").slice(0, 120)} (run ${run.id}, attempt ${run.run_attempt})`);
  }
  return { pending, failed, lines };
}

try {
  const head = args[1] || execFileSync("git", ["rev-parse", "--verify", "HEAD^{commit}"], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout: 10000 }).trim();
  if (!/^[a-f\d]{40}$/i.test(head)) throw new Error("Unable to resolve HEAD SHA");
  const deadline = Date.now() + 600000;
  let result;
  do {
    result = snapshot(head);
    if (!watch || result.failed || !result.pending || Date.now() >= deadline) break;
    await sleep(Math.min(15000, deadline - Date.now()));
  } while (true);
  console.log(`${repo} ${head}: ${result.failed ? "failure" : result.pending ? "pending" : "complete"}`);
  result.lines.sort((a, b) => {
    const priority = (line) => {
      const state = line.slice(0, line.indexOf(":"));
      return state === "pending" ? 1 : ["success", "skipped", "neutral"].includes(state) ? 2 : 0;
    };
    return priority(a) - priority(b);
  });
  for (const line of result.lines.slice(0, 20)) console.log(line);
  if (result.lines.length > 20) console.log(`... ${result.lines.length - 20} more workflows`);
  if (!result.lines.length) console.log("pending: no workflow runs observed");
  if (result.pending || result.failed) process.exitCode = 1;
} catch (error) {
  console.error(`CI watcher failed: ${String(error.message).replace(/[\r\n]/g, " ").slice(0, 300)}`);
  process.exitCode = 2;
}

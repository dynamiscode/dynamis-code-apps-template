import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { checkReview } from "./check-pr-ux-review.mjs";

const localResults = {
  UX_REVIEW_VALID: [true, "UX review metadata is valid; this does not verify the reviewed journeys."],
  INVALID_ARGUMENTS: [false, "Run node scripts/check-current-pr-ux-review.mjs --local [--json]."],
  GIT_UNAVAILABLE: [false, "Check out the pull request branch and ensure Git is available."],
  PR_UNAVAILABLE: [false, "Authenticate gh and ensure the current branch has an accessible pull request."],
  INVALID_PR_METADATA: [false, "Check the current pull request metadata and try again."],
  STALE_HEAD: [false, "Check out the current pull request head and try again."],
  REVIEW_BLOCKED: [false, "Review the affected journeys and record evidence as described in docs/ux-review.md."],
};

function reviewFailure(error) {
  const failure = (subcode, action, detail = {}) => ({ code: "REVIEW_BLOCKED", subcode, action, ...detail });
  const states = "empty|populated|error|success|permission|long-content";
  let match;
  if (error === "UX review status must be reviewed or exempt; blocked reviews cannot pass") {
    return failure("INVALID_STATUS", "Set status to reviewed or exempt after completing the required review.");
  }
  match = /^Missing UX review field: (reason|revision|role|viewport|actions and outcomes|evidence|unresolved gaps|journey)$/.exec(error);
  if (match) return failure("MISSING_FIELD", `Provide the ${match[1]} field in the UX review.`, { field: match[1] });
  match = new RegExp(`^Missing UX review state (${states}) for journey: `).exec(error);
  if (match) return failure("MISSING_STATE", `Record the ${match[1]} state for each affected journey.`, { state: match[1] });
  match = new RegExp(`^Blocked UX review state: (${states})$`, "i").exec(error);
  if (match) {
    const state = match[1].toLowerCase();
    return failure("BLOCKED_STATE", `Resolve and record the ${state} state before merging.`, { state });
  }
  match = new RegExp(`^UX review state (${states}) must include a valid HTTPS artifact link$`, "i").exec(error);
  if (match) {
    const state = match[1].toLowerCase();
    return failure("MISSING_ARTIFACT", `Add a valid HTTPS artifact link for the ${state} state.`, { state });
  }
  if (error === "UX review evidence must include a valid HTTPS link") {
    return failure("MISSING_ARTIFACT", "Add a valid HTTPS evidence link.", { field: "evidence" });
  }
  if (/^(?:Updated )?UX review revision (?:must identify the current PR head commit|is unknown or ambiguous)(?:\n|$)/.test(error) ||
      error === "UX review revision update requires verified ancestry and only eligible nonvisual changes") {
    return failure("STALE_REVISION", "Review the current PR head or record a valid revision update as described in docs/ux-review.md.");
  }
  return failure("INVALID_REVIEW", localResults.REVIEW_BLOCKED[1]);
}

function localReview(args) {
  if (args[0] !== "--local" || args.length > 2 || (args.length === 2 && args[1] !== "--json")) {
    return "INVALID_ARGUMENTS";
  }
  const run = (command, commandArgs) => execFileSync(command, commandArgs, {
    encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 10000, maxBuffer: 1024 * 1024,
  }).trim();
  let branch;
  let head;
  try {
    branch = run("git", ["symbolic-ref", "--quiet", "--short", "HEAD"]);
    head = run("git", ["rev-parse", "--verify", "HEAD"]);
  } catch {
    return "GIT_UNAVAILABLE";
  }
  if (!branch || /[\x00-\x1f\x7f]/.test(branch) || !/^[0-9a-f]{40}$/.test(head)) return "GIT_UNAVAILABLE";

  let current;
  try {
    current = JSON.parse(run("gh", ["pr", "view", "--json", "number,headRefOid,headRefName,body"]));
  } catch {
    return "PR_UNAVAILABLE";
  }
  if (!Number.isSafeInteger(current?.number) || current.number < 1 ||
      typeof current.headRefName !== "string" || !current.headRefName ||
      typeof current.headRefOid !== "string" || !/^[0-9a-f]{40}$/.test(current.headRefOid) ||
      (current.body !== null && typeof current.body !== "string")) {
    return "INVALID_PR_METADATA";
  }
  if (current.headRefName !== branch || current.headRefOid !== head) return "STALE_HEAD";
  try {
    const error = checkReview(current.body, head);
    return error ? reviewFailure(error) : "UX_REVIEW_VALID";
  } catch {
    return reviewFailure("");
  }
}

export function currentPullRequest(event, repository, fetchPullRequest = (repo, number) =>
  JSON.parse(execFileSync("gh", ["api", `repos/${repo}/pulls/${number}`], {
    encoding: "utf8", stdio: ["ignore", "pipe", "ignore"],
  }))) {
  const number = event.number ?? event.pull_request?.number;
  const expectedHead = event.pull_request?.head?.sha;
  if (!/^[\w.-]+\/[\w.-]+$/.test(repository ?? "") || !Number.isSafeInteger(number) || number < 1 ||
      !/^[0-9a-f]{40}$/.test(expectedHead ?? "")) {
    throw new Error("Invalid pull request event metadata");
  }
  let current;
  try {
    current = fetchPullRequest(repository, number);
  } catch {
    throw new Error("Unable to fetch current pull request metadata");
  }
  if (current?.head?.sha !== expectedHead) throw new Error("PR head changed; run CI for the current head");
  return current;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  if (process.argv.slice(2).some((arg) => arg.startsWith("--"))) {
    const args = process.argv.slice(2);
    const result = localReview(args);
    const code = typeof result === "string" ? result : result.code;
    const [ok, defaultAction] = localResults[code];
    const { action, ...detail } = typeof result === "string" ? { action: defaultAction } : result;
    if (args.includes("--json")) console.log(JSON.stringify({ ok, code, action, ...detail }));
    else console.log(`${code}${detail.subcode ? ` (${detail.subcode})` : ""}: ${action}`);
    if (!ok) process.exitCode = 1;
  } else try {
    const event = JSON.parse(readFileSync(process.argv[2], "utf8"));
    const current = currentPullRequest(event, process.env.GITHUB_REPOSITORY);
    const error = checkReview(current.body, current.head.sha);
    if (error) throw new Error(error);
  } catch (error) {
    console.error(`UX review gate: ${error.message}\nReview the affected journeys and record evidence as described in docs/ux-review.md.`);
    process.exitCode = 1;
  }
}

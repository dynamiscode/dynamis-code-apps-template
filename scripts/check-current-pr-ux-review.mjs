import { execFileSync } from "node:child_process";
import { closeSync, constants, fstatSync, openSync, readFileSync, readSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { checkReview, formatReviewGateError } from "./check-pr-ux-review.mjs";

const localResults = {
  UX_REVIEW_VALID: [true, "UX review metadata is valid; this does not verify the reviewed journeys."],
  INVALID_ARGUMENTS: [false, "Run node scripts/check-current-pr-ux-review.mjs --local [--body-file PATH] [--verify-artifacts] [--json]."],
  INVALID_BODY_FILE: [false, "Provide a readable UTF-8 regular file no larger than 1 MiB."],
  ARTIFACT_INCONCLUSIVE: [false, "External evidence cannot be verified; verify it separately or use repository-hosted evidence."],
  ARTIFACT_UNSAFE: [false, "Use same-repository GitHub blob links with a full commit SHA and a safe file path."],
  ARTIFACT_UNAVAILABLE: [false, "Authenticate gh and ensure each repository evidence file is accessible."],
  GIT_UNAVAILABLE: [false, "Check out the pull request branch and ensure Git is available."],
  PR_UNAVAILABLE: [false, "Authenticate gh and ensure the current branch has an accessible pull request."],
  INVALID_PR_METADATA: [false, "Check the current pull request metadata and try again."],
  STALE_HEAD: [false, "Check out the current pull request head and try again."],
  REVIEW_BLOCKED: [false, "Review the affected journeys and record evidence as described in docs/design/review.md."],
};

function reviewFailure(error) {
  const failure = (subcode, action, detail = {}) => ({ code: "REVIEW_BLOCKED", subcode, action, ...detail });
  const states = "empty|populated|error|success|permission|long-content";
  const lines = String(error ?? "").split("\n");
  if (lines.some((line) => line.startsWith("Invalid UX review state"))) {
    return failure("INVALID_REVIEW", localResults.REVIEW_BLOCKED[1]);
  }
  const classify = (line) => {
    if (!line) return null;
    let match;
    if (line === "UX review status must be reviewed or exempt; blocked reviews cannot pass") {
      return failure("INVALID_STATUS", "Set status to reviewed or exempt after completing the required review.");
    }
    match = /^Missing UX review field: (reason|revision|role|viewport|actions and outcomes|evidence|unresolved gaps|journey)$/.exec(line);
    if (match) return failure("MISSING_FIELD", `Provide the ${match[1]} field in the UX review.`, { field: match[1] });
    match = new RegExp(`^Missing UX review state (${states}) for journey: `).exec(line);
    if (match) return failure("MISSING_STATE", `Record the ${match[1]} state for each affected journey.`, { state: match[1] });
    match = new RegExp(`^Blocked UX review state: (${states})$`, "i").exec(line);
    if (match) {
      const state = match[1].toLowerCase();
      return failure("BLOCKED_STATE", `Resolve and record the ${state} state before merging.`, { state });
    }
    match = new RegExp(`^UX review state (${states}) must include a valid HTTPS artifact link$`, "i").exec(line);
    if (match) {
      const state = match[1].toLowerCase();
      return failure("MISSING_ARTIFACT", `Add a valid HTTPS artifact link for the ${state} state.`, { state });
    }
    if (line === "UX review evidence must include a valid HTTPS link") {
      return failure("MISSING_ARTIFACT", "Add a valid HTTPS evidence link.", { field: "evidence" });
    }
    if (/^(?:Updated )?UX review revision (?:must identify the current PR head commit|is unknown or ambiguous)$/.test(line) ||
        line === "UX review revision update requires verified ancestry and only eligible nonvisual changes") {
      return failure("STALE_REVISION", "Review the current PR head or record a valid revision update as described in docs/design/review.md.");
    }
    return null;
  };
  const issues = lines.map(classify).filter(Boolean);
  if (issues.length) return issues.length > 1 ? { ...issues[0], issues } : issues[0];
  return failure("INVALID_REVIEW", localResults.REVIEW_BLOCKED[1]);
}

function readBody(path) {
  let fd;
  try {
    fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
    const stat = fstatSync(fd);
    if (!stat.isFile() || stat.size > 1024 * 1024) throw new Error();
    const buffer = Buffer.alloc(1024 * 1024 + 1);
    let size = 0;
    while (size < buffer.length) {
      const count = readSync(fd, buffer, size, buffer.length - size, null);
      if (!count) break;
      size += count;
    }
    if (size > 1024 * 1024) throw new Error();
    const body = new TextDecoder("utf-8", { fatal: true }).decode(buffer.subarray(0, size));
    if (body.includes("\0")) throw new Error();
    return body;
  } finally {
    if (fd !== undefined) closeSync(fd);
  }
}

function verifyArtifacts(body, run) {
  let visible = body ?? "";
  let previous;
  do {
    previous = visible;
    visible = visible.replace(/<!--(?:[\s\S]*?-->|[\s\S]*$)/g, "");
  } while (visible !== previous);
  const section = visible.match(/^## Browser UX review\s*$([\s\S]*?)(?=^## |$(?![\s\S]))/m)?.[1] ?? "";
  if (!/^[ \t]*-[ \t]*Status:[ \t]*reviewed[ \t]*$/im.test(section)) return null;
  const links = [];
  for (const match of section.matchAll(/^[ \t]*-[ \t]*(Evidence|State):[ \t]*(.*)$/gim)) {
    const value = match[1].toLowerCase() === "state" ? match[2].split("|")[3] ?? "" : match[2];
    links.push(...(value.match(/https:\/\/[^\s)>]+/gi) ?? []));
    if (links.length > 256) return "ARTIFACT_UNSAFE";
  }
  const targets = new Set();
  let repo;
  for (const link of links) {
    let url;
    try { url = new URL(link); } catch { return "ARTIFACT_UNSAFE"; }
    if (url.hostname !== "github.com") return "ARTIFACT_INCONCLUSIVE";
    if (!repo) {
      try {
        const current = JSON.parse(run("gh", ["repo", "view", "--json", "nameWithOwner,url"]));
        if (!/^[\w.-]+\/[\w.-]+$/.test(current.nameWithOwner) ||
            current.url !== `https://github.com/${current.nameWithOwner}`) return "ARTIFACT_UNAVAILABLE";
        repo = current.nameWithOwner;
      } catch {
        return "ARTIFACT_UNAVAILABLE";
      }
    }
    const prefix = `/${repo}/blob/`;
    const lines = /^#L([1-9]\d{0,8})(?:-L([1-9]\d{0,8}))?$/.exec(url.hash);
    if (url.hash && (!lines || (lines[2] && Number(lines[2]) < Number(lines[1])))) return "ARTIFACT_UNSAFE";
    if (url.protocol !== "https:" || url.username || url.password || url.port || url.search ||
        !url.pathname.startsWith(prefix)) return "ARTIFACT_UNSAFE";
    const target = url.pathname.slice(prefix.length);
    const match = /^([0-9a-f]{40})\/([A-Za-z0-9_.-]+(?:\/[A-Za-z0-9_.-]+)*)$/.exec(target);
    if (!match || link !== `https://github.com${prefix}${target}${url.hash}` ||
        match[2].split("/").some((part) => part === "." || part === "..")) return "ARTIFACT_UNSAFE";
    targets.add(target);
    if (targets.size > 20) return "ARTIFACT_UNSAFE";
  }
  for (const target of targets) {
    const sha = target.slice(0, 40);
    const path = target.slice(41);
    try {
      const file = JSON.parse(run("gh", ["api", "--hostname", "github.com",
        `repos/${repo}/contents/${path}?ref=${sha}`]));
      if (file?.type !== "file" || file.path !== path) return "ARTIFACT_UNAVAILABLE";
    } catch {
      return "ARTIFACT_UNAVAILABLE";
    }
  }
  return null;
}

function localReview(args) {
  if (args.shift() !== "--local") return "INVALID_ARGUMENTS";
  let bodyFile;
  let verify = false;
  let json = false;
  while (args.length) {
    const arg = args.shift();
    if (arg === "--body-file" && bodyFile === undefined && args.length && !args[0].startsWith("--")) bodyFile = args.shift();
    else if (arg === "--verify-artifacts" && !verify) verify = true;
    else if (arg === "--json" && !json) json = true;
    else return "INVALID_ARGUMENTS";
  }
  const run = (command, commandArgs) => execFileSync(command, commandArgs, {
    encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 10000, maxBuffer: 1024 * 1024,
  }).trim();
  let branch;
  let head;
  try {
    if (bodyFile === undefined) branch = run("git", ["symbolic-ref", "--quiet", "--short", "HEAD"]);
    head = run("git", ["rev-parse", "--verify", "HEAD"]);
  } catch {
    return "GIT_UNAVAILABLE";
  }
  if ((bodyFile === undefined && (!branch || /[\x00-\x1f\x7f]/.test(branch))) ||
      !/^[0-9a-f]{40}$/.test(head)) return "GIT_UNAVAILABLE";

  let body;
  if (bodyFile !== undefined) {
    try { body = readBody(bodyFile); } catch { return "INVALID_BODY_FILE"; }
  } else {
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
    body = current.body;
  }
  try {
    const error = checkReview(body, head);
    if (error) return reviewFailure(error);
    return (verify && verifyArtifacts(body, run)) || "UX_REVIEW_VALID";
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
    const result = localReview([...args]);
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
    console.error(formatReviewGateError(error));
    process.exitCode = 1;
  }
}

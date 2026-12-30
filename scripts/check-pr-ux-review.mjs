import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const stateNames = ["empty", "populated", "error", "success", "permission", "long-content"];
const missing = (value) => !value || /^(?:todo|tbd|n\/a|none provided)$/i.test(value);
const validLink = (value) => (value.match(/https:\/\/[^\s)>]+/gi) ?? []).some((link) => {
  try {
    const url = new URL(link);
    return url.protocol === "https:" && Boolean(url.hostname);
  } catch {
    return false;
  }
});

const git = (args) => execFileSync("git", args, { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();

function changedPaths(reviewed, head) {
  try {
    const paths = execFileSync("git", ["diff", "--name-only", "-z", "--no-renames", reviewed, head, "--"], {
      encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], maxBuffer: 1024 * 1024,
    }).split("\0").filter(Boolean);
    // Do not put control characters, terminal escapes, or arbitrary PR text in CI logs.
    const safe = paths.filter((path) => path.length <= 200 && /^[a-zA-Z0-9_./-]+$/.test(path));
    return safe.length ? `\nChanged paths (safe names only):\n${safe.slice(0, 100).join("\n")}` : "";
  } catch {
    return "";
  }
}

function backendPath(path) {
  return /^internal\/(?:catalog|clients|currency|engagement|files|identity|intake|jobs|portability|scheduling|transactions|platform\/(?:backup|database|id|mail|maintenance|secretbox|sourceaudit|telemetry))\/(?:[a-z0-9_]+\/)*[a-z0-9_]+\.go$/.test(path) &&
    !/(?:config|migrat|render|template|templ|locale|i18n|frontend|browser|handler|view|route|html|(?:^|[/_])ui(?:[/_.]|$))/i.test(path);
}

function bootstrapShutdownOnly(parent, commit) {
  const patch = git(["diff", "--unified=0", parent, commit, "--", "internal/bootstrap/app.go"]);
  const hunks = patch.split("\n").filter((line) => line.startsWith("@@"));
  return hunks.length > 0 &&
    hunks.every((line) => /^@@ .* @@ func \(a \*App\) Close\(\) error \{/.test(line)) &&
    !patch.split("\n").some((line) => /^[+-](?:func\b|})/.test(line));
}

function nonvisualUpdate(reviewed, head) {
  try {
    execFileSync("git", ["merge-base", "--is-ancestor", reviewed, head], { stdio: "ignore" });
    const commits = git(["rev-list", "--parents", `${reviewed}..${head}`]).split("\n");
    if (!commits.length || commits.some((line) => line.split(" ").length < 2)) return false;
    for (const line of commits) {
      const [commit, parent] = line.split(" ");
      const changes = execFileSync("git", ["diff", "--name-status", "-z", "--no-renames", parent, commit, "--"], {
        encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], maxBuffer: 1024 * 1024,
      }).split("\0");
      changes.pop();
      if (!changes.length || changes.length % 2) return false;
      for (let i = 0; i < changes.length; i += 2) {
        const [status, path] = changes.slice(i, i + 2);
        if (!["A", "M"].includes(status) ||
            !(/(?:^|\/)[^/]+_test\.go$/.test(path) ||
              /^scripts\/(?:[^/]+\/)*[^/]+\.(?:test|spec)\.(?:mjs|cjs|js)$/.test(path) ||
              /^(?:\.githooks\/pre-push|Makefile|docs\/(?:(?:architecture|contracts|design|development|domain|operations|template)\/)?[^/]+\.md|scripts\/(?:scaffold-smoke\.sh|webmcp-smoke\.sh|check-pr-ux-review\.mjs|check-current-pr-ux-review\.mjs|ui-sdk-verify\.mjs))$/.test(path) ||
              (path === "internal/bootstrap/app.go" && bootstrapShutdownOnly(parent, commit)) ||
              backendPath(path) ||
              /^\.github\/workflows\/[^/]+\.ya?ml$/.test(path))) return false;
      }
    }
    return true;
  } catch {
    return false;
  }
}

const initiativeFields = [
  "Initiative", "Level", "Previous model", "Replacement model", "Affected workflows",
  "Operations removed", "Capabilities preserved", "Alternatives", "Before evidence",
  "After evidence", "Migration", "Remaining work", "Independent review",
];

function checkInitiative(visible, errors) {
  const sections = visible.split(/^## UX transformation[ \t]*\r?$/m);
  if (sections.length !== 2) {
    errors.push("Expected exactly one ## UX transformation section");
    return;
  }
  const section = sections[1].split(/^## /m, 1)[0];
  const fields = new Map();
  for (const [, key, raw] of section.matchAll(/^- ([^:\r\n]+):([^\r\n]*)/gm)) {
    if (!initiativeFields.includes(key)) continue;
    if (fields.has(key)) errors.push(`Duplicate transformation field: ${key}`);
    fields.set(key, raw.trim());
  }
  for (const key of initiativeFields) {
    if (missing(fields.get(key))) errors.push(`Missing transformation field: ${key}`);
  }
  if (!["L4", "L5", "L6"].includes(fields.get("Level"))) errors.push("Expected transformation level L4, L5 or L6");
  if (fields.get("Previous model") === fields.get("Replacement model")) errors.push("Transformation models must differ");
  for (const key of ["Before evidence", "After evidence"]) {
    if (!validLink(fields.get(key) ?? "")) errors.push(`Expected HTTPS link for ${key}`);
  }
}

export function checkReview(body, head, resolveRevision = (revision) => git(["rev-parse", "--verify", `${revision}^{commit}`]), describeChanges = changedPaths) {
  let visible = body ?? "";
  let previous;
  do {
    previous = visible;
    visible = visible.replace(/<!--(?:[\s\S]*?-->|[\s\S]*$)/g, "");
  } while (visible !== previous);
  const section = visible.match(/^## Browser UX review\s*$([\s\S]*?)(?=^## |$(?![\s\S]))/m)?.[1] ?? "";
  const fields = new Map();
  const journeys = [];
  let orphanState = false;
  const errors = [];
  for (const match of section.matchAll(/^[ \t]*-[ \t]*(Status|Reason|Revision|Updated revision|Revision update reason|Revision update attestation|Journey|State|Role|Viewport|Actions and outcomes|Evidence|Unresolved gaps):[ \t]*(.*?)[ \t]*$/gim)) {
    const key = match[1].toLowerCase();
    const value = match[2].trim();
    if (key === "journey") {
      journeys.push({ name: value, states: [] });
      continue;
    }
    if (key === "state") {
      if (!journeys.length) orphanState = true;
      else journeys[journeys.length - 1].states.push(value);
      continue;
    }
    if (fields.has(key)) {
      errors.push(`Duplicate UX review field: ${key}`);
      continue;
    }
    fields.set(key, value);
  }
  const status = fields.get("status")?.toLowerCase();
  if (/^<!-- ux-transformation-hunt:v2 -->[ \t]*\r?$/m.test(body ?? "")) {
    checkInitiative(visible, errors);
  }
  if (status !== "reviewed" && status !== "exempt") {
    errors.push("UX review status must be reviewed or exempt; blocked reviews cannot pass");
    return errors.join("\n");
  }
  if (status === "exempt") {
    if (missing(fields.get("reason"))) errors.push("Missing UX review field: reason");
    return errors.length ? errors.join("\n") : null;
  }
  const required = ["revision", "role", "viewport", "actions and outcomes", "evidence", "unresolved gaps"];
  for (const key of required) {
    if (missing(fields.get(key))) errors.push(`Missing UX review field: ${key}`);
  }
  const revision = fields.get("revision")?.toLowerCase();
  if (!missing(fields.get("revision"))) {
    if (!/^[0-9a-f]{7,40}$/.test(revision) || !/^[0-9a-f]{40}$/.test(head ?? "")) {
      errors.push("UX review revision must identify the current PR head commit");
    } else {
      let reviewed;
      try {
        reviewed = resolveRevision(revision);
        if (!/^[0-9a-f]{40}$/.test(reviewed)) throw new Error("Invalid resolved revision");
      } catch {
        errors.push("UX review revision is unknown or ambiguous");
      }
      if (reviewed) {
        const updatedRevision = fields.get("updated revision");
        const updateReason = fields.get("revision update reason");
        const attestation = fields.get("revision update attestation");
        if (updatedRevision !== undefined || updateReason !== undefined || attestation !== undefined) {
          const before = errors.length;
          if (missing(updatedRevision) || missing(updateReason)) errors.push("A revision update requires an updated revision and a human reason");
          if (attestation?.toLowerCase() !== "rendered and interactive behavior unchanged") errors.push("A revision update requires an explicit rendered and interactive behavior attestation");
          if (!missing(updatedRevision)) {
            if (!/^[0-9a-f]{7,40}$/i.test(updatedRevision)) {
              errors.push("Updated UX review revision must identify the current PR head commit");
            } else {
              try {
                if (resolveRevision(updatedRevision.toLowerCase()) !== head) errors.push("Updated UX review revision must identify the current PR head commit");
              } catch {
                errors.push("Updated UX review revision is unknown or ambiguous");
              }
            }
          }
          if (errors.length === before && reviewed !== head && !nonvisualUpdate(reviewed, head)) {
            errors.push("UX review revision update requires verified ancestry and only eligible nonvisual changes");
          }
        } else if (reviewed !== head) {
          errors.push(`UX review revision must identify the current PR head commit\nReviewed SHA: ${reviewed}\nCurrent SHA: ${head}${describeChanges(reviewed, head)}`);
        }
      }
    }
  }
  if (!missing(fields.get("evidence")) && !validLink(fields.get("evidence"))) {
    errors.push("UX review evidence must include a valid HTTPS link");
  }
  if (!journeys.length) errors.push("Missing UX review field: journey");
  if (orphanState) errors.push("UX review state must follow a journey");
  const journeyNames = new Set();
  for (const journey of journeys) {
    if (missing(journey.name)) {
      errors.push("Missing UX review field: journey");
    } else if (journeyNames.has(journey.name.toLowerCase())) {
      errors.push(`Duplicate UX review journey: ${journey.name}`);
    } else {
      journeyNames.add(journey.name.toLowerCase());
    }
    const states = new Set();
    for (const state of journey.states) {
      const parts = state.split("|").map((part) => part.trim());
      const [name, classification, detail, artifact] = parts;
      const normalizedName = name?.toLowerCase();
      if (!stateNames.includes(normalizedName)) {
        errors.push(`Invalid UX review state: ${name}`);
        continue;
      }
      if (states.has(normalizedName)) {
        errors.push(`Duplicate UX review state: ${name}`);
        continue;
      }
      states.add(normalizedName);
      if (classification?.toLowerCase() === "blocked") {
        errors.push(`Blocked UX review state: ${name}`);
        continue;
      }
      if (!["exercised", "not applicable"].includes(classification?.toLowerCase()) || missing(detail)) {
        errors.push(`Invalid UX review state classification or detail: ${name}`);
        continue;
      }
      if (classification.toLowerCase() === "exercised") {
        if (parts.length !== 4 || !validLink(artifact)) errors.push(`UX review state ${name} must include a valid HTTPS artifact link`);
      } else if (parts.length !== 3) {
        errors.push(`Invalid UX review state: ${name}`);
      }
    }
    for (const name of stateNames) {
      if (!states.has(name)) errors.push(`Missing UX review state ${name} for journey: ${journey.name}`);
    }
  }
  return errors.length ? errors.join("\n") : null;
}

function classifyReviewLine(line) {
  const states = stateNames.join("|");
  if (line === "UX review status must be reviewed or exempt; blocked reviews cannot pass") {
    return { subcode: "INVALID_STATUS", field: "status" };
  }
  let match = /^Missing UX review field: (reason|revision|role|viewport|actions and outcomes|evidence|unresolved gaps|journey)$/.exec(line);
  if (match) return { subcode: "MISSING_FIELD", field: match[1] };
  match = new RegExp(`^Missing UX review state (${states}) for journey: `).exec(line);
  if (match) return { subcode: "MISSING_STATE", field: "state", state: match[1] };
  match = new RegExp(`^Blocked UX review state: (${states})$`, "i").exec(line);
  if (match) return { subcode: "BLOCKED_STATE", field: "state", state: match[1].toLowerCase() };
  match = new RegExp(`^UX review state (${states}) must include a valid HTTPS artifact link$`, "i").exec(line);
  if (match) return { subcode: "MISSING_ARTIFACT", field: "state", state: match[1].toLowerCase() };
  if (line === "UX review evidence must include a valid HTTPS link") {
    return { subcode: "MISSING_ARTIFACT", field: "evidence" };
  }
  if (/^(?:Updated )?UX review revision (?:must identify the current PR head commit|is unknown or ambiguous)$/.test(line) ||
      line === "UX review revision update requires verified ancestry and only eligible nonvisual changes") {
    return { subcode: "STALE_REVISION", field: "revision" };
  }
  if (/^(?:Invalid UX review|Duplicate UX review|A revision update|UX review state must follow a journey)/.test(line)) {
    return { subcode: "INVALID_REVIEW" };
  }
  return null;
}

export function formatReviewGateError(error) {
  const lines = String(error?.message ?? error).split("\n");
  return [
    "UX review gate failed:",
    ...lines.flatMap((line) => {
      const issue = classifyReviewLine(line);
      if (!issue) return [line];
      const detail = issue.field ? ` (field: ${issue.field})` : "";
      return [`${issue.subcode}${detail}: ${line}`];
    }),
    "",
    "Review docs/design/review.md and update the PR body's `## Browser UX review` section.",
    "Validate locally: node scripts/check-current-pr-ux-review.mjs --local --json",
    'Reproduce from a pull request event payload: node scripts/check-pr-ux-review.mjs "$GITHUB_EVENT_PATH"',
  ].join("\n");
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const event = JSON.parse(readFileSync(process.argv[2], "utf8"));
    const error = checkReview(event.pull_request?.body, event.pull_request?.head?.sha);
    if (error) throw new Error(error);
  } catch (error) {
    console.error(formatReviewGateError(error));
    process.exitCode = 1;
  }
}

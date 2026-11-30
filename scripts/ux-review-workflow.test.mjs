import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const checker = fileURLToPath(new URL("./check-current-pr-ux-review.mjs", import.meta.url));
const offlineChecker = fileURLToPath(new URL("./check-pr-ux-review.mjs", import.meta.url));
const exempt = "## Browser UX review\n- Status: exempt\n- Reason: Server-only change\n";
const review = (sha) => `## Browser UX review
- Status: reviewed
- Revision: ${sha}
- Journey: Account
${["empty", "populated", "error", "success", "permission", "long-content"].map((state) => `- State: ${state} | not applicable | Not relevant`).join("\n")}
- Role: owner
- Viewport: desktop
- Actions and outcomes: Opened account.
- Evidence: https://example.org/evidence
- Unresolved gaps: none
`;

test("browser smoke runs before UX evidence is checked even after a smoke failure", () => {
  const workflow = readFileSync(new URL("../.github/workflows/ci.yml", import.meta.url), "utf8");
  const accessibility = workflow.split("\n  accessibility:\n")[1]?.split("\n  source-vulnerabilities:")[0];
  assert.ok(accessibility);
  const smoke = accessibility.indexOf("make webmcp-smoke");
  const gate = accessibility.indexOf("Require browser UX evidence");
  assert.ok(smoke >= 0 && gate > smoke);
  assert.match(accessibility, /if: always\(\) && github\.event_name == 'pull_request' && needs\.changes\.outputs\.ux == 'true'/);
});

test("reruns use current PR metadata and reject stale or unverifiable heads", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "ux-gate-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const git = (...args) => execFileSync("git", args, { cwd: dir, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();
  git("init", "-q");
  git("config", "user.name", "UX gate test");
  git("config", "user.email", "ux-gate@example.org");
  writeFileSync(join(dir, "initial"), "initial");
  git("add", "initial");
  git("commit", "-qm", "initial");
  const reviewedHead = git("rev-parse", "HEAD");
  git("checkout", "-qb", "feature");
  writeFileSync(join(dir, "feature-file"), "feature");
  git("add", "feature-file");
  git("commit", "-qm", "feature");
  const featureHead = git("rev-parse", "HEAD");
  git("checkout", "-q", "--detach", reviewedHead);
  writeFileSync(join(dir, "other-file"), "other");
  writeFileSync(join(dir, "unsafe\nsecret"), "private");
  git("add", "other-file", "unsafe\nsecret");
  git("commit", "-qm", "other");
  git("merge", "--no-ff", "-qm", "merge", featureHead);
  const mergeHead = git("rev-parse", "HEAD");

  const bin = join(dir, "bin");
  mkdirSync(bin);
  const gh = join(bin, "gh");
  writeFileSync(gh, '#!/bin/sh\n[ "$FAIL_GH" != 1 ] || exit 1\ncat "$FAKE_PR"\n');
  chmodSync(gh, 0o755);
  const eventPath = join(dir, "event.json");
  const prPath = join(dir, "pr.json");
  const event = (sha, body = exempt) => writeFileSync(eventPath, JSON.stringify({ number: 42, pull_request: { head: { sha }, body } }));
  const current = (sha, body) => writeFileSync(prPath, JSON.stringify({ head: { sha }, body }));
  const run = (extra = {}) => spawnSync(process.execPath, [checker, eventPath], {
    cwd: dir, encoding: "utf8",
    env: { ...process.env, PATH: `${bin}:${process.env.PATH}`, GITHUB_REPOSITORY: "example/repo", FAKE_PR: prPath, ...extra },
  });

  event(reviewedHead, "## Browser UX review\n- Status: blocked\n");
  current(reviewedHead, exempt);
  assert.equal(run().status, 0, "a rerun uses the updated PR body");
  current(reviewedHead, "## Browser UX review\n- Status: blocked\n");
  assert.notEqual(run().status, 0, "an outdated event body cannot pass");
  current(reviewedHead, review(reviewedHead));
  assert.equal(run().status, 0, "a review at the unchanged head passes");

  current(mergeHead, exempt);
  let result = run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /head changed/i);
  event(mergeHead);
  current(mergeHead, review(featureHead));
  result = run();
  assert.notEqual(result.status, 0);
  assert.ok(result.stderr.includes(`Reviewed SHA: ${featureHead}`));
  assert.ok(result.stderr.includes(`Current SHA: ${mergeHead}`));
  assert.match(result.stderr, /other-file/);
  assert.doesNotMatch(result.stderr, /unsafe|secret|UI unchanged/i);
  current(mergeHead, review("0000000000000000000000000000000000000000"));
  assert.match(run().stderr, /unknown or ambiguous/);
  current(mergeHead, exempt);
  result = run({ FAIL_GH: "1" });
  assert.equal(spawnSync(process.execPath, [offlineChecker, eventPath], {
    cwd: dir, encoding: "utf8", env: { ...process.env, PATH: bin },
  }).status, 0, "the offline checker still accepts an event without network access");
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /unable to fetch/i);
});

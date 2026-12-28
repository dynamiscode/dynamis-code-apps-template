import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, mkdirSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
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

test("local preflight fails closed without exposing PR content or command errors", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "ux-local-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const bin = join(dir, "bin");
  mkdirSync(bin);
  const git = join(bin, "git");
  const gh = join(bin, "gh");
  writeFileSync(git, '#!/bin/sh\n[ "$FAIL_GIT" != 1 ] || { echo secret >&2; exit 1; }\ncase "$1" in symbolic-ref) printf "%s" "$BRANCH";; rev-parse) case "$3" in b*) printf "%s" "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";; *) printf "%s" "$HEAD_SHA";; esac;; *) exit 1;; esac\n');
  writeFileSync(gh, '#!/bin/sh\n[ "$1 $2 $3 $4" = "pr view --json number,headRefOid,headRefName,body" ] || exit 2\n[ "$FAIL_GH" != 1 ] || { echo secret >&2; exit 1; }\nif [ -n "$PR_FILE" ]; then /bin/cat "$PR_FILE"; else printf "%s" "$PR_JSON"; fi\n');
  chmodSync(git, 0o755);
  chmodSync(gh, 0o755);
  const head = "a".repeat(40);
  const pr = { number: 42, headRefName: "feature", headRefOid: head, body: exempt };
  const run = (overrides = {}, args = ["--local", "--json"]) => spawnSync(process.execPath, [checker, ...args], {
    cwd: dir, encoding: "utf8",
    env: { PATH: bin, BRANCH: "feature", HEAD_SHA: head, PR_JSON: JSON.stringify(pr), ...overrides },
  });
  const expect = (code, overrides, args) => {
    const result = run(overrides, args);
    const output = JSON.parse(result.stdout);
    assert.equal(output.code, code);
    assert.equal(output.ok, code === "UX_REVIEW_VALID");
    assert.equal(result.status, output.ok ? 0 : 1);
    assert.equal(typeof output.action, "string");
    assert.doesNotMatch(result.stdout + result.stderr, /secret|attacker-content/);
    return result;
  };

  expect("UX_REVIEW_VALID");
  expect("UX_REVIEW_VALID", { PR_JSON: JSON.stringify({ ...pr, body: review(head) }) });
  expect("REVIEW_BLOCKED", { PR_JSON: JSON.stringify({ ...pr, body: "attacker-content" }) });
  const failure = (body) => JSON.parse(expect("REVIEW_BLOCKED", { PR_JSON: JSON.stringify({ ...pr, body }) }).stdout);
  assert.equal(failure("attacker-content").subcode, "INVALID_STATUS");
  const multiple = failure(review(head).replace("- Role: owner\n", "").replace("- Viewport: desktop\n", ""));
  assert.deepEqual(
    (({ subcode, field }) => ({ subcode, field }))(multiple),
    { subcode: "MISSING_FIELD", field: "role" },
  );
  assert.deepEqual(
    multiple.issues.map(({ subcode, field }) => ({ subcode, field })),
    [
      { subcode: "MISSING_FIELD", field: "role" },
      { subcode: "MISSING_FIELD", field: "viewport" },
    ],
  );
  assert.deepEqual(
    (({ subcode, field }) => ({ subcode, field }))(failure(exempt.replace("- Reason: Server-only change\n", ""))),
    { subcode: "MISSING_FIELD", field: "reason" },
  );
  assert.deepEqual(
    (({ subcode, state }) => ({ subcode, state }))(failure(review(head).replace("- State: error | not applicable | Not relevant\n", ""))),
    { subcode: "MISSING_STATE", state: "error" },
  );
  assert.equal(failure(review(head).replace("error | not applicable | Not relevant", "error | blocked | attacker-content")).subcode, "BLOCKED_STATE");
  assert.equal(failure(review(head).replace("error | not applicable | Not relevant", "error | exercised | Opened")).subcode, "MISSING_ARTIFACT");
  assert.equal(failure(review("b".repeat(40))).subcode, "STALE_REVISION");
  assert.equal(failure(review(head).replace("https://example.org/evidence", "invalid")).field, "evidence");
  assert.equal(failure(review(head).replace("error | not applicable | Not relevant", "attacker-content | exercised | x")).subcode, "INVALID_REVIEW");
  expect("STALE_HEAD", { PR_JSON: JSON.stringify({ ...pr, headRefOid: "b".repeat(40) }) });
  expect("STALE_HEAD", { PR_JSON: JSON.stringify({ ...pr, headRefName: "other" }) });
  expect("PR_UNAVAILABLE", { FAIL_GH: "1" });
  expect("PR_UNAVAILABLE", { PR_JSON: "not json secret" });
  const oversized = join(dir, "oversized");
  writeFileSync(oversized, "x".repeat(1024 * 1024 + 1));
  expect("PR_UNAVAILABLE", { PR_FILE: oversized });
  for (const invalid of [null, {}, { ...pr, number: 0 }, { ...pr, headRefOid: "bad" }, { ...pr, headRefOid: [head] }, { ...pr, body: 4 }]) {
    expect("INVALID_PR_METADATA", { PR_JSON: JSON.stringify(invalid) });
  }
  expect("REVIEW_BLOCKED", { PR_JSON: JSON.stringify({ ...pr, body: null }) });
  expect("GIT_UNAVAILABLE", { FAIL_GIT: "1" });
  expect("GIT_UNAVAILABLE", { BRANCH: "" });
  expect("GIT_UNAVAILABLE", { HEAD_SHA: "bad" });
  expect("INVALID_ARGUMENTS", {}, ["--local", "--json", "extra"]);
  expect("INVALID_ARGUMENTS", {}, ["--json", "--local"]);
  const human = run({}, ["--local"]);
  assert.equal(human.status, 0);
  assert.match(human.stdout, /^UX_REVIEW_VALID:/);
});

test("proposed body validates local HEAD and verifies only safe repository artifacts", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "ux-proposed-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const bin = join(dir, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "git"), '#!/bin/sh\n[ "$1" = rev-parse ] || exit 1\ncase "$3" in b*) printf "%040d" 0 | tr 0 b;; *) printf "%s" "$HEAD_SHA";; esac\n');
  writeFileSync(join(bin, "gh"), `#!/bin/sh
case "$1 $2" in
  "repo view") printf '%s' '{"nameWithOwner":"example/repo","url":"https://github.com/example/repo"}';;
  "api --hostname")
    printf '%s\\n' "$4" >> "$CALLS"
    [ "$FAIL_ARTIFACT" != 1 ] || { echo secret >&2; exit 1; }
    printf '%s' "$ARTIFACT_JSON";;
  *) echo secret >&2; exit 1;;
esac
`);
  chmodSync(join(bin, "git"), 0o755);
  chmodSync(join(bin, "gh"), 0o755);
  const head = "a".repeat(40);
  const bodyPath = join(dir, "body");
  const calls = join(dir, "calls");
  const link = `https://github.com/example/repo/blob/${head}/evidence/screen.png`;
  const run = (body, extra = {}, flags = ["--verify-artifacts"]) => {
    if (body !== undefined) writeFileSync(bodyPath, body);
    const result = spawnSync(process.execPath, [checker, "--local", "--body-file", bodyPath, ...flags, "--json"], {
      cwd: dir, encoding: "utf8",
      env: { ...process.env, PATH: `${bin}:${process.env.PATH}`, HEAD_SHA: head, CALLS: calls,
        ARTIFACT_JSON: JSON.stringify({ type: "file", path: "evidence/screen.png" }), ...extra },
    });
    assert.doesNotMatch(result.stdout + result.stderr, /secret|attacker-content/);
    const output = JSON.parse(result.stdout);
    assert.equal(result.status, output.ok ? 0 : 1);
    return output;
  };
  const body = review(head).replace("https://example.org/evidence", link);
  assert.equal(run(body).code, "UX_REVIEW_VALID");
  assert.match(readFileSync(calls, "utf8"), new RegExp(`repos/example/repo/contents/evidence/screen\\.png\\?ref=${head}`));
  assert.equal(run(body, { FAIL_ARTIFACT: "1" }).code, "ARTIFACT_UNAVAILABLE");
  assert.equal(run(body, { ARTIFACT_JSON: '{"type":"dir","path":"evidence/screen.png"}' }).code, "ARTIFACT_UNAVAILABLE");
  assert.equal(run(body, { ARTIFACT_JSON: '{"type":"file","path":"other"}' }).code, "ARTIFACT_UNAVAILABLE");
  assert.equal(run(review(head)).code, "ARTIFACT_INCONCLUSIVE");
  assert.equal(run(review(head), {}, []).code, "UX_REVIEW_VALID");
  assert.equal(run(review("b".repeat(40))).subcode, "STALE_REVISION");
  assert.equal(run("attacker-content").code, "REVIEW_BLOCKED");
  for (const unsafe of [
    `https://github.com/other/repo/blob/${head}/evidence/screen.png`,
    "https://github.com/example/repo/blob/main/evidence/screen.png",
    `${link}?token=secret`, `${link}#fragment`,
    `https://github.com/example/repo/blob/${head}/evidence/%2e%2e/screen.png`,
    `https://user:secret@github.com/example/repo/blob/${head}/evidence/screen.png`,
  ]) assert.equal(run(body.replace(link, unsafe)).code, "ARTIFACT_UNSAFE");
  const exercised = body.replace("error | not applicable | Not relevant", `error | exercised | Opened | ${link}`);
  assert.equal(run(exercised).code, "UX_REVIEW_VALID");
  assert.equal(run(exercised.replace(`Opened | ${link}`, "Opened | https://example.org/private")).code, "ARTIFACT_INCONCLUSIVE");
  const references = count => Array.from({ length: count }, (_, i) => `${link}#L${i+1}-L${i+2}`).join(" ");
  writeFileSync(calls, "");
  assert.equal(run(body.replace(link, references(256))).code, "UX_REVIEW_VALID");
  assert.equal(readFileSync(calls, "utf8").match(/contents\/evidence/g)?.length, 1);
  assert.equal(run(body.replace(link, references(257))).code, "ARTIFACT_UNSAFE");
  assert.equal(run(body.replace(link, Array.from({ length: 21 }, (_, i) => link + i).join(" "))).code, "ARTIFACT_UNSAFE");
  for (const suffix of ["#L0", "#L3-L2", "#L2?x", "#L1#L2", "#L1000000000"]) {
    assert.equal(run(body.replace(link, link + suffix)).code, "ARTIFACT_UNSAFE");
  }
  assert.equal(run(exempt).code, "UX_REVIEW_VALID");
  assert.equal(run(Buffer.from([0xff])).code, "INVALID_BODY_FILE");
  assert.equal(run("x".repeat(1024 * 1024 + 1)).code, "INVALID_BODY_FILE");
  assert.equal(run("x\0y").code, "INVALID_BODY_FILE");
  rmSync(bodyPath);
  assert.equal(run(undefined).code, "INVALID_BODY_FILE");
  symlinkSync(calls, bodyPath);
  assert.equal(run(undefined).code, "INVALID_BODY_FILE");
  rmSync(bodyPath);
  mkdirSync(bodyPath);
  assert.equal(run(undefined).code, "INVALID_BODY_FILE");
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

function workflow(name) {
  return readFileSync(fileURLToPath(new URL(`../.github/workflows/${name}`, import.meta.url)), "utf8");
}

function jobBlock(text, name) {
  const match = new RegExp(`^  ${name}:\\r?$`, "m").exec(text);
  assert.ok(match, `missing job ${name}`);
  const rest = text.slice(match.index + match[0].length);
  const next = /^  [a-z][a-z0-9-]*:\r?$/m.exec(rest);
  return next ? rest.slice(0, next.index) : rest;
}

test("PR CI runs fast checks by default and gates heavy jobs on automatic path tiers", () => {
  const ci = workflow("ci.yml");
  const fast = jobBlock(ci, "fast");
  assert.match(fast, /needs: changes/);
  assert.match(fast, /uses: oven-sh\/setup-bun@[0-9a-f]{40} # v\d+\.\d+\.\d+/);
  assert.match(fast, /bun-version: 1\.4\.5/);
  assert.match(fast, /run: make fast-check/);
  for (const forbidden of ["postgres", "playwright", "storybook", "scaffold-smoke", "trivy", "sbom", "vuln-check", "codeql", "docker"]) {
    assert.doesNotMatch(fast, new RegExp(forbidden, "i"), `fast job must not run ${forbidden}`);
  }
  const changes = jobBlock(ci, "changes");
  for (const output of ["docs", "full", "go", "checks", "scaffold", "container"]) {
    assert.match(changes, new RegExp(`${output}:.*steps\\.paths\\.outputs\\.${output}`));
  }
  const tiered = {
    "go": /needs\.changes\.outputs\.go == 'true'/,
    "go-lint": /needs\.changes\.outputs\.go == 'true'/,
    "go-test": /needs\.changes\.outputs\.go == 'true'/,
    "go-build": /needs\.changes\.outputs\.go == 'true'/,
    "go-checks": /needs\.changes\.outputs\.checks == 'true'/,
    "scaffold-smoke": /needs\.changes\.outputs\.scaffold == 'true'/,
    "storybook": /needs\.changes\.outputs\.web == 'true'/,
    "template-smoke": /needs\.changes\.outputs\.web == 'true'/,
    "go-race": /needs\.changes\.outputs\.go == 'true'/,
    "go-web": /needs\.changes\.outputs\.go == 'true'/,
    "go-scaffold": /needs\.changes\.outputs\.go == 'true'/,
    "postgres": /needs\.changes\.outputs\.go == 'true'/,
    "postgres-shards": /needs\.changes\.outputs\.go == 'true'/,
    "accessibility": /needs\.changes\.outputs\.web == 'true'/,
    "browser-smoke": /needs\.changes\.outputs\.web == 'true'/,
    "browser-regression": /needs\.changes\.outputs\.web == 'true'/,
    "source-vulnerabilities": /needs\.changes\.outputs\.go == 'true'/,
    "secrets-and-workflows": /needs\.changes\.outputs\.checks == 'true'/,
    "container": /needs\.changes\.outputs\.container == 'true'/,
  };
  for (const [name, pattern] of Object.entries(tiered)) {
    assert.match(jobBlock(ci, name), pattern, `${name} must require its automatic path tier`);
  }
  assert.doesNotMatch(ci, /full-ci|labels\.\*\.name/);
  assert.match(ci, /^  workflow_dispatch:$/m);
  assert.match(ci, /^  schedule:$/m);
  assert.match(ci, /^  push:\n    branches: \[main\]$/m);
  assert.match(ci, /^concurrency:\n  group: .*github\.event_name == 'push' && github\.ref_name.*\n  cancel-in-progress: .*github\.event_name == 'push'/m);
  assert.match(ci, /types: \[opened, synchronize, reopened\]/);
  assert.match(jobBlock(ci, "changes"), /check-review-images\.mjs \. --pr-merge/);
  assert.match(jobBlock(ci, "go"), /action-semantic-pull-request@/);
});

test("source security and UX review use automatic path tiers without labels", () => {
  const security = workflow("source-security.yml");
  assert.match(security, /^  workflow_dispatch:$/m);
  assert.match(security, /^  release:$/m);
  assert.match(security, /^  push:\n    branches: \[main\]$/m);
  assert.match(security, /^concurrency:\n  group: .*github\.event_name == 'push' && github\.ref_name.*\n  cancel-in-progress: .*github\.event_name == 'push'/m);
  assert.match(security, /pull_request:\n    types: \[opened, synchronize, reopened\]/);
  assert.doesNotMatch(security, /full-ci|labels\.\*\.name/);
  assert.match(jobBlock(security, "changes"), /scripts\/ci-paths\.sh/);
  assert.match(jobBlock(security, "codeql-go"), /needs\.changes\.outputs\.go == 'true'/);
  assert.match(jobBlock(security, "codeql-javascript"), /needs\.changes\.outputs\.codeql_js == 'true'/);
  assert.match(jobBlock(security, "fuzz-smoke"), /needs\.changes\.outputs\.go == 'true'/);

  const ux = workflow("ux-review.yml");
  assert.match(ux, /types: \[opened, synchronize, reopened, edited\]/);
  assert.match(jobBlock(ux, "changes"), /github.event.action == 'edited'/);
  assert.match(jobBlock(ux, "changes"), /action-semantic-pull-request@/);
  assert.match(ux, /^  workflow_dispatch:$/m);
  assert.match(ux, /^  release:$/m);
  assert.doesNotMatch(ux, /full-ci|labels\.\*\.name/);
  assert.match(jobBlock(ux, "changes"), /scripts\/ci-paths\.sh/);
  const uxJob = jobBlock(ux, "ux-review");
  assert.match(ux, /group: .*github.event.action == 'edited' && github.run_id/);
  assert.match(uxJob, /check-current-pr-ux-review\.mjs/);
  assert.match(uxJob, /needs\.changes\.outputs\.ux == 'true'/);
  assert.match(uxJob, /if: github\.event_name == 'workflow_dispatch'/);
  assert.match(uxJob, /if: github\.event_name == 'pull_request'/);
});

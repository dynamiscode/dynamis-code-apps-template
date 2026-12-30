import assert from "node:assert/strict";
import test from "node:test";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { checkReview, formatReviewGateError } from "./check-pr-ux-review.mjs";

const head = "abc1234567890123456789012345678901234567";
const resolve = (revision) => {
  if (head.startsWith(revision)) return head;
  throw new Error("unknown or ambiguous");
};
const check = (body, sha = head) => checkReview(body, sha, resolve, () => "");

const reviewed = `## Browser UX review
- Status: reviewed
- Revision: abc1234
- Journey: Record a transaction and return to history
- State: empty | exercised | Opened empty history | https://example.org/review/empty
- State: populated | exercised | Found the transaction | https://example.org/review/populated
- State: error | not applicable | No error interaction in this journey
- State: success | exercised | Saved and saw confirmation | https://example.org/review/success
- State: permission | exercised | Restricted role could not save | https://example.org/review/permission
- State: long-content | exercised | Read a long description on a narrow screen | https://example.org/review/long
- Role: owner
- Viewport: desktop and narrow
- Evidence: https://github.com/example/repo/pull/1#issuecomment-1
- Unresolved gaps: none
- Actions and outcomes: Recorded a transaction and saw it in history.
## Safety and scope
`;

test("Hunt v2 requires a distinct transformation alongside browser review", () => {
  const marker = "<!-- ux-transformation-hunt:v2 -->";
  const example = readFileSync(new URL("../docs/design/review.md", import.meta.url), "utf8")
    .split("```markdown\n")[1].split("```")[0];
  assert.ok(example.startsWith(marker));
  const body = example + reviewed;
  assert.equal(check(body), null);
  assert.equal(check(marker.replace("v2", "v1") + "\n" + reviewed), null);
  assert.match(check(marker + "\n" + reviewed), /exactly one/);
  assert.match(check(body + example), /exactly one/);
  assert.match(check(body.replace("L4", "L3")), /level L4/);
  assert.match(check(body.replace("L4", "L5\n- Level: L6")), /Duplicate transformation/);
  assert.match(check(body.replace(/- Independent review:.*/, "- Independent review: TBD")), /Missing transformation/);
  assert.match(check(body.replace("https:", "http:")), /HTTPS link/);
  assert.match(check(body.replace(/model:.*/g, "model: same")), /models must differ/);
  assert.match(check(body.replace("reviewed", "blocked")), /blocked reviews/);
});

test("accepts a complete review or an explained non-visual exemption", () => {
  assert.equal(check(reviewed), null);
  assert.equal(check("## Browser UX review\n- Status: exempt\n- Reason: Refactors a server helper without changing rendered behavior.\n"), null);
});

test("rejects incomplete, blocked, and ambiguous records", () => {
  assert.match(check("## Browser UX review\n<!-- - Status: reviewed -->\n"), /status/i);
  assert.match(check("<!--\n## Browser UX review\n- Status: exempt\n- Reason: hidden\n"), /status/i);
  assert.match(check("## Browser UX review\n<!<!-- hidden -->--\n- Status: exempt\n- Reason: hidden\n-->\n"), /status/i);
  assert.match(check(reviewed.replace("- Role: owner", "- Role: ")), /role/i);
  assert.match(check(reviewed.replace("https://github.com/example/repo/pull/1#issuecomment-1", "screenshot attached")), /HTTPS link/);
  assert.match(check(reviewed.replace("https://github.com/example/repo/pull/1#issuecomment-1", "https://[")), /HTTPS link/);
  assert.match(check(reviewed.replace("- Status: reviewed", "- Status: reviewed\n- Status: exempt")), /duplicate/i);
  assert.match(check(reviewed.replace("Status: reviewed", "Status: blocked")), /blocked/);
  assert.match(check(reviewed.replace("- Unresolved gaps: none", "")), /unresolved gaps/i);
  assert.match(check("## Browser UX review\n- Status: exempt\n- Reason: TBD\n"), /reason/i);
  assert.match(check(reviewed, "def1234567890123456789012345678901234567"), /current PR head/);
  assert.match(check(reviewed.replace("abc1234", "abcdef0")), /unknown or ambiguous/);
  assert.equal(check(reviewed.replace("abc1234", head)), null);
});

test("reports every detected record error in one pass", () => {
  const error = check(reviewed
    .replace("- Role: owner\n", "")
    .replace("- Viewport: desktop and narrow\n", "")
    .replace("https://github.com/example/repo/pull/1#issuecomment-1", "missing")
    .replace("- State: error | not applicable | No error interaction in this journey\n", ""));
  assert.match(error, /Missing UX review field: role/i);
  assert.match(error, /Missing UX review field: viewport/i);
  assert.match(error, /UX review evidence must include a valid HTTPS link/i);
  assert.match(error, /Missing UX review state error/i);
});

test("CLI prints every failing line with local validation guidance", () => {
  const dir = mkdtempSync(join(tmpdir(), "ux-cli-"));
  try {
    const event = join(dir, "event.json");
    writeFileSync(event, JSON.stringify({
      pull_request: {
        body: "## Browser UX review\n- Status: reviewed\n- Revision: bad\n",
        head: { sha: head },
      },
    }));
    const script = fileURLToPath(new URL("./check-pr-ux-review.mjs", import.meta.url));
    const result = spawnSync(process.execPath, [script, event], { cwd: dir, encoding: "utf8" });
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, /UX review gate failed:/);
    assert.match(result.stderr, /Missing UX review field: role/);
    assert.match(result.stderr, /Missing UX review field: viewport/);
    assert.match(result.stderr, /Missing UX review field: evidence/);
    assert.match(result.stderr, /Missing UX review field: journey/);
    assert.match(result.stderr, /UX review revision must identify the current PR head commit/);
    assert.match(result.stderr, /node scripts\/check-current-pr-ux-review\.mjs --local --json/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test("reports both resolved revisions when a review is stale", () => {
  const current = "def1234567890123456789012345678901234567";
  const error = check(reviewed, current);
  assert.match(error, new RegExp(`Reviewed SHA: ${head}`));
  assert.match(error, new RegExp(`Current SHA: ${current}`));
  assert.doesNotMatch(error, /UI unchanged/i);
});

test("formats UX failures with subcode, field and local validation command", () => {
  const missing = formatReviewGateError(check(reviewed.replace("- Role: owner\n", "")));
  assert.match(missing, /MISSING_FIELD \(field: role\): Missing UX review field: role/);
  assert.match(missing, /node scripts\/check-current-pr-ux-review\.mjs --local --json/);

  const stale = formatReviewGateError(check(reviewed, "def1234567890123456789012345678901234567"));
  assert.match(stale, /STALE_REVISION \(field: revision\): UX review revision must identify the current PR head commit/);
  assert.match(stale, new RegExp(`Reviewed SHA: ${head}`));
  assert.match(stale, /node scripts\/check-current-pr-ux-review\.mjs --local --json/);

  const blocked = formatReviewGateError(check(reviewed.replace("- Status: reviewed", "- Status: blocked")));
  assert.match(blocked, /INVALID_STATUS \(field: status\)/);
  assert.match(blocked, /node scripts\/check-current-pr-ux-review\.mjs --local --json/);
});

test("requires a classification and provenance for each state of every journey", () => {
  const empty = "- State: empty | exercised | Opened empty history | https://example.org/review/empty";
  const error = "- State: error | not applicable | No error interaction in this journey";
  assert.match(check(reviewed.replace(empty, "")), /missing.*empty/i);
  assert.match(check(reviewed.replace(empty, `${empty}\n${empty}`)), /duplicate.*empty/i);
  assert.match(check(reviewed.replace(empty, "- State: empty | blocked | Browser unavailable")), /blocked.*empty/i);
  assert.match(check(reviewed.replace(empty, "- State: empty | exercised | Opened empty history")), /artifact link/i);
  assert.match(check(reviewed.replace(empty, "- State: empty | exercised | Opened empty history | https://[")), /artifact link/i);
  assert.match(check(reviewed.replace(empty, "- State: empty | exercised | TBD | https://example.org/review/empty")), /detail/i);
  assert.match(check(reviewed.replace(error, "- State: error | not applicable | TBD")), /detail/i);
  assert.match(check(reviewed.replace(error, "- State: error | unknown | Nothing")), /classification/i);
  assert.match(check(reviewed.replace(error, "- State: error | not applicable | No error interaction | https://example.org/review/error")), /invalid/i);
  assert.match(check(reviewed.replace("## Safety and scope", "- Journey: Correct a transaction\n## Safety and scope")), /missing.*empty.*Correct/i);
  assert.match(check(reviewed.replace("- Journey: Record a transaction and return to history", "- State: empty | blocked | unavailable\n- Journey: Record a transaction and return to history")), /state must follow/i);
  assert.equal(check(reviewed.replace("## Safety and scope", reviewed.slice(reviewed.indexOf("- Journey:"), reviewed.indexOf("- Role:")).replace("Record a transaction and return to history", "Correct a transaction") + "## Safety and scope")), null);
  assert.equal(check("## Browser UX review\n- Status: exempt\n- Reason: No UI change.\n- State: empty | blocked | unavailable\n"), null);
});

test("revision updates validate actual commits and preserve review evidence", () => {
  const script = fileURLToPath(new URL("./check-pr-ux-review.mjs", import.meta.url));
  const bootstrap = "package bootstrap\n\nfunc (a *App) Close() error {\n\treturn nil\n}\n\nfunc (a *App) Routes() {\n\told()\n}\n";
  const cases = [
    { name: "test-only", changes: { "internal/example_test.go": "updated" }, passes: true },
    { name: "workflow-only", changes: { ".github/workflows/check.yml": "updated" }, passes: true },
    { name: "attested workflow tooling", changes: { ".githooks/pre-push": "updated", "Makefile": "updated", "docs/design/review.md": "updated", "scripts/scaffold-smoke.sh": "updated", "scripts/webmcp-smoke.sh": "updated", "scripts/check-pr-ux-review.mjs": "updated" }, passes: true },
    { name: "workflow tooling and UI", changes: { "Makefile": "updated", "frontend/src/routes/login.tsx": "updated" } },
    { name: "UX review tooling", changes: { "scripts/check-current-pr-ux-review.mjs": "updated", "scripts/ui-sdk-verify.mjs": "updated" }, passes: true },
    { name: "UX review tooling and UI", changes: { "scripts/ui-sdk-verify.mjs": "updated", "frontend/src/routes/login.tsx": "updated" } },
    { name: "unknown script", changes: { "scripts/unknown.sh": "updated" } },
    { name: "unknown documentation", changes: { "docs/nested/page.md": "updated" } },
    { name: "database infrastructure", changes: { "internal/platform/database/database.go": "updated" }, passes: true },
    { name: "bootstrap shutdown only", changes: { "internal/bootstrap/app.go": bootstrap.replace("return nil", "return err") }, passes: true },
    { name: "bootstrap routing", changes: { "internal/bootstrap/app.go": bootstrap.replace("old()", "newRoute()") } },
    { name: "bootstrap shutdown and routing", changes: { "internal/bootstrap/app.go": bootstrap.replace("return nil", "return err").replace("old()", "newRoute()") } },
    { name: "backend service", changes: { "internal/transactions/service.go": "updated" }, passes: true },
    { name: "backend and UI", changes: { "internal/transactions/service.go": "updated", "frontend/src/routes/login.tsx": "updated" } },
    { name: "backend view", changes: { "internal/transactions/view.go": "updated" } },
    { name: "backend handler", changes: { "internal/transactions/handler.go": "updated" } },
    { name: "backend locale", changes: { "internal/transactions/locales/en.go": "updated" } },
    { name: "backend template", changes: { "internal/transactions/page_templ.go": "updated" } },
    { name: "unknown internal package", changes: { "internal/unknown/service.go": "updated" } },
    { name: "missing attestation", changes: { "internal/transactions/service.go": "updated" }, noAttestation: true },
    { name: "false attestation", changes: { "internal/transactions/service.go": "updated" }, attestation: "behavior changed" },
    { name: "database migration", changes: { "internal/platform/database/migrate.go": "updated" } },
    { name: "database schema", changes: { "internal/platform/database/migrations/001.sql": "updated" } },
    { name: "database rendering", changes: { "internal/platform/database/render.go": "updated" } },
    { name: "database config", changes: { "internal/platform/config/config.go": "updated" } },
    { name: "database and UI", changes: { "internal/platform/database/database.go": "updated", "internal/view.html": "updated" } },
    { name: "production Go", changes: { "internal/example.go": "updated" } },
    { name: "unknown path", changes: { "unknown.txt": "updated" } },
    { name: "mixed UI", changes: { "internal/example_test.go": "updated", "internal/view.html": "updated" } },
    { name: "deletion", changes: { "internal/example_test.go": null } },
    { name: "rename", changes: { "internal/example_test.go": null, "internal/other_test.go": "original" } },
    { name: "unrelated history", changes: { "internal/example_test.go": "updated" }, unrelated: true },
    { name: "missing reason", changes: { "internal/example_test.go": "updated" }, reason: "" },
    { name: "forged target", changes: { "internal/example_test.go": "updated" }, forged: true },
    { name: "missing evidence", changes: { "internal/example_test.go": "updated" }, noEvidence: true },
    { name: "duplicate update", changes: { "internal/example_test.go": "updated" }, duplicate: true },
    { name: "visual change later reverted", changes: { "internal/view.html": "updated" }, revert: true },
    { name: "nonvisual merge", changes: { "internal/example_test.go": "updated" }, mergeChanges: { "scripts/ui-sdk-verify.mjs": "updated" }, passes: true },
    { name: "visual merge", changes: { "internal/example_test.go": "updated" }, mergeChanges: { "internal/view.html": "updated" } },
    { name: "visual merge later reverted", changes: { "internal/example_test.go": "updated" }, mergeChanges: { "internal/view.html": "updated" }, mergeRevert: true },
    { name: "visual merge resolution", changes: { "internal/example_test.go": "updated" }, mergeChanges: { "scripts/ui-sdk-verify.mjs": "updated" }, mergeResolution: true },
  ];
  for (const scenario of cases) {
    const dir = mkdtempSync(join(tmpdir(), "ux-review-"));
    try {
      const git = (...args) => execFileSync("git", args, {
        cwd: dir, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"],
        env: { ...process.env, GIT_AUTHOR_NAME: "Test", GIT_AUTHOR_EMAIL: "test@example.org", GIT_COMMITTER_NAME: "Test", GIT_COMMITTER_EMAIL: "test@example.org" },
      }).trim();
      const put = (path, content) => {
        const target = join(dir, path);
        if (content === null) rmSync(target);
        else {
          mkdirSync(dirname(target), { recursive: true });
          writeFileSync(target, content);
        }
      };
      git("init", "-q");
      for (const path of ["internal/example_test.go", "internal/example.go", "internal/view.html", "internal/platform/database/database.go", ".github/workflows/check.yml"]) put(path, "original");
      put("internal/bootstrap/app.go", bootstrap);
      git("add", ".");
      git("commit", "-qm", "reviewed");
      const base = git("rev-parse", "HEAD");
      if (scenario.mergeChanges) git("branch", "side");
      for (const [path, content] of Object.entries(scenario.changes)) put(path, content);
      git("add", "-A");
      git("commit", "-qm", "update");
      if (scenario.revert) {
        put("internal/view.html", "original");
        git("add", ".");
        git("commit", "-qm", "revert visual change");
      }
      if (scenario.mergeChanges) {
        git("switch", "-q", "side");
        for (const [path, content] of Object.entries(scenario.mergeChanges)) put(path, content);
        git("add", "-A");
        git("commit", "-qm", "side update");
        if (scenario.mergeRevert) {
          put("internal/view.html", "original");
          git("add", ".");
          git("commit", "-qm", "revert visual change");
        }
        git("switch", "-q", "-");
        git("merge", "--no-ff", "--no-commit", "side");
        if (scenario.mergeResolution) {
          put("internal/view.html", "modified during merge");
          git("add", ".");
        }
        git("commit", "-qm", "merge");
      }
      const head = scenario.unrelated
        ? git("commit-tree", git("rev-parse", "HEAD^{tree}"), "-m", "unrelated")
        : git("rev-parse", "HEAD");
      let body = reviewed.replace("abc1234", base).replace("- Revision: " + base,
        `- Revision: ${base}\n- Updated revision: ${scenario.forged ? base : head}\n- Revision update reason: ${scenario.reason ?? "The change only refactors backend infrastructure without changing behavior."}${scenario.noAttestation ? "" : `\n- Revision update attestation: ${scenario.attestation ?? "rendered and interactive behavior unchanged"}`}`);
      if (scenario.noEvidence) body = body.replace("https://github.com/example/repo/pull/1#issuecomment-1", "missing");
      if (scenario.duplicate) body = body.replace("- Revision update reason:", `- Updated revision: ${head}\n- Revision update reason:`);
      const event = join(dir, "event.json");
      writeFileSync(event, JSON.stringify({ pull_request: { body, head: { sha: head } } }));
      const result = spawnSync(process.execPath, [script, event], { cwd: dir, encoding: "utf8" });
      assert.equal(result.status === 0, Boolean(scenario.passes), `${scenario.name}: ${result.stderr}`);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }
});

# Browser UX review

Required for new browser journeys and meaningful interaction or visual changes.
Backend-only changes and copy-only changes without usability impact are exempt;
state why. This is a completion gate, not an automated CI guarantee. An
independent reviewer is useful when available and authorized, but no particular
AI tool or model is required.
For pull requests touching `internal/` or browser-related commands, CI requires
a structured review record or a reasoned non-visual exemption. A reviewed
record must name the reviewed commit SHA or an unambiguous prefix of at least
seven hex digits. For meaningful visual or user-journey changes, repeat the
affected drive and update the review and evidence for the current PR head.

For a later test-only or demonstrably nonvisual revision, retain the complete
review, its original `Revision`, journeys, states, and evidence, and add:

```text
- Updated revision: <current PR head SHA>
- Revision update reason: <human explanation of why these changes do not affect the reviewed experience>
- Revision update attestation: rendered and interactive behavior unchanged
```

The gate verifies that the reviewed commit is an ancestor of the updated head
and checks every intervening commit. Eligible added or modified paths are Go
`*_test.go` files, JavaScript test files under `scripts/`, GitHub workflow
files, `.githooks/pre-push`, `Makefile`, `docs/*.md` (direct children only),
`scripts/scaffold-smoke.sh`, `scripts/webmcp-smoke.sh`,
`scripts/check-pr-ux-review.mjs`, `scripts/check-current-pr-ux-review.mjs`,
`scripts/diagnose-pr-checks.mjs`, `scripts/ui-sdk-verify.mjs`, and Go files in
these backend packages:

`internal/{catalog,clients,currency,engagement,files,identity,intake,jobs,portability,scheduling,transactions}/`
and `internal/platform/{backup,database,id,mail,maintenance,secretbox,sourceaudit,telemetry}/`.

Backend Go paths containing `config`, `migrat`, `render`, `templ`, `locale`,
`i18n`, `frontend`, `browser`, `handler`, `view`, `route`, `html`, or a `ui`
path or filename component are excluded. Unknown paths, other production files,
renames, and deletions require a full review. A merge can retain the review only
when every intervening commit and the merge resolution meet these same rules.

The reason must explain why the actual changes have no user-facing effect.
Backend paths alone do not prove that: if changes affect rendered or interactive
behavior, including indirectly, repeat the affected journey review instead.
Makefile, scripts, documentation, and workflow changes can also affect the UI.
Review their actual diffs before attesting; use a full review if they do.
For a stale revision without an update, the check reports both commit IDs and
available changed paths.
The check validates field shape, required state classifications, commit identity,
and HTTPS link syntax. It does not fetch links or establish that artifacts are
durable, accessible, or genuine; nor does it validate reasons, completeness of
the journey inventory or path filter, or usability. Reviewers must judge those.

The lightweight `ux-review` check runs on pull request creation, updates,
reopening, and body edits without restarting CI. Configure branch protection to
require `ux-review` before relying on it to enforce body edits. If the original
CI accessibility job failed because the record was incomplete, rerun that job
after correcting the record; the lightweight check does not replace it. The
accessibility job fetches the current PR record and fails if its head changed
since the workflow run began.

## Validate and update the PR record

Before pushing, save the proposed complete PR body to a local file. For an
existing PR, start from its latest body and coordinate with other editors so
you do not overwrite their changes. Validate the proposed record against the
local HEAD:

```sh
node scripts/check-current-pr-ux-review.mjs --local --body-file /tmp/pr-body.md
```

The validator reports every detected record error in one run; fix all reported
issues before rerunning.

 Add `--verify-artifacts` to check supported evidence with authenticated `gh`.
 This checks same-repository `github.com` blob links that name a full 40-digit
 commit SHA and a path. External evidence is inconclusive and causes a nonzero
 exit; use another approved way to confirm that reviewers can access it.
 Evidence in a commit not yet available on GitHub cannot be verified there before
 the push. Without `--verify-artifacts`, the command does not check artifact
 access. Neither mode verifies that evidence is genuine or establishes usability.

 Before the transition, disable auto-merge if it is enabled. After validation,
 push the reviewed commit, then update the PR body with the validated file. For
 an existing PR, for example:

```sh
gh pr edit <number> --body-file /tmp/pr-body.md
```

The push and body update are not atomic. The PR can temporarily have a stale
record or a record for the wrong head, regardless of the order chosen. Do not
request review or merge during the transition. If the head or body changes,
reconcile the record with the latest head and repeat validation.

After updating the PR, and before requesting review, check the live record:

```sh
node scripts/check-current-pr-ux-review.mjs --local
```

Run the live check after every push or PR body edit. It reports a stale revision
instead of accepting the old record, without changing the record or attestation
for you.

Use `--json` for a structured result with `ok`, `code`, and `action`. A
`REVIEW_BLOCKED` result includes a `subcode` identifying the record problem,
 and may include a `field` or `state`; when several record problems are present,
`issues` lists each structured issue. Follow its case-specific action. The live
 check reads the checked-out branch and HEAD and uses authenticated `gh pr view`.
If it reports a stale head, reconcile the local commit with the intended PR head
and repeat the check. If Git or PR metadata is unavailable or invalid, restore
access or correct the metadata and run it again. If review is blocked, follow
the reported action and correct the record or complete the missing review.
 The live check does not inspect screenshot links or prove that a rendered
journey works or is usable. A passing local preflight does not replace the
browser review or the current PR's required checks.

 ## Conduct the review

1. **Inventory.** List affected journeys, entry and return paths, roles, and
   relevant states. Identify task, success, failure and realistic data, including
   multiple similar records. Note a state as not applicable only with a reason.
2. **Design.** Follow [ux-workflow](../.agents/skills/ux-workflow/SKILL.md)
   and the [UX decision guide](ux-decisions.md). Challenge existing patterns;
   compare options and consult sources when needed. Define observable
   acceptance criteria for each changed journey.
3. **Drive.** Run the real application with disposable data using the
   repository's [verification procedure](../.agents/skills/verify/SKILL.md).
   Complete each changed journey, including entry, action, outcome, and return,
   not just visit a page or run isolated tests. Inspect desktop and narrow
   screens and sample applicable empty, populated, error, success, permission
   and long-content states. Exercise permitted and restricted roles, keyboard,
   and visible focus.
   VoiceOver is not a required check. Do not ask the user to validate it; if it
   cannot be tested automatically, proceed on the assumption that it is acceptable.
4. **Judge.** Apply the three perspectives in the [UX decision guide](ux-decisions.md).
   For each journey assess navigation and orientation, task priority,
   recognition, information grouping, choice and control, feedback, error
   recovery, consistency, and responsive behavior. Name exact friction and the
   consequence for the user; fix findings in scope and repeat the affected drive.
   Review rendered screens, not source or automated scores alone.
   For financial journeys, check exact amounts and currency precision, separate
   currency totals, and correction history with realistic records. Assess whether
   routine work starts with a scannable list, whether management distracts from
   it, and whether users must find or copy opaque identifiers to act.
5. **Record.** In the change report or pull request give tested revision,
   viewport, role, journey and state, actions and outcomes, links to screenshots
   or other durable evidence, checks run, and unresolved findings. Use synthetic data;
   do not record credentials, personal data, or session values.

For a reviewed pull request, list each affected journey with its own six state
lines, using exactly these forms:

```text
- Journey: Record a transaction
- State: empty | exercised | Opened history before adding a transaction | https://example.org/review/empty
- State: populated | exercised | Found the new transaction in history | https://example.org/review/populated
- State: error | not applicable | This journey does not expose an error state
- State: success | exercised | Saved the transaction and saw confirmation | https://example.org/review/success
- State: permission | exercised | A restricted role could not save | https://example.org/review/permission
- State: long-content | exercised | Read a long transaction description on a narrow screen | https://example.org/review/long-content
```

Replace the examples with actual observations and review-accessible durable
artifact links. The same artifact may cover multiple states. An exercised state
needs its action and outcome plus a link; a not applicable state needs a
specific reason and no artifact field. Use `blocked` for a state that applies
but cannot be exercised; a reviewed record cannot contain a blocked state.
Do not relabel a blocked state as not applicable to pass the gate. A reason is
necessary but reviewers must decide whether it is valid. Repeat the journey and
all six state lines for every affected journey. The exemption form remains
`Status: exempt` with a reason.

## Capture and retain evidence

Capture the real application's rendered state during the drive, including the
action and outcome in the review record. Use an available approved browser;
`@Browser` is not required. When the Playwright browser tool is available,
`browser_take_screenshot` accepts a `filename` for a PNG of the current page.
Inspect the image and record its viewport and state. If the active browser cannot
save an image, use another approved browser with screenshot capture, or record
the evidence gap as blocked.

The verification procedure's `/tmp/verify-evidence/` directory is staging, not
durable storage. Inspect every screenshot and log for credentials, personal
data, session values, and other sensitive content before publishing.

For GitHub pull requests, attach inspected synthetic-data screenshots to a PR
comment and record the journey, action, outcome, viewport, and revision in that
comment. Use `gh pr view <number> --web` when the web interface is needed to
attach evidence. Link each attachment or its comment from the review record and
confirm a reviewer can open it. Attachments may be accessible to anyone with
their link; do not upload sensitive evidence. If PR attachments are unavailable,
use another approved, reviewer-accessible artifact store. Do not substitute local
paths or ephemeral runner artifacts.

If the app, browser, or required state cannot be exercised, mark review
**blocked**, explain the gap, and do not claim the UI work complete. Automated
checks and screenshots alone do not establish usability or WCAG conformance.

## Summary

<!-- State the bounded behavior change and why it is needed. -->

## Verification

- [ ] I ran the checks applicable to the changed surface and report any blocked checks below.
- [ ] I added or updated the smallest regression test where behavior changed.
- [ ] I checked generated contracts, migrations, and documentation when applicable.

## Browser UX review

<!-- For new journeys or meaningful interaction/visual changes, follow docs/ux-review.md.
Deep UX review applies to PRs labeled `full-ci`, manual UX review runs, and releases;
ordinary fast PRs do not require rendered evidence after every push. When the UX gate
applies, CI requires either the reviewed fields below or an exemption:
- Status: exempt
- Reason: Explain why this change has no usability impact.
Use the current PR head commit SHA (or an unambiguous prefix of at least seven
hex digits) for Revision. For the deep gate, update it after new commits that change
the reviewed experience and repeat the drive as applicable. For each journey,
classify every listed state as exercised or not applicable with a reason. Each
exercised state needs an action/outcome and a durable artifact HTTPS link. For not
applicable, remove the final pipe and artifact field. Use blocked when a required
state cannot be exercised; do not claim reviewed. Repeat the Journey and State lines
for each journey. Links and completed fields do not establish usability. Validate
the completed record locally with `node scripts/check-current-pr-ux-review.mjs --local --body-file /tmp/pr-body.md`
when the UX gate applies. -->

- Status:
- Revision:
- Journey:
- State: empty | classification | action/outcome or N/A reason | artifact HTTPS link if exercised
- State: populated | classification | action/outcome or N/A reason | artifact HTTPS link if exercised
- State: error | classification | action/outcome or N/A reason | artifact HTTPS link if exercised
- State: success | classification | action/outcome or N/A reason | artifact HTTPS link if exercised
- State: permission | classification | action/outcome or N/A reason | artifact HTTPS link if exercised
- State: long-content | classification | action/outcome or N/A reason | artifact HTTPS link if exercised
- Role:
- Viewport:
- Actions and outcomes:
- Evidence:
- Unresolved gaps:

## Safety and scope

- [ ] This change contains no credentials, authorization headers, session values, invitation values, connection strings, signed URLs, or personal data.
- [ ] Workspace authorization and input validation remain enforced in shared policy where applicable.
- [ ] Browser changes retain SSR with hydrated JavaScript, accessible controls, keyboard/focus/error recovery and narrow layout; no-JavaScript operation is not required (ADR 0036).
- [ ] Intentional omissions and deferred capabilities are documented.

## Notes

<!-- Include migration, rollout, compatibility, or follow-up details. -->

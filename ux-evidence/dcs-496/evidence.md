# DCS-496 browser UX evidence

- Tested revision: `57e5a4b9a0be7205b2928a834e67b13d3901a5ef` (working tree matched this commit at capture time)
- Stack: disposable SQLite database, fake assistant worker/provider, synthetic workspace owner/member; fixture activation only in the binary built with `-tags dcs496fixture`. No real OpenAI, Temporal, Postgres, network provider or money calls.
- Pending-activation check used the production binary built without the fixture tag against the same disposable database.

## Journeys and outcomes

1. Owner opened AI settings, granted Auto and Unrestricted mode, then enabled the server-approved `clients_delete_v1` action via keyboard and reviewed consequences/confirmation. `01-owner-exception-enabled.png` shows the owner viewport above the action list; the saved enablement and confirmation review text are recorded in `evidence.json`.
2. Owner added and reviewed a named-member grant for Exception Member + `clients_delete_v1`; the confirmation review named the member grant, and `evidence.json` records it. `02-owner-named-grant.png` captures the same above-the-fold owner viewport as 01 after saving; it does not scroll to the grants list. The grant's effect is evidenced by member scope in 03-05 and its denial after revocation in 08.
3. Member activated Unrestricted for a conversation. The warning listed the only granted exception (`Permanently delete a client — high_risk`) and stated every other change still requires explicit approval. `03-member-activation-warning-scope.png`.
4. Active Unrestricted help listed the granted exception and stated all other mandatory approvals continue. `04-member-unrestricted-active-scope.png`.
5. The granted `clients_delete_v1` action executed automatically and completed, showing `Ran under an individually granted Unrestricted approval exception.` `05-member-exception-executed.png`.
6. A non-selected high-risk `transactions_update_v1` action required explicit approval even in Unrestricted mode. `06-member-mandatory-approval.png`.
7. Owner revoked the named-member grant with review/confirmation; the saved revocation notice is visible in `07-owner-grant-revoked.png` (same above-the-fold owner viewport; the empty grants list is below the fold). `evidence.json` records the revocation review, and 08 confirms the member action was denied after revocation.
8. Member retried the revoked candidate action on a second synthetic client; it required human approval and did not execute. `08-member-revoked-denied.png`.
9. Member layout at 390x844 had no horizontal overflow; mode control had an accessible label. `09-member-revoked-narrow.png`.
10. Owner switched to Spanish at narrow width; exceptions settings labels rendered in Spanish with no overflow. `10-owner-spanish-narrow.png`.
11. Production binary (no fixture tag) showed every catalog entry as `Pendiente de revisión de seguridad`/`Pending security review — not activatable`, disabled and unchecked; none appeared enabled. `11-production-pending-not-enabled.png`.

## States observed

- Catalog entry disabled/not enabled before owner enablement.
- Owner enablement, named-member grant, active grant, and revocation review dialogs with focus inside dialog and keyboard confirmation.
- Conversation activation warning and active Unrestricted warning show exception scope only for individually granted approved actions and state other mandatory approvals continue.
- Granted exception executed via real server dispatch; non-selected mandatory action and revoked-grant action required approval and did not execute.
- Production activation gate closed: all entries pending and non-activatable.

Raw structured results: `evidence.json` in this directory. The owner-page screenshots 01, 02, and 07 all capture the upper viewport of the long settings page, so the action enablement and named-grant rows are not visible in those images; the structured review text, saved responses, member scope warnings, execution outcome, and post-revocation denial cover those states.

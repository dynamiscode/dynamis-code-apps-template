# 0030: Unrestricted assistant action exceptions

- Status: accepted
- Date: 2026-12-16
- Owners: product and application maintainers
- Security-owner approval: the repository security owner approved this policy and the four candidate actions for evaluation in the DCS-495 conversation.

## Context

[DCS-495](https://plan.dynamis.39242934.xyz/DCS-495) considers whether a workspace owner can allow a member to run selected assistant actions in Unrestricted mode without a separate confirmation for every action. [ADR 0029](0029-ai-integration-amendment-proposed.md) requires a separate security-owner-approved policy before an exception can be implemented.

Existing MCP multi-round-trip confirmation is client-host asserted. Its state binds the tool and arguments but is replayable and does not prove that a human acted. It does not replace service authorization. The [MCP confirmation decision](0007-mcp-mrtr-approvals.md) and the current MCP protocol contract remain unchanged.

## Decision

Permit an owner-controlled exception to the assistant's per-action confirmation only when all controls in this record are implemented and verified. This decision does not implement an exception, grant one by default, or waive existing MCP confirmation. Until the implementation is complete, current mandatory confirmations remain in force in every mode.

The following actions are candidates for an exception after individual security and recovery evidence is accepted:

- Permanently delete a client.
- Delete an archived client custom field.
- Delete a custom-field choice option.
- Void a transaction.

Deleting fields or options can affect values across clients. A candidate is not enabled merely because it appears in this list. Deny any action whose material effects, authorization, audit, or recovery cannot be established. Unknown actions are not eligible.

### Non-delegable controls

An exception never bypasses approval or independent security controls for workspace deletion or recovery, ownership transfer, membership or role changes, grants or privilege escalation, credentials, authentication and security settings, AI access or exception policy, or audit integrity. Security review may exclude other actions. No prompt, skill, tool result, model, or workspace owner can change the security-approved action catalog or grant permissions that the actor does not already hold.

### Grant and dispatch

- A security owner approves a versioned catalog of eligible actions. A workspace owner explicitly grants a named member a named eligible action in one workspace. Wildcard and role-only exception grants are not permitted. Show consequences before a grant and audit grants, changes, and revocations.
- The member must hold both Auto and Unrestricted grants and explicitly activate Unrestricted for the conversation. Switching conversations restores Require approval. Exceptions do not apply in Auto or Require approval mode.
- Before each dispatch, recheck current membership, role, record conditions, user and mode grants, catalog version, workspace policy, and account state. Revocation or demotion denies later dispatch. Restored access does not revive queued work. Preserve the service's cascade authorization, transaction restrictions, and other business invariants.
- Bind execution to the authenticated actor, workspace, conversation, action, exact arguments, relevant state, and grant version. Validate complete arguments. Model output and untrusted content never assert authority. Reject unknown policy, stale state, or ambiguous identity.
- Give every operation a durable idempotency identity. Record the authorized intent before a side effect. Use atomic transactions for app-owned state and reconcile an ambiguous external outcome before any retry. Stop prevents new dispatches; it does not assert that an in-flight action was undone.
- Record actor, workspace, target, action, mode, policy and grant version, exception use, time, and actual outcome without prompts or sensitive arguments. Prevent the audit and change from silently diverging. Specify fail-closed and reconciliation behavior for audit and storage failures. Owners can revoke grants or disable AI without a deploy.
- When approval remains required, store an authenticated server-side decision bound to actor, workspace, action, arguments, and meaningful state. Do not treat an MCP MRTR response as proof of human approval or fabricate one for the user.

## Release evidence

Before enabling each candidate, security review must accept the action's consequences, recovery, and configuration-specific persistence guarantees. Exercise the service and private API with missing, revoked, cross-user and cross-workspace grants; mode changes; demotion; stale arguments or effects; replay; concurrent revocation; restart; and ambiguous outcomes. Prove that alternate paths cannot bypass non-delegable controls and that an audit failure cannot silently authorize a change.

Drive the owner grant and revoke journey and member activation flow with accessible warnings and actual outcome states. Record the deployment, storage, backup and restore evidence for each supported configuration. Security-owner approval of this policy is not evidence that the implementation, provider, or recovery tests passed.

## Implementation acceptance record (DCS-496)

The server owns the versioned modification-action catalog in
`internal/workspacetools/unrestricted_catalog.go`. Each registered write tool
must carry classification, audit action and recovery metadata; read tools,
non-delegable controls and incomplete descriptors never enter the catalog.

Real-user activation stays closed. The compiled `serverUnrestrictedAcceptances`
list is empty until the security owner accepts, action by action, both the
deterministic security/recovery evidence and the DCS-504 encrypted
backup/restore/no-revival evidence. Later acceptance is recorded only by a
reviewed server code change that adds a pinned `UnrestrictedAcceptance` entry
naming the action, exact catalog version, security review reference, DCS-504
evidence reference and review date. Changing an action's material behavior
requires a new catalog version and a new acceptance entry. Workspace owners,
API payloads, database rows and model output cannot write this list or open
the real-user AI activation gate.

Tests and disposable synthetic browser stacks may exercise approved entries
only through the explicit fixture seam (`SetUnrestrictedCatalogFixture` in Go
tests or a binary built with `-tags dcs496fixture`). Production builds compile
the seam to false.

## Consequences

A workspace can explicitly delegate a bounded confirmation exception without granting new underlying permissions. The change adds grant management, security review, audit, and recovery obligations. A blanket Unrestricted bypass is rejected because it would make an untrusted model or prompt the effective authority for irreversible actions.

## Revisit when

A proposed action is outside the reviewed catalog, the MCP confirmation contract changes, or deployment evidence shows that authorization, audit, or recovery guarantees cannot be maintained.

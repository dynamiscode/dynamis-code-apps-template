# 0032: Scoped policy for staff-reviewed reply drafts

- Status: accepted; no-JavaScript exception superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-17
- Owners: product owner and security owner
- Scope: DCS-440 reply drafts; policy prerequisite DCS-480

> **Amendment (2026-12-20):** [ADR 0036](0036-javascript-first-interactions.md) removes mandatory no-JavaScript behavior globally. The DCS-440-only no-JavaScript exception below is superseded; the provider-retention, authorization, budget and evidence gates remain in force.

## Context

DCS-440 proposes a staff-reviewed draft for a question on an authorized client timeline. The DCS-427 product and safety decisions and experience brief select an ordinary form and result without JavaScript, and temporary encrypted content for durable execution. These conflict with [ADR 0029](0029-ai-integration-amendment-proposed.md), which makes the DCS-483 assistant a JavaScript enhancement and retains its private conversations for 90 days of inactivity. DCS-440 is not a durable assistant conversation. This amendment resolves those conflicts only for DCS-440; it does not change DCS-483's no-JavaScript behavior, conversation retention, or shared assistant policy. [ADR 0021](0021-tanstack-start-frontend.md) continues to govern the frontend and private Go API boundary.

On 2026-12-17, authenticated Plan user @davidlondono9 confirmed they are the authorized security owner and approved the DCS-440-only no-JavaScript exception, subject to the security controls recorded below and verified Zero Data Retention. The DCS-480 security-owner decision and the DCS-427 product and safety decisions record the approval and owner decisions. The approval covers this design, not implementation, provider entitlement, deployment safety, or production activation. Owner approval is not representative-user research.

## Decision

### Request and authority

Allow a non-streaming form and result for DCS-440 in the JavaScript-enabled interface. The TanStack BFF and Go backend retain ADR 0021's private-network and service-credential boundary. Validate the live session and current workspace and client permissions, exact origin, and session-bound CSRF token for mutations. Sensitive SSR responses use `private, no-store`. Recheck current authorization when accepting the request, at worker activity, and at result retrieval. Revocation blocks access and new protected work; enforce cross-workspace isolation.

Reuse the DCS-483 Go and Temporal foundation, workspace-owned provider credentials, shared authorization, approved model catalog, budget reservations, audit, and retention machinery. Use existing eligible provider adapters rather than restricting drafts to OpenAI. The optional capability must not force AI into unrelated generated profiles. Shared assistant prerequisites and this amendment must be complete before DCS-440 implementation.

Staff preview exactly the selected question and minimum necessary approved facts that leave the system, remove sensitive data, and confirm before dispatch. Owners and admins manage versioned curated answers and individually selected catalog facts. Changes invalidate source approval until reapproval; never send stale, archived, or unapproved content. Server-side redaction and sensitive-category blocks do not guarantee detection. Missing sources, sensitive content, insufficient authorization, and provider failure route to human review. Treat source content as untrusted. Read-only tools use named Go use cases and current authorization. No write tools, direct SQL, shell, hosted shell, remote MCP, or unrestricted network are permitted. Never automatically send or record the draft; staff must explicitly choose a separate authorized action.

### Temporary data and recovery

Encrypt the minimum request and generated draft in primary storage for at most one hour. Temporal receives opaque references only, not content. Opaque references alone do not prove that content is absent from workflow and activity histories, visibility records, headers, errors, logs, or backups. Sanitize failures and verify each persistence and telemetry channel for the actual SDK and server configuration. Never log prompts, completions, credentials, or sensitive tool arguments. Temporal documents that [workflow and activity payloads persist and failure messages and stacks are not encoded by the payload codec by default](https://docs.temporal.io/production-deployment/data-encryption).

Delete the primary content after use or expiry. Expired content must not remain accessible. Cancel new work on expiry, deletion, or revocation. When an active operation has a known terminal outcome, remove its content and reconcile its charge. When the provider outcome or safe deletion is uncertain, retain only the minimum non-content metadata required for recovery or billing, hold the reservation, and show deletion-pending and cleanup state. Do not report physical deletion as complete without confirmation. Cancellation cannot recall an in-flight provider request. Exclude private draft content from workspace exports.

Document actual encrypted backup retention, restore-time deletion replay, provider retention, legal holds, and no-revival behavior before release. Primary deletion does not immediately erase backups or provider logs. Do not claim that `store: false` establishes zero retention.

### Provider protection and limits

Before enablement the deployment owner approves actual provider and model terms, processing region, pricing, and eligible features. Every call requires current account-, model-, and feature-specific evidence of Zero Data Retention or equivalent protection and no provider training on prompts, responses, or tool data. Require exclusion of workspace content from routine abuse-monitoring logs and retained application state, subject to disclosed and reviewed provider limitations. Disclose provider-specific exceptions and temporary processing. Where authoritative automatic verification is unavailable, an owner reviews non-secret evidence for 30 days, recording reviewer, time, account or project, model, and features. Relevant configuration changes invalidate the review. Provider-side changes may remain undetected during that period. DCS-516 owns shared cross-provider privacy enforcement; this decision does not amend DCS-483 policy or claim that enforcement exists.

Staff explicitly select an eligible provider or model. If evidence is missing, expired, or invalid, block affected calls and keep manual reply available. Never silently switch providers, resend, or downgrade privacy. OpenAI requests use foreground Responses with `store: false`; actual provider terms and entitlements remain separate evidence gates.

Apply the strictest applicable shared and DCS-440 limits atomically. DCS-440 permits at most 10 requests per user per hour, 50 per user per day, and 200 per workspace per day. Each request permits at most 4,000 input and 1,000 output tokens. Daily totals are at most 200,000 tokens per user and 1,000,000 per workspace, and USD 5 per workspace per UTC day. ADR 0029 also imposes USD 50 per workspace and USD 10 per user per UTC month, plus its shared rate limits. Owners may lower limits. Before dispatch, reserve a defensible worst-case cost against every applicable cap. Fail closed on unknown prices, unbounded usage, or unsettled charges; hold uncertain charges for reconciliation. A kill switch disables new work without deployment.

### Enablement and evidence

Before production enablement, a human reviews 50 representative de-identified questions. At least 40 drafts must be rated useful, and no unsupported or sensitive answer may pass when escalation is required. Record the dataset, reviewer, model, and results. This gate is dataset-specific, not a universal safety guarantee or user research. Arrange a representative-user pilot before enabling sensitive workflows in production.

DCS-484 records the verification plan. DCS-504 and feature-specific evidence must establish the actual provider account, model and features, Temporal and database configuration, retention, backups, deletion, and recovery before release. Provider documentation or this approval does not verify those guarantees. No live provider call or production data is required for DCS-480.

## Consequences

The former no-JavaScript exception is superseded by ADR 0036; temporary content and asynchronous provider outcomes require explicit cleanup and reconciliation. Reusing shared budgets prevents a separate feature from bypassing workspace limits. The alternative of retaining drafts as 90-day assistant conversations does not meet the approved minimum-data and temporary-retention boundary.

## Revisit when

Revisit if the security owner changes the exception, the shared assistant policy changes, or provider, Temporal, database, or backup evidence cannot meet these requirements.

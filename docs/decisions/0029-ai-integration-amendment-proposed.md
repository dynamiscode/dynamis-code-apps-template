# 0029: Workspace AI assistant architecture

- Status: accepted; no-JavaScript clauses superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-11; amended for DCS-483
- Owners: product and application maintainers
- Acceptance scope: architecture and the owner-approved DCS-483 product direction. This decision does not assert that the feature is implemented or that security, provider, or storage guarantees have been verified.

## Context

ADR 0021 previously prohibited AI integration. DCS-483 defines an authenticated workspace assistant in the workspace shell and a URL-addressable conversation history page. It names the data classes, authorization, retention, cost limits, and success criteria needed for R403. The product owner approved that direction and selected Go ownership, Temporal, OpenAI, and the defaults below. This ADR records the placement decision and amends ADR 0021. It does not approve the Vercel AI SDK or adopt TanStack AI.

The assistant is an optional capability. Existing deployments must remain usable with AI disabled when Temporal is unconfigured or unavailable. This decision does not certify the selected provider, deployment, or policy for release.

## Decision

### Ownership and durable execution

TanStack Start owns browser routes, SSR, cookies, and the BFF. It proxies authenticated streams without buffering. The Go UI backend owns current authorization, policy, quotas, authoritative conversation state, and audit. Add named, per-resource private UI API operations under ADR 0022 and update the contract. Do not add a generic command bus or expose the private API or its service credential to the browser.

The optional AI capability adds a separately deployed Go assistant worker. The worker runs the Temporal Go SDK and makes provider calls. It invokes named Go backend operations for product data and mutations; it does not access product tables directly. The backend authenticates the worker with a dedicated service credential and verifies backend-issued, scoped delegation for the actor, workspace, and run. A worker credential or caller-supplied user ID alone never grants user authority. The backend rechecks current membership, permissions, grants, and policy before every protected operation. Specify expiry, revocation, replay protection, and audit for the delegation before implementation.

Deploy Temporal Server separately from the assistant worker, with its own PostgreSQL database for durable production execution. Temporal may share a PostgreSQL installation with the application, but uses separate databases, schemas, and credentials. An application using SQLite still needs PostgreSQL for Temporal. The template supplies optional deployment configuration for the worker, Temporal Server, and Temporal database; operators provision accounts and credentials. AI-disabled deployments remain usable without these services. Verify Temporal deployment and persistence separately for each supported configuration; do not assume it uses the application database.

Store authoritative conversation, run, action, and approval state in the application database. Use Temporal signals or updates for resumption and approvals, and SSE for live events and reconnect. Reconnect restores saved progress, not necessarily every intermediate token. Keep prompts, secrets, and sensitive tool arguments out of workflow histories; pass opaque references and authorize access in activities. Use operation IDs, transactional intent or outbox, and reconciliation for ambiguous external outcomes. Temporal does not establish exactly-once side effects.

Stopping a run prevents new work and requests cancellation; it does not undo a completed action or guarantee an executing action stopped. Deleting an active conversation first requests cancellation and waits for a known terminal state.

### Authorization and approvals

Conversations are private to their author within a workspace. Workspace owners have no conversation read access by default. Membership and current role determine authority; instance administrator status alone grants no workspace access. Recheck the live session, workspace membership, permissions, grants, and owner policy for protected operations and at tool dispatch. For background work, recheck the actor's current authority before each protected operation; a workflow or approval does not grant durable authority. Record references contain identifiers, resolve against current authorization, and must not disclose deleted or denied records.

Tools call named workspace-scoped Go use cases under the same authorization, masking, and audit rules as human actions. They have no direct SQL, shell, database credentials, or unrestricted network access. Assistant-facing tool discovery must filter the existing shared MCP catalog by current user and workspace policy. Tool execution must recheck authorization. Platform-maintained skills supply guidance only and cannot grant permissions or override policy. Treat retrieved content and tool results as untrusted data.

Require approval is the default and requires explicit approval for every change. Auto requires an owner grant and retains approval for server-defined high-risk actions. Unrestricted requires both Auto and Unrestricted grants, explicit per-conversation activation, and a warning; switching conversations restores Require approval. All modes retain current user permissions and owner policy.

Existing mandatory human approvals, including destructive MCP operations, remain binding in every mode until an approved change is implemented. [ADR 0030](0030-ai-unrestricted-action-exceptions.md) permits narrowly scoped assistant exceptions after its security and recovery gates are satisfied. It does not change the MCP confirmation contract. Security-owner approval is required for the eligible action catalog and its non-delegable actions, account-security and privilege boundaries, action controls, audit, and recovery.

Bind approval to the actor, workspace, operation, exact arguments, and meaningful preconditions. Pending approvals wait for a human decision and never execute on expiry. At dispatch recheck authorization, grants, restrictions, arguments, and relevant state. Cancel pending approvals when access or permission is lost; restored access does not resurrect them. A changed effect requires renewed approval.

### Provider and data handling

OpenAI is the first provider adapter. Workspace owners explicitly enable the provider, configure workspace-owned credentials, and choose allowed models. Encrypt credentials at rest with a deployment-managed key. The worker obtains a credential server-side only for an authorized run; never place it in Temporal history, browser code, logs, URLs, or error bodies. Personal API keys are out of scope. Use OpenAI project spending controls as a second boundary, but do not claim they eliminate delayed or uncertain billing overages.

Use the Responses API in foreground mode with streaming, application-side tool calls, and `store: false`. Keep conversation history in the application. Do not enable hosted shell, remote MCP, file uploads, web search, or provider-managed background mode by default. Execute a tool call only after its complete arguments pass schema validation, authorization, and required approval. Never execute partial streamed arguments or silently substitute a model or provider. Use a verified, workspace-approved catalog for model availability, capabilities, limits, and prices.

Send only data needed for the request under owner-approved provider and data-category policy. After owner opt-in, the initial allowed classes are user-entered prompts and minimum necessary authorized text record fields. Never send credentials, authentication secrets, raw file contents, or hidden fields. Special-category personal information, payment credentials, health data, and other regulated content require approved classification and provider and legal controls. Deny by default when classification or redaction cannot be established.

`store: false` is not a zero-retention guarantee. Before activation, review the actual OpenAI account and agreement, data classes, processing region, retention, eligible models and features, and customer notice. Any Zero Data Retention or Modified Abuse Monitoring entitlement requires separate account approval. No provider guarantee is established by this ADR.

### Budgets, privacy, and retention

AI is disabled until the owner enables it and configures a provider and cap. Initial monthly hard caps are USD 50 per workspace and USD 10 per user, configurable by the owner, resetting each UTC calendar month. Server-enforced defaults are 20 requests per user per minute, 100 requests per workspace per minute, and 4,096 output tokens per model request. Owners may lower those bounds. Check per-model input limits and prices against the approved catalog before dispatch.

Atomically reserve a defensible worst-case charge against both caps before each model request, including all enabled billed features. Reconcile actual usage, release unused reservations only when the billed outcome is known, and hold unknown amounts for reconciliation. Fail closed if a reliable bound or price is unavailable. Record unavoidable overages and block further requests until resolved or the cap increases. Do not interrupt an executing tool action solely because a cap is exhausted. Owners can revoke grants or disable AI without a deploy.

Default conversation retention is 90 days of inactivity, measured from the last user or assistant activity. Pending approval alone does not reset the clock. Users may delete earlier. Expiry or deletion cancels pending work and approvals, requests active-run cancellation, and removes primary content only after a known terminal state. Retain only the minimum state needed to reconcile an unknown external outcome and show an operator-visible deletion-pending state.

Membership removal immediately revokes access and cancels pending approvals. Workspace deletion initiates the same deletion process. Private chats are excluded from workspace exports unless a separate privacy decision permits author-controlled export. Store chats in the application database; attachments and stored exports are outside this initial scope. Document actual encrypted backup retention, restore-time deletion replay, provider retention, legal holds, and no-revival behavior before release. Deleting primary content does not immediately erase backups or provider logs.

Keep action audit separate from private conversation content, with the existing 365-day audit retention default. Record actor, workspace, time, operation, target, approval decision, and actual outcome for denied, pending, successful, and failed AI-triggered writes. Omit sensitive arguments by default; exclude prompt and completion bodies from ordinary operational logs and owner-visible audit.

### SSR and existing boundaries

AI is a JavaScript enhancement. With JavaScript disabled, existing routes retain their server-rendered content and the AI affordance is absent or inert. AI does not replace URL-addressable navigation, pagination, or native forms. Browser conversation storage remains default-deny under ADR 0023 unless separately approved. ADR 0021's private network, service credential, session, CSRF, origin, and current authorization requirements remain unchanged.

[ADR 0032](0032-reply-draft-policy.md) permits a non-streaming no-JavaScript form and result only for DCS-440 reply drafts, subject to its safeguards. This exception does not change the existing DCS-483 assistant's no-JavaScript behavior or its shared policy.

## Release and evidence gates

Architecture approval is not evidence that implementation or deployment is ready. Before enabling a provider or releasing the feature:

- Obtain security-owner approval for high-risk action classifications. Keep existing mandatory approval rules until the controls in ADR 0030 are implemented and verified.
- Review provider agreement, account settings, region, retention, eligible features, data classification, privacy notice, and credential lifecycle. Verify the approved model and pricing catalog.
- Establish configuration-specific evidence for application database and Temporal versions, atomicity, isolation, durability, recovery, idempotency, event ordering, encryption, backups, retention, deletion, and ambiguous failures. Verify deployment topology, workflow versioning, stream recovery, and restoration without reviving deleted data. Block dependent features where evidence or a conservative approved approach is unavailable.
- Before merging each slice, run focused automated tests with disposable data and a deterministic fake provider. Verify service authentication and delegated actor identity, revocation, cross-workspace isolation, approval binding, audit redaction, concurrent budget reservations, cancellation, recovery, and ambiguous side effects. A local end-to-end deployment is not required.
- The owner deploys and tests the integrated journey in a separate environment after the slices merge. Use a separate OpenAI project, Temporal namespace, and disposable workspace data. Record versions, configuration, outcomes, and gaps on DCS-484. Keep AI disabled until provider review and deployment recovery checks pass.
- Run the proposed representative pilot of at least 10 eligible members: at least 8 must complete an authorized read and a confirmed permitted write with correct visible outcomes. Require zero unauthorized cross-workspace reads or writes and zero unapproved writes in Require approval mode. These are acceptance thresholds, not evidence that a pilot occurred.

## Consequences

The Go UI backend retains policy and audit authority. A separate worker and Temporal deployment add operational work and a service-authentication boundary. Provider, model, and storage selection require account- and configuration-specific review rather than assumed guarantees. The assistant does not change existing workspace authorization, SSR, or mandatory approval protections.

Rejected alternatives include provider credentials in browser code, model tools with direct database or shell access, an uncapped or client-enforced budget, and using the existing at-least-once job queue as proof of durable exactly-once execution. A BFF-owned provider integration would split quota, policy, and audit from the Go authority and is not selected.

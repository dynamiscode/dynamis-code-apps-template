# Documentation Router

Read only the route needed for the change.

| Task | Read | Skill |
|---|---|---|
| Add an ordinary feature slice | [Architecture](architecture.md), affected interface contract, [development](development.md) | [implement-go-feature](../.agents/skills/implement-go-feature/SKILL.md) |
| Add or change a validator or repository check | [Validator design](agents/validator-design.md) | None |
| Design or remove tests, or change CI | [Test and CI practices](development.md#test-and-ci-practices) | None |
| Diagnose a failed pull request check | [Diagnose CI failures](development.md#diagnose-ci-failures) | None |
| Open or update a pull request | [Pull requests and merge guidance](development.md#pull-requests-and-merge-guidance), [PR template](../.github/pull_request_template.md) | None |
| Change schema, migrations, repositories, retention, export, or restore | [Architecture](architecture.md), [data lifecycle](data-lifecycle.md), [operations](operations.md) | [change-go-data](../.agents/skills/change-go-data/SKILL.md) |
| Change authentication, authorization, workspaces, roles, credentials, or OIDC | [Authentication](authentication.md), [configuration](configuration.md), [security](../SECURITY.md) | [change-go-identity](../.agents/skills/change-go-identity/SKILL.md) |
| Change workspace member management, role changes, removal, or ownership transfer | [Authentication](authentication.md), [web behavior](web.md), [accessibility](accessibility.md) | [change-go-identity](../.agents/skills/change-go-identity/SKILL.md) |
| Change workspace invitation management, acceptance, or return state | [Authentication](authentication.md), [web behavior](web.md), [data lifecycle](data-lifecycle.md), [operations](operations.md) | [change-go-identity](../.agents/skills/change-go-identity/SKILL.md) and [change-go-data](../.agents/skills/change-go-data/SKILL.md) |
| Change MCP or CLI behavior | [API](api.md), [MCP](mcp.md), [CLI](cli.md) | [change-go-agent-surfaces](../.agents/skills/change-go-agent-surfaces/SKILL.md) |
| Change entity keys, short IDs, type codes, or typed audit, idempotency, and job keys | [Identity keys decision](decisions/0011-identity-integer-keys.md), [Short-ID codec decision](decisions/0009-short-id-codec.md), [Architecture](architecture.md#ids-time-and-transactions) | [change-go-data](../.agents/skills/change-go-data/SKILL.md) |
| Change web, WebMCP, or realtime behavior | [Web](web.md), [accessibility](accessibility.md), [UX standard](ux.md), [UX review](ux-review.md), [API](api.md) | [implement-go-feature](../.agents/skills/implement-go-feature/SKILL.md), [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) for browser journeys |
| Add a destination or change a shared control | [Navigation patterns](design-language.md#navigation-patterns), [navigation contract](interaction-design.md#navigation-contract-for-fixes-and-new-features), [regression cases](interaction-design.md#regression-cases-for-shared-controls) | [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) |
| Change a UI SDK wrapper (`frontend/src/components/ui/`) | [UI SDK](ui-sdk.md) | None |
| Discover stories, capture component or overlay screenshots, or update visual baselines | [Component previews](development.md#component-previews) | None |
| Measure browser performance | [Method and asset inventory](ui-measurement.md), [workspace evidence](ui-measurement-workspace.md) | None |
| Measure administration and data screens | [Administration evidence](ui-measurement-admin.md), [reconciliation and budget recommendation](ui-measurement-reconciliation-450.md) | None |
| Measure account, authentication, and public screens | [Identity evidence](ui-measurement-identity.md) | None |
| Deploy, operate, back up, restore, or upgrade | [Deployment](deployment.md), [operations](operations.md), [configuration](configuration.md) | None |
| Debug a deployed Railway service or stale image | [Railway image updates](deployment.md#railway-image-updates), [Troubleshooting](operations.md#troubleshooting) | None |
| Prepare or collect deployed AI verification evidence for DCS-504 | [AI deployment verification](ai-deployment-verification.md), [deployment](deployment.md), [operations](operations.md), [configuration](configuration.md) | None |
| Generate, update, or release the template | [Template lifecycle](template-lifecycle.md), [release](release.md), [capabilities](capabilities.md) | [verify-template-conformance](../.agents/skills/verify-template-conformance/SKILL.md) for verification |
| Set up a generated application (identity, sample, demo, verify gate) | [Template lifecycle](template-lifecycle.md) | [setup-generated-app](../.agents/skills/setup-generated-app/SKILL.md) |
| Maintain licensing, contribution, dependency attribution, or repository governance | [Governance](governance.md), [security](../SECURITY.md), [contribution guide](../CONTRIBUTING.md) | None |
| Maintain formal verification after covered code changes | [Formal verification maintenance](agents/formal-verification.md) | None |
| Propose a deferred capability | [Capabilities](capabilities.md), [decisions](decisions/README.md) | None; accept its trigger first |

For approved but not yet implemented finance and inventory boundaries, see
[ADR 0034](decisions/0034-finance-inventory-boundaries.md) and DCS-427.

For the approved engagement redesign requirements and outstanding decisions,
see [engagement workflow decisions](engagement-workflow-decisions.md). These
requirements do not describe implemented behavior.

## Large document routes

Open only the linked section of these larger references.

- [Architecture](architecture.md): [runtime shape](architecture.md#runtime-shape), [dependency rules](architecture.md#dependency-rules), [data and scaling](architecture.md#data-and-scaling), [IDs, time, and transactions](architecture.md#ids-time-and-transactions), [domain state machines](architecture.md#domain-state-machines), [asynchronous state machines](architecture.md#asynchronous-state-machines), [use-case registry and kernel](architecture.md#use-case-registry-and-kernel), [profile composition](architecture.md#profile-composition).
- [Authentication](authentication.md): [first owner](authentication.md#first-owner), [local authentication](authentication.md#local-authentication), [workspace permissions](authentication.md#workspace-permissions), [invitations and API tokens](authentication.md#invitations-and-api-tokens), [SCIM provisioning](authentication.md#scim-provisioning), [OIDC](authentication.md#oidc), [audit data](authentication.md#audit-data).
- [Configuration](configuration.md): [SQLite](configuration.md#sqlite), [PostgreSQL](configuration.md#postgresql), [OIDC](configuration.md#oidc), [MFA and passkeys](configuration.md#mfa-and-passkeys), [invitation email](configuration.md#invitation-email), [webhooks](configuration.md#webhooks), [files](configuration.md#files), [HTTP](configuration.md#http), [AI deployment verification](configuration.md#ai-deployment-verification), [use-case exposure](configuration.md#use-case-exposure).
- [API](api.md): [consumer quickstart](api.md#consumer-quickstart), [endpoints](api.md#endpoints), [webhooks](api.md#webhooks), [contract rules](api.md#contract-rules), [compatibility](api.md#compatibility).
- [Development](development.md): [setup](development.md#setup), [change workflow](development.md#change-workflow), [component previews](development.md#component-previews), [pull requests and merge guidance](development.md#pull-requests-and-merge-guidance), [diagnose CI failures](development.md#diagnose-ci-failures), [checks](development.md#checks), [test and CI practices](development.md#test-and-ci-practices), [worktree and branch lifecycle](development.md#worktree-and-branch-lifecycle).
- [Capabilities](capabilities.md): [approved future finance and inventory](capabilities.md#approved-future-finance-and-inventory-dcs-427-dcs-502), [profile status](capabilities.md#profile-status), [required standard groups](capabilities.md#required-standard-groups), [deferred capabilities](capabilities.md#deferred-capabilities), [phase 01 evidence](capabilities.md#phase-01-evidence).
- [Operations](operations.md): [health, telemetry, and limits](operations.md#health-telemetry-and-limits), [webhook delivery](operations.md#webhook-delivery), [backup and restore](operations.md#backup-and-restore), [upgrades and alerts](operations.md#upgrades-and-alerts), [troubleshooting](operations.md#troubleshooting).
- [Engagement workflow decisions](engagement-workflow-decisions.md): [approved](engagement-workflow-decisions.md#approved), [implementation decisions](engagement-workflow-decisions.md#implementation-decisions), [implementation gates](engagement-workflow-decisions.md#implementation-gates), [remaining current-journey audit](engagement-workflow-decisions.md#remaining-current-journey-audit).
- [AI deployment verification](ai-deployment-verification.md): [what the harness checks](ai-deployment-verification.md#what-the-harness-checks), [command](ai-deployment-verification.md#command), [operator-supplied values](ai-deployment-verification.md#operator-supplied-non-secret-values), [runbook](ai-deployment-verification.md#runbook), [recording evidence and limitations](ai-deployment-verification.md#recording-evidence-and-limitations), [automated harness tests](ai-deployment-verification.md#automated-harness-tests).
- [Private UI API contract](private-ui-api.md): [keep the Go API private](private-ui-api.md#keep-the-go-api-private), [forward Go-owned sessions](private-ui-api.md#forward-go-owned-sessions), [verify CSRF](private-ui-api.md#verify-csrf-on-every-mutation), [authorize in Go](private-ui-api.md#authorize-every-private-operation-in-go), [return JSON and preserve errors](private-ui-api.md#return-json-and-preserve-go-errors), [stream protected data](private-ui-api.md#stream-protected-data-through-the-bff), [do not persist private query data](private-ui-api.md#do-not-persist-private-query-data), [minimum implementation proof](private-ui-api.md#minimum-implementation-proof), [additive shapes](private-ui-api.md#additive-shapes-adr-0022-implemented).
- [UI SDK](ui-sdk.md): [sources and version pin](ui-sdk.md#sources-and-version-pin), [wrapper contract](ui-sdk.md#wrapper-contract-summary), [form-compatibility rules](ui-sdk.md#form-compatibility-rules-sdk-034-verdicts), [verification harness](ui-sdk.md#verification-harness), [upgrade discipline](ui-sdk.md#upgrade-discipline), [done-gate per wrapper](ui-sdk.md#done-gate-per-wrapper).
- [UI measurement method](ui-measurement.md): [isolated fixture and browser conditions](ui-measurement.md#isolated-fixture-and-browser-conditions), [embedded asset inventory](ui-measurement.md#embedded-asset-inventory), [screen and interaction inventory](ui-measurement.md#screen-and-interaction-inventory-439), [current rerun](ui-measurement.md#current-rerun-on-issue-branch).
- [Workspace journey measurements](ui-measurement-workspace.md): [current acceptance status](ui-measurement-workspace.md#current-acceptance-status), [integrated clean-window measurements](ui-measurement-workspace.md#integrated-clean-window-measurements), [client search sample](ui-measurement-workspace.md#client-search-sample-2026-12-07), [historical coverage](ui-measurement-workspace.md#historical-coverage-before-the-integrated-clean-window).
- [Administration measurement evidence](ui-measurement-admin.md): [isolated timing run](ui-measurement-admin.md#isolated-timing-run), [state and attribution checks](ui-measurement-admin.md#state-and-attribution-checks), [current rerun](ui-measurement-admin.md#current-rerun-on-issue-branch).
- [UX responsiveness implementation map](ux-responsiveness-ideas.md): historical Go-rendered map; [workspace and product screens](ux-responsiveness-ideas.md#workspace-and-product-screens), [administration and settings](ux-responsiveness-ideas.md#workspace-administration-and-settings), [account and public screens](ux-responsiveness-ideas.md#account-authentication-and-public-screens), [dialogs and components](ux-responsiveness-ideas.md#dialogs-and-interactive-components), [cross-cutting plan](ux-responsiveness-ideas.md#cross-cutting-implementation-plan), [verification and sequencing](ux-responsiveness-ideas.md#verification-and-sequencing).

## Sources of truth

| Concern | Source |
|---|---|
| Architecture and dependency boundaries | [Architecture](architecture.md), accepted [decisions](decisions/README.md) |
| Runtime configuration | [Configuration](configuration.md), `internal/platform/config` |
| HTTP contract | [OpenAPI](../api/openapi.json), [API](api.md) |
| Database history | `internal/platform/database/migrations/` |
| Authentication and authorization | [Authentication](authentication.md), shared identity policy |
| Browser, WebMCP, and realtime behavior | [Web](web.md), [accessibility](accessibility.md), [UX standard](ux.md) |
| UI SDK wrapper contract, catalog verdicts, form rules | [UI SDK](ui-sdk.md), `frontend/src/components/ui/` |
| Agent surfaces | [MCP](mcp.md), [CLI](cli.md), optional [WebMCP contract](web.md#webmcp-progressive-enhancement) |
| Operations and data lifecycle | [Operations](operations.md), [data lifecycle](data-lifecycle.md) |
| Conformance and deferred triggers | [Capabilities](capabilities.md) |
| Recurring procedures | `.agents/skills/` |
| Domain vocabulary | [Glossary](../GLOSSARY.md) |
| Domain-doc rules | [Domain docs](agents/domain.md) |

Behavior claims require code or runnable evidence. Link generated contracts and
migrations; do not duplicate them in prose.

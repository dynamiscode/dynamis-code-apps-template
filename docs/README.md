# Documentation Router

Read only the route needed for the change.

| Task | Read | Skill |
|---|---|---|
| Add an ordinary feature slice | [Architecture](architecture.md), affected interface contract, [development](development.md) | `implement-go-feature` |
| Add or change a validator or repository check | [Validator design](agents/validator-design.md) | None |
| Design or remove tests, or change CI | [Test and CI practices](development.md#test-and-ci-practices) | None |
| Diagnose a failed pull request check | [Diagnose CI failures](development.md#diagnose-ci-failures) | None |
| Open or update a pull request | [Pull requests and merge guidance](development.md#pull-requests-and-merge-guidance), [PR template](../.github/pull_request_template.md) | `pr` |
| Change schema, migrations, repositories, retention, export, or restore | [Architecture](architecture.md), [data lifecycle](data-lifecycle.md), [operations](operations.md) | `change-go-data` |
| Change authentication, authorization, workspaces, roles, credentials, or OIDC | [Authentication](authentication.md), [configuration](configuration.md), [security](../SECURITY.md) | `change-go-identity` |
| Change workspace member management, role changes, removal, or ownership transfer | [Authentication](authentication.md), [web behavior](web.md), [accessibility](accessibility.md) | `change-go-identity` |
| Change workspace invitation management, acceptance, or return state | [Authentication](authentication.md), [web behavior](web.md), [data lifecycle](data-lifecycle.md), [operations](operations.md) | `change-go-identity` and `change-go-data` |
| Change MCP or CLI behavior | [API](api.md), [MCP](mcp.md), [CLI](cli.md) | `change-go-agent-surfaces` |
| Change entity keys, short IDs, type codes, or typed audit, idempotency, and job keys | [Identity keys decision](decisions/0011-identity-integer-keys.md), [Short-ID codec decision](decisions/0009-short-id-codec.md), [Architecture](architecture.md#ids-time-and-transactions) | `change-go-data` |
| Change web, WebMCP, or realtime behavior | [Web](web.md), [accessibility](accessibility.md), [UX standard](ux.md), [UX review](ux-review.md), [API](api.md) | `implement-go-feature`, `ux-workflow` for browser journeys |
| Change a UI SDK wrapper (`frontend/src/components/ui/`) | [UI SDK](ui-sdk.md) | None |
| Discover stories, capture component or overlay screenshots, or update visual baselines | [Component previews](development.md#component-previews) | None |
| Measure browser performance | [Method and asset inventory](ui-measurement.md), [workspace evidence](ui-measurement-workspace.md) | None |
| Measure administration and data screens | [Administration evidence](ui-measurement-admin.md), [reconciliation and budget recommendation](ui-measurement-reconciliation-450.md) | None |
| Measure account, authentication, and public screens | [Identity evidence](ui-measurement-identity.md) | None |
| Deploy, operate, back up, restore, or upgrade | [Deployment](deployment.md), [operations](operations.md), [configuration](configuration.md) | None |
| Prepare or collect deployed AI verification evidence for DCS-504 | [AI deployment verification](ai-deployment-verification.md), [deployment](deployment.md), [operations](operations.md), [configuration](configuration.md) | None |
| Generate, update, or release the template | [Template lifecycle](template-lifecycle.md), [release](release.md), [capabilities](capabilities.md) | `verify-template-conformance` for verification |
| Set up a generated application (identity, sample, demo, verify gate) | [Template lifecycle](template-lifecycle.md) | `setup-generated-app` |
| Maintain licensing, contribution, dependency attribution, or repository governance | [Governance](governance.md), [security](../SECURITY.md), [contribution guide](../CONTRIBUTING.md) | None |
| Maintain formal verification after covered code changes | [Formal verification maintenance](agents/formal-verification.md) | `maintain-formal-verification-skill` |
| Propose a deferred capability | [Capabilities](capabilities.md), [decisions](decisions/README.md) | None; accept its trigger first |

For approved but not yet implemented finance and inventory boundaries, see
[ADR 0034](decisions/0034-finance-inventory-boundaries.md) and DCS-427.

For the approved engagement redesign requirements and outstanding decisions,
see [engagement workflow decisions](engagement-workflow-decisions.md). These
requirements do not describe implemented behavior.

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

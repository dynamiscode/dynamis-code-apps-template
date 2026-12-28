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
| Change a UI SDK wrapper (`frontend/src/components/ui/`) | [UI SDK](ui-sdk.md) | [ui-sdk](../.agents/skills/ui-sdk/SKILL.md) |
| Discover stories, capture component or overlay screenshots, or update visual baselines | [Component previews](development.md#component-previews) | None |
| Deploy, operate, back up, restore, or upgrade | [Deployment](deployment.md), [operations](operations.md), [configuration](configuration.md) | None |
| Debug a deployed Railway service or stale image | [Railway image updates](deployment.md#railway-image-updates), [Troubleshooting](operations.md#troubleshooting) | None |
| Prepare or collect deployed AI verification evidence | [AI deployment verification](ai-deployment-verification.md), [deployment](deployment.md), [operations](operations.md), [configuration](configuration.md) | None |
| Generate, update, or release the template | [Template lifecycle](template-lifecycle.md), [release](release.md), [capabilities](capabilities.md) | [verify-template-conformance](../.agents/skills/verify-template-conformance/SKILL.md) for verification |
| Set up a generated application (identity, sample, demo, verify gate) | [Template lifecycle](template-lifecycle.md) | [setup-generated-app](../.agents/skills/setup-generated-app/SKILL.md) |
| Maintain licensing, contribution, dependency attribution, or repository governance | [Governance](governance.md), [security](../SECURITY.md), [contribution guide](../CONTRIBUTING.md) | None |
| Maintain formal verification after covered code changes | [Formal verification maintenance](agents/formal-verification.md) | None |
| Propose a deferred capability | [Capabilities](capabilities.md), [decisions](decisions/README.md) | None; accept its trigger first |
| Browser journeys and shared interactions | [Interaction design](interaction-design.md), [fixture](development.md#change-workflow) | [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) |
| Domain vocabulary | [Glossary](../GLOSSARY.md), [domain rules](agents/domain.md) | None |
| Engagement requirements and outstanding decisions | [Workflow decisions](engagement-workflow-decisions.md), [stage editor](stage-editor-ux-plan.md) | None |
| Finance and inventory boundaries | [ADR 0034](decisions/0034-finance-inventory-boundaries.md) | None |

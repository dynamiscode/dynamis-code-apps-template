# Documentation Router

Choose one task. For product context see the [product brief](domain/product.md). For visual decisions see the [design language](design/visual-language.md#selected-patterns).

| Task | Read | Skill |
|---|---|---|
| Add an ordinary feature slice | [Architecture](architecture/architecture.md), affected interface contract, [development](development/development.md) | [implement-go-feature](../.agents/skills/implement-go-feature/SKILL.md) |
| Add or change a validator or repository check | [Validator design](agents/validator-design.md) | None |
| Design or remove tests, or change CI | [Test and CI practices](development/development.md#test-and-ci-practices) | None |
| Diagnose a failed pull request check | [Diagnose CI failures](development/development.md#diagnose-ci-failures) | None |
| Open or update a pull request | [Pull requests and merge guidance](development/development.md#pull-requests-and-merge-guidance), [PR template](../.github/pull_request_template.md) | None |
| Change schema, migrations, repositories, retention, export, or restore | [Architecture](architecture/architecture.md), [data lifecycle](contracts/data-lifecycle.md), [operations](operations/operations.md) | [change-go-data](../.agents/skills/change-go-data/SKILL.md) |
| Change authentication, authorization, workspaces, roles, credentials, or OIDC | [Authentication](contracts/authentication.md), [configuration](operations/configuration.md), [security](../SECURITY.md) | [change-go-identity](../.agents/skills/change-go-identity/SKILL.md) |
| Change workspace member management, role changes, removal, or ownership transfer | [Authentication](contracts/authentication.md), [web behavior](contracts/web.md), [accessibility](design/accessibility.md) | [change-go-identity](../.agents/skills/change-go-identity/SKILL.md) |
| Change workspace invitation management, acceptance, or return state | [Authentication](contracts/authentication.md), [web behavior](contracts/web.md), [data lifecycle](contracts/data-lifecycle.md), [operations](operations/operations.md) | [change-go-identity](../.agents/skills/change-go-identity/SKILL.md) and [change-go-data](../.agents/skills/change-go-data/SKILL.md) |
| Change MCP or CLI behavior | [API](contracts/api.md), [MCP](contracts/mcp.md), [CLI](contracts/cli.md) | [change-go-agent-surfaces](../.agents/skills/change-go-agent-surfaces/SKILL.md) |
| Change entity keys, short IDs, type codes, or typed audit, idempotency, and job keys | [Identity keys decision](decisions/0011-identity-integer-keys.md), [Short-ID codec decision](decisions/0009-short-id-codec.md), [Architecture](architecture/architecture.md#ids-time-and-transactions) | [change-go-data](../.agents/skills/change-go-data/SKILL.md) |
| Change web, WebMCP, or realtime behavior | [Web](contracts/web.md), [accessibility](design/accessibility.md), [UX review](design/review.md), [API](contracts/api.md) | [implement-go-feature](../.agents/skills/implement-go-feature/SKILL.md), [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) for browser journeys |
| Add a destination or change a shared control | [Navigation patterns](design/visual-language.md#navigation-patterns), [navigation contract](design/interaction.md#navigation-contract-for-fixes-and-new-features), [regression cases](design/interaction.md#regression-cases-for-shared-controls) | [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) |
| Change a UI SDK wrapper (`frontend/src/components/ui/`) | [UI SDK](design/ui-sdk.md) | [ui-sdk](../.agents/skills/ui-sdk/SKILL.md) |
| Discover stories, capture component or overlay screenshots, or update visual baselines | [Component previews](development/development.md#component-previews) | None |
| Deploy, operate, back up, restore, or upgrade | [Deployment](operations/deployment.md), [operations](operations/operations.md), [configuration](operations/configuration.md) | None |
| Debug a deployed Railway service or stale image | [Railway image updates](operations/deployment.md#railway-image-updates), [Troubleshooting](operations/operations.md#troubleshooting) | None |
| Prepare or collect deployed AI verification evidence | [AI deployment verification](operations/ai-deployment-verification.md), [deployment](operations/deployment.md), [operations](operations/operations.md), [configuration](operations/configuration.md) | None |
| Generate, update, or release the template | [Template lifecycle](template/lifecycle.md), [release](template/release.md), [UX verification](design/review.md), [capabilities](template/capabilities.md) | [verify-template-conformance](../.agents/skills/verify-template-conformance/SKILL.md) for verification |
| Set up a generated application (identity, sample, demo, verify gate) | [Template lifecycle](template/lifecycle.md) | [setup-generated-app](../.agents/skills/setup-generated-app/SKILL.md) |
| Maintain licensing, contribution, dependency attribution, or repository governance | [Governance](development/governance.md), [security](../SECURITY.md), [contribution guide](../CONTRIBUTING.md) | None |
| Maintain formal verification after covered code changes | [Formal verification maintenance](agents/formal-verification.md) | None |
| Propose a deferred capability | [Capabilities](template/capabilities.md), [decisions](decisions/README.md) | None; accept its trigger first |
| Choose a browser interaction | [Choose by task](design/interaction.md#choose-by-task), [fixture](development/development.md#change-workflow) | [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) |
| Change a list or report | [Responsive layouts](design/interaction.md#responsive-lists-and-reports), [row actions](design/interaction.md#actions-in-compact-lists) | [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) |
| Change a form or settings screen | [Sensitive fields](design/interaction.md#forms-with-sensitive-fields), [conditional fields](design/interaction.md#forms-that-change-with-a-choice), [multiple editors](design/interaction.md#settings-with-multiple-editors) | [ux-workflow](../.agents/skills/ux-workflow/SKILL.md) |
| Domain vocabulary | [Glossary](domain/glossary.md), [domain rules](agents/domain.md) | None |
| Engagement requirements and outstanding decisions | [Workflow decisions](domain/engagement-workflow-decisions.md), [stage editor](design/stage-editor-ux-plan.md) | None |
| Finance and inventory boundaries | [ADR 0034](decisions/0034-finance-inventory-boundaries.md) | None |

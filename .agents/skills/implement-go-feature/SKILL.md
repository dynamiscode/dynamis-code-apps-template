---
name: implement-go-feature
description: Add or change an ordinary Dynamis Code Go vertical feature across shared use cases, web or REST adapters, tests, contracts, and implemented-behavior docs. Do not use for identity, schema-only, MCP-only, or release work.
---

# Implement Go Feature

Read [AGENTS.md](../../../AGENTS.md),
[architecture](../../../docs/architecture.md), and the matching route in
[docs/README.md](../../../docs/README.md).

## Outcome

Deliver one bounded vertical slice whose business behavior lives in a shared
application use case and whose adapters contain transport concerns only.

## Workflow

1. Trace the current feature, callers, authorization policy, transaction
   boundary, repository, adapters, contracts, and tests before editing.
2. Define the workspace scope, permission, validation, transaction,
   concurrency, audit, limit, and failure behavior.
3. Implement domain/application behavior first. Add an interface only at a real
   I/O boundary or useful test seam.
4. Reuse shared HTTP, Problem Details, authorization, audit, telemetry, and
   rendering infrastructure.
5. Update OpenAPI for REST behavior. Keep full-page and HTMX fragment behavior
   consistent; preserve keyboard paths and accessible controls where practical; no-JavaScript operation is not required (ADR 0036).
6. Add the smallest use-case and adapter checks that fail on regression.
7. Update canonical implemented-behavior docs, changelog, and capability
   evidence in the same change.

## Boundaries

- Do not create feature-local middleware, auth, logging, retries, error types,
  or database frameworks.
- Do not add a service, protocol, dependency, or deferred capability without
  its accepted trigger and decision.
- Route identity changes through `change-go-identity`, database-shape changes
  through `change-go-data`, and MCP/CLI changes through
  `change-go-agent-surfaces`.

For new browser journeys or meaningful interaction or visual changes, follow
[ux-workflow](../ux-workflow/SKILL.md), define journey acceptance criteria, and
follow [UX review](../../../docs/ux-review.md) for the `full-ci` or release deep
gate. Ordinary fast PRs use `make fast-check` and quick verification; a passing
service or browser test alone is not a UX review.

## Verify and stop

Run focused tests and `make fast-check`, then applicable checks in [development](../../../docs/development.md#checks).
Use `make full-check`, `make verify`, or the `full-ci` PR label for release-level
verification. Stop on a contract conflict, missing workspace boundary, unclear
destructive behavior, or missing canonical contract. Report blockers instead of
inventing policy.

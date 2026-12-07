# 0019: Delegated management authority without membership

- Status: accepted
- Date: 2026-11-30
- Owners: product and template maintainers

## Context

A managing workspace needs to control selected settings in a managed workspace without joining it or accessing its feature data. The current membership-based authorization boundary does not express this relationship.

## Decision

A management relationship belongs to the managing workspace, not the inviter. It grants named management categories, with separate rights to exercise and delegate each category. The managing workspace's current owners and admins may exercise its grants; its members and viewers receive no management authority through the relationship. Categories not explicitly granted are denied.

The managed workspace's owner consents to the initial grant by accepting its creation invitation and must approve any expansion. Authorized owners and admins of the managing workspace may narrow or revoke direct grants without that approval. A grant can pass through descendants only where every intervening relationship permits the category and its delegation; revocation immediately removes authority derived through the revoked right.

Management authority is limited to granted operations and does not confer membership, ordinary workspace navigation, or feature-data access. Instance administration alone grants no workspace settings or data access, including emergency access. Directly created workspaces have no manager by default. Existing members retain their ordinary workspace permissions, subject to explicitly granted management controls.

All interfaces check current authority for each operation. Tokens cannot exceed their holder's current authority, and existing tokens lose revoked authority immediately. The managed owner can see the manager, effective categories, their sources, and grant changes. Audit records identify the actor and managing workspace without exposing protected secrets.

## Consequences

Managers can administer permitted settings without broad access to tenant data. Authorization must evaluate current roles and the applicable relationship chain consistently across web, REST, MCP, and CLI. Revocation does not undo applied settings or automatically delete relationships; operations remain subject to any remaining effective management controls.

Making managers workspace members or granting instance administrators implicit access would be simpler to express, but would blur the separation between administration and feature-data access. A separate emergency access mechanism would require its own design.

## Revisit when

A supported use case requires delegated feature-data access or an explicit emergency recovery mechanism that cannot be expressed without changing this boundary.

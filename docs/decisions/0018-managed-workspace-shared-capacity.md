# 0018: Shared capacity for managed workspaces

- Status: accepted
- Date: 2026-11-30
- Owners: product and template maintainers

## Context

Managed workspaces may themselves manage workspaces. An ancestor needs to limit resource use across its own workspace and all descendants without granting access to their feature data.

## Decision

Each configured resource limit applies to the workspace and its entire managed subtree. Every growth operation must fit all applicable ancestor limits. A child may have a stricter limit, and an unlimited child remains subject to finite ancestor limits.

Child limits are ceilings, not reservations. Their sum may exceed the ancestor's limit, and siblings compete for the remaining shared capacity. Admission must prevent concurrent operations from exceeding any applicable limit.

Lowering a limit preserves existing data. Growth of an over-limit resource is blocked until capacity is available. Restoring a deleted workspace may exceed limits; restoration preserves data and blocks subsequent growth until usage falls below the relevant limits.

## Consequences

Unused capacity can be shared across the subtree, but no child is guaranteed capacity. Guaranteed allocations would require explicit reservation and admission rules; this decision does not provide them. Enforcement must account for the net usage change at every affected ancestor without exposing another workspace's private usage.

## Revisit when

A product requirement needs guaranteed capacity, billing-based allocation, or resource accounting that cannot use shared subtree limits.

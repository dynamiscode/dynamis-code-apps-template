# 0020: Management relationship lifecycle

- Status: accepted
- Date: 2026-12-01
- Owners: product and template maintainers

## Context

Managed workspaces form a hierarchy whose grants, restrictions, and shared capacity depend on its relationships. Deleting an intermediate workspace must not delete its independent descendants or silently grant an ancestor new authority.

## Decision

This implementation does not provide voluntary detachment from management. A workspace owner may schedule or request deletion; management authority alone does not grant deletion rights.

Deleting a managed workspace atomically promotes its direct children to its own manager. Deeper relationships remain intact. The new direct grants are limited to the exercise and delegation rights the manager already held through the deleted workspace. An unmanaged root cannot be deleted while it has active managed children because there is no manager to receive them.

Deleted workspaces remain recoverable for 30 days by their former owners under their original manager. Their promoted children do not move back on restoration. If the original manager is unavailable, restoration waits for it; if that manager is permanently removed, restoration is unavailable. Retained files continue to count against surviving ancestors until permanently removed.

## Consequences

Promotion preserves managed descendants without cascading their deletion or permitting voluntary detachment. It can reduce effective authority, and owners must be notified of the new manager and resulting rights. The inability to restore a workspace after permanent removal of its original manager is a deliberate recovery constraint.

Detachment and automatic cascading deletion were rejected for this implementation. Restoring descendants to their former relationship would change their existing management relationship, which is outside this effort's scope.

## Revisit when

The product supports voluntary detachment, transfer of existing workspaces, or a recovery process that can restore a workspace without its original manager.

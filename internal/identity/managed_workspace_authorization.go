package identity

import (
	"context"
	"database/sql"
	"errors"
)

type ManagementCategory string

const (
	ManagementLimits      ManagementCategory = "limits"
	ManagementFeatures    ManagementCategory = "features"
	ManagementConnections ManagementCategory = "connections"
)

func (g ManagementGrants) category(category ManagementCategory) (ManagementRight, bool) {
	switch category {
	case ManagementLimits:
		return g.Limits, true
	case ManagementFeatures:
		return g.Features, true
	case ManagementConnections:
		return g.Connections, true
	default:
		return ManagementRight{}, false
	}
}

// AuthorizeManagedWorkspace checks management rights without authorizing feature data.
func (s *Service) AuthorizeManagedWorkspace(ctx context.Context, actor Principal, target WorkspaceID, category ManagementCategory) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeManagedWorkspace(ctx, tx, actor, target, category); err != nil {
		return err
	}
	return tx.Commit()
}

// AuthorizeManagedWorkspaceInTx serializes management writes with grant changes.
func (s *Service) AuthorizeManagedWorkspaceInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, category ManagementCategory) error {
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return err
	}
	return s.authorizeManagedWorkspace(ctx, tx, actor, target, category)
}

// LockManagedWorkspaceGraphInTx serializes control writes with management changes.
func (s *Service) LockManagedWorkspaceGraphInTx(ctx context.Context, tx *sql.Tx) error {
	return s.lockManagedGrantGraph(ctx, tx)
}

// CheckManagedWorkspaceInTx checks current authority in an existing transaction.
func (s *Service) CheckManagedWorkspaceInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, category ManagementCategory) error {
	return s.authorizeManagedWorkspace(ctx, tx, actor, target, category)
}

func (s *Service) authorizeManagedWorkspace(ctx context.Context, q rowQueryer, actor Principal, target WorkspaceID, category ManagementCategory) error {
	if target == actor.WorkspaceID {
		return ErrForbidden
	}
	current, err := s.authorizePrincipal(ctx, q, actor, actor.WorkspaceID, WorkspaceUpdate)
	if err != nil || (current.Role != Owner && current.Role != Admin) {
		return ErrForbidden
	}
	return s.managedWorkspaceAuthority(ctx, q, actor.WorkspaceID, target, category)
}

// ManagedWorkspaceAuthorityInTx checks workspace-to-workspace authority without granting membership.
// Callers must serialize graph changes before relying on this result.
func (s *Service) ManagedWorkspaceAuthorityInTx(ctx context.Context, tx *sql.Tx, manager, target WorkspaceID, category ManagementCategory) error {
	return s.managedWorkspaceAuthority(ctx, tx, manager, target, category)
}

func (s *Service) managedWorkspaceAuthority(ctx context.Context, q rowQueryer, manager, target WorkspaceID, category ManagementCategory) error {
	if manager == target {
		return ErrForbidden
	}
	var deleted int
	if err := s.queryRow(ctx, q, `SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id IN (?, ?)`, manager, target).Scan(&deleted); err != nil {
		return err
	}
	if deleted != 0 {
		return ErrForbidden
	}
	allowed, err := s.managementDelegation(ctx, q, manager)
	if err != nil {
		return err
	}
	right, valid := allowed.category(category)
	if !valid || !right.Exercise {
		return ErrForbidden
	}
	seen := map[WorkspaceID]bool{}
	workspace := target
	first := true
	for workspace != manager {
		if seen[workspace] {
			return ErrForbidden
		}
		seen[workspace] = true
		var parent WorkspaceID
		var encoded string
		err := s.queryRow(ctx, q, `SELECT managing_workspace_id, grants FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&parent, &encoded)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		grants, err := decodeManagementGrants(encoded)
		if err != nil {
			return err
		}
		right, valid := grants.category(category)
		if !valid || !right.Exercise || (!first && !right.Delegate) {
			return ErrForbidden
		}
		first = false
		workspace = parent
	}
	return nil
}

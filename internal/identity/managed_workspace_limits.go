package identity

import (
	"context"
	"database/sql"
	"errors"
)

// ManagedWorkspaceLimits are ceilings on a workspace and its descendants.
// A nil limit means unlimited; ancestor ceilings still apply.
type ManagedWorkspaceLimits struct {
	Descendants   *int64
	Memberships   *int64
	RetainedBytes *int64
}

type ManagedLimitSource struct {
	WorkspaceName string
	Limits        ManagedWorkspaceLimits
}

type ManagedLimitView struct {
	Direct    ManagedWorkspaceLimits
	Inherited []ManagedLimitSource
	Editable  bool
}

// ManagedLimits returns controls without exposing usage or remaining shared capacity.
func (s *Service) ManagedLimits(ctx context.Context, actor Principal, target WorkspaceID) (ManagedLimitView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return ManagedLimitView{}, err
	}
	defer tx.Rollback()
	if actor.WorkspaceID == target {
		if _, err := s.authorizePrincipal(ctx, tx, actor, target, WorkspaceRead); err != nil {
			return ManagedLimitView{}, err
		}
	} else if err := s.authorizeManagedWorkspace(ctx, tx, actor, target, ManagementLimits); err != nil {
		return ManagedLimitView{}, err
	}
	var view ManagedLimitView
	var parent WorkspaceID
	if err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, target).Scan(&parent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return view, ErrForbidden
		}
		return view, err
	}
	view.Editable = parent == actor.WorkspaceID
	current := target
	seen := map[WorkspaceID]bool{}
	for {
		if seen[current] {
			return ManagedLimitView{}, ErrManagedWorkspaceCapacityUncertain
		}
		seen[current] = true
		var descendants, memberships, retainedBytes sql.NullInt64
		var name string
		err := s.queryRow(ctx, tx, `SELECT w.name, l.descendant_workspace_limit, l.membership_limit, l.retained_file_bytes_limit FROM workspaces w LEFT JOIN managed_workspace_limits l ON l.workspace_id = w.id WHERE w.id = ?`, current).Scan(&name, &descendants, &memberships, &retainedBytes)
		if err != nil {
			return ManagedLimitView{}, err
		}
		limits := ManagedWorkspaceLimits{}
		if descendants.Valid {
			limits.Descendants = &descendants.Int64
		}
		if memberships.Valid {
			limits.Memberships = &memberships.Int64
		}
		if retainedBytes.Valid {
			limits.RetainedBytes = &retainedBytes.Int64
		}
		if current == target {
			view.Direct = limits
		} else if descendants.Valid || memberships.Valid || retainedBytes.Valid {
			view.Inherited = append(view.Inherited, ManagedLimitSource{WorkspaceName: name, Limits: limits})
		}
		err = s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, current).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return ManagedLimitView{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ManagedLimitView{}, err
	}
	return view, nil
}

// SetManagedLimits replaces direct ceilings under current management authority.
func (s *Service) SetManagedLimits(ctx context.Context, actor Principal, target WorkspaceID, limits ManagedWorkspaceLimits, audit AuditContext) error {
	if limits.Descendants != nil && *limits.Descendants < 0 || limits.Memberships != nil && *limits.Memberships < 0 || limits.RetainedBytes != nil && *limits.RetainedBytes < 0 {
		return ErrInvalidProfile
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`); err != nil {
		return err
	}
	if err := s.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, ManagementLimits); err != nil {
		return err
	}
	var parent WorkspaceID
	if err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, target).Scan(&parent); err != nil {
		return err
	}
	if parent != actor.WorkspaceID {
		return ErrForbidden
	}
	_, err = s.exec(ctx, tx, `INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit, membership_limit, retained_file_bytes_limit) VALUES (?, ?, ?, ?) ON CONFLICT (workspace_id) DO UPDATE SET descendant_workspace_limit = excluded.descendant_workspace_limit, membership_limit = excluded.membership_limit, retained_file_bytes_limit = excluded.retained_file_bytes_limit`, target, limits.Descendants, limits.Memberships, limits.RetainedBytes)
	if err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "managed_workspace.limits_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(target), Action: "managed_workspace.limits.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"descendants": limits.Descendants, "memberships": limits.Memberships, "retainedBytes": limits.RetainedBytes}), CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

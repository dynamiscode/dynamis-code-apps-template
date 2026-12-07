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
	Clients       *int64
	RetainedBytes *int64
}

type ManagedLimitSource struct {
	WorkspaceName string
	Limits        ManagedWorkspaceLimits
}

type ManagedLimitView struct {
	WorkspaceName string `json:"-"`
	Direct        ManagedWorkspaceLimits
	Inherited     []ManagedLimitSource
	Editable      bool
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
	if err := s.queryRow(ctx, tx, `SELECT r.managing_workspace_id, w.name FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.workspace_id WHERE r.workspace_id = ?`, target).Scan(&parent, &view.WorkspaceName); err != nil {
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
		var descendants, memberships, clients, retainedBytes sql.NullInt64
		var name string
		err := s.queryRow(ctx, tx, `SELECT w.name, l.descendant_workspace_limit, l.membership_limit, l.client_limit, l.retained_file_bytes_limit FROM workspaces w LEFT JOIN managed_workspace_limits l ON l.workspace_id = w.id WHERE w.id = ?`, current).Scan(&name, &descendants, &memberships, &clients, &retainedBytes)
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
		if clients.Valid {
			limits.Clients = &clients.Int64
		}
		if retainedBytes.Valid {
			limits.RetainedBytes = &retainedBytes.Int64
		}
		if current == target {
			view.Direct = limits
		} else if descendants.Valid || memberships.Valid || clients.Valid || retainedBytes.Valid {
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
	return s.setManagedLimits(ctx, actor, target, limits, audit, false, false)
}

// SetManagedLimitsPreserving retains omitted ceilings for partial updates.
func (s *Service) SetManagedLimitsPreserving(ctx context.Context, actor Principal, target WorkspaceID, limits ManagedWorkspaceLimits, audit AuditContext, keepClients, keepRetained bool) error {
	return s.setManagedLimits(ctx, actor, target, limits, audit, keepClients, keepRetained)
}

func (s *Service) setManagedLimits(ctx context.Context, actor Principal, target WorkspaceID, limits ManagedWorkspaceLimits, audit AuditContext, keepClients, keepRetained bool) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.setManagedLimitsInTx(ctx, tx, actor, target, limits, audit, keepClients, keepRetained); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) setManagedLimitsInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, limits ManagedWorkspaceLimits, audit AuditContext, keepClients, keepRetained bool) error {
	if limits.Descendants != nil && *limits.Descendants < 0 || limits.Memberships != nil && *limits.Memberships < 0 || limits.Clients != nil && *limits.Clients < 0 || limits.RetainedBytes != nil && *limits.RetainedBytes < 0 {
		return ErrInvalidProfile
	}
	if err := s.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, ManagementLimits); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`); err != nil {
		return err
	}
	var parent WorkspaceID
	if err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, target).Scan(&parent); err != nil {
		return err
	}
	if parent != actor.WorkspaceID {
		return ErrForbidden
	}
	if keepClients || keepRetained {
		var clients, retained sql.NullInt64
		err := s.queryRow(ctx, tx, `SELECT client_limit, retained_file_bytes_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&clients, &retained)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if keepClients && clients.Valid {
			limits.Clients = &clients.Int64
		}
		if keepRetained && retained.Valid {
			limits.RetainedBytes = &retained.Int64
		}
	}
	_, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_limits (workspace_id, descendant_workspace_limit, membership_limit, client_limit, retained_file_bytes_limit) VALUES (?, ?, ?, ?, ?) ON CONFLICT (workspace_id) DO UPDATE SET descendant_workspace_limit = excluded.descendant_workspace_limit, membership_limit = excluded.membership_limit, client_limit = excluded.client_limit, retained_file_bytes_limit = excluded.retained_file_bytes_limit`, target, limits.Descendants, limits.Memberships, limits.Clients, limits.RetainedBytes)
	if err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "managed_workspace.limits_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(target), Action: "managed_workspace.limits.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"descendants": limits.Descendants, "memberships": limits.Memberships, "clients": limits.Clients, "retainedBytes": limits.RetainedBytes}), CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return nil
}

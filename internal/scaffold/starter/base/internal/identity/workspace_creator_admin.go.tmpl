package identity

import (
	"context"
	"database/sql"
)

type WorkspaceCreatorAccount struct {
	UserID UserID
	Email  string
	Limit  *int64
	Count  int64
}

type WorkspaceCreatorReview struct {
	Count      int64
	Incomplete bool
}

type StaleWorkspaceCreatorReviewError struct {
	Current WorkspaceCreatorReview
}

func (e *StaleWorkspaceCreatorReviewError) Error() string {
	return "workspace creator review is stale"
}

func (s *Service) RequireInstanceAdminMFA(ctx context.Context, userID UserID, level AuthLevel) error {
	required, err := s.mfaRequiredForRole(ctx, userID, Owner)
	if err != nil {
		return err
	}
	if required && level < AuthLevelMFA {
		return ErrMFARequired
	}
	return nil
}

// ListWorkspaceCreatorAccounts exposes totals, never workspace identities.
func (s *Service) ListWorkspaceCreatorAccounts(ctx context.Context, actor UserID) ([]WorkspaceCreatorAccount, error) {
	if !s.IsInstanceAdmin(ctx, actor) {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.email, a.workspace_limit, (SELECT COUNT(*) FROM workspace_creator_attributions c WHERE c.creator_user_id = u.id AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = c.workspace_id)) FROM users u LEFT JOIN workspace_creation_allowances a ON a.user_id = u.id ORDER BY lower(u.email), u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []WorkspaceCreatorAccount
	for rows.Next() {
		var account WorkspaceCreatorAccount
		var limit sql.NullInt64
		if err := rows.Scan(&account.UserID, &account.Email, &limit, &account.Count); err != nil {
			return nil, err
		}
		if limit.Valid {
			account.Limit = &limit.Int64
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

// SetWorkspaceCreatorAllowance serializes changes with the user's admissions.
func (s *Service) SetWorkspaceCreatorAllowance(ctx context.Context, actor Principal, userID UserID, limit *int64, audit AuditContext, reviewed ...WorkspaceCreatorReview) error {
	if limit != nil && *limit < 0 {
		return ErrInvalidProfile
	}
	if err := s.RequireInstanceAdminMFA(ctx, actor.UserID, actor.AuthLevel); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var one int
	if err := s.queryRow(ctx, tx, `SELECT 1 FROM instance_admins WHERE user_id = ?`, actor.UserID).Scan(&one); err != nil {
		return ErrForbidden
	}
	result, err := s.exec(ctx, tx, `UPDATE users SET email = email WHERE id = ?`, userID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrNotFound
	}
	if len(reviewed) > 0 {
		var current WorkspaceCreatorReview
		err := s.queryRow(ctx, tx, `SELECT
			(SELECT COUNT(*) FROM workspace_creator_attributions c WHERE c.creator_user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = c.workspace_id)),
			EXISTS (SELECT 1 FROM workspaces w LEFT JOIN workspace_creator_attributions a ON a.workspace_id = w.id WHERE a.creator_user_id IS NULL AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id))`, userID).Scan(&current.Count, &current.Incomplete)
		if err != nil {
			return err
		}
		if current != reviewed[0] {
			return &StaleWorkspaceCreatorReviewError{Current: current}
		}
	}
	if limit == nil {
		_, err = s.exec(ctx, tx, `DELETE FROM workspace_creation_allowances WHERE user_id = ?`, userID)
	} else {
		_, err = s.exec(ctx, tx, `INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, ?) ON CONFLICT (user_id) DO UPDATE SET workspace_limit = excluded.workspace_limit`, userID, *limit)
	}
	if err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.creator_allowance.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, TargetType: "user", TargetKey: int64(userID), Action: "workspace.creator_allowance.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"limit": limit}), CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

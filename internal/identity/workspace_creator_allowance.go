package identity

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrWorkspaceCreatorAllowance = errors.New("workspace creation allowance reached")
	ErrWorkspaceCreatorUnknown   = errors.New("workspace creator attribution is incomplete")
)

type WorkspaceCreatorAllowanceError struct {
	Limit int64
	Count int64
}

func (e *WorkspaceCreatorAllowanceError) Error() string { return ErrWorkspaceCreatorAllowance.Error() }
func (e *WorkspaceCreatorAllowanceError) Unwrap() error { return ErrWorkspaceCreatorAllowance }

func (s *Service) checkWorkspaceCreatorAllowance(ctx context.Context, tx *sql.Tx, userID UserID) error {
	// Serialize admissions for the same creator, including concurrent creation in other hierarchies.
	result, err := s.exec(ctx, tx, `UPDATE users SET email = email WHERE id = ?`, userID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrForbidden
	}
	var limit int64
	if err := s.queryRow(ctx, tx, `SELECT workspace_limit FROM workspace_creation_allowances WHERE user_id = ?`, userID).Scan(&limit); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var unknown int64
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM workspaces w LEFT JOIN workspace_creator_attributions a ON a.workspace_id = w.id WHERE a.creator_user_id IS NULL AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id)`).Scan(&unknown); err != nil {
		return err
	}
	if unknown != 0 {
		return ErrWorkspaceCreatorUnknown
	}
	var count int64
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM workspace_creator_attributions a WHERE a.creator_user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = a.workspace_id)`, userID).Scan(&count); err != nil {
		return err
	}
	if count >= limit {
		return &WorkspaceCreatorAllowanceError{Limit: limit, Count: count}
	}
	return nil
}

// WorkspaceCreationAvailable reports whether CreateWorkspace would admit this
// user right now: not single-workspace mode, no unmet MFA gate for the owner
// role, creator attribution complete, and allowance (when one exists) not
// reached. The mutation rechecks every gate race-safely in its transaction.
func (s *Service) WorkspaceCreationAvailable(ctx context.Context, userID UserID, authLevel AuthLevel) (bool, error) {
	if userID == 0 || s.singleWorkspace.Load() {
		return false, nil
	}
	if authLevel < AuthLevelMFA {
		required, err := s.mfaRequiredForRole(ctx, userID, Owner)
		if err != nil {
			return false, err
		}
		if required {
			return false, nil
		}
	}
	var unknown int64
	if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM workspaces w LEFT JOIN workspace_creator_attributions a ON a.workspace_id = w.id WHERE a.creator_user_id IS NULL AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id)`).Scan(&unknown); err != nil {
		return false, err
	}
	if unknown != 0 {
		return false, nil
	}
	var limit int64
	if err := s.queryRow(ctx, s.db, `SELECT workspace_limit FROM workspace_creation_allowances WHERE user_id = ?`, userID).Scan(&limit); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		return false, err
	}
	var count int64
	if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM workspace_creator_attributions a WHERE a.creator_user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = a.workspace_id)`, userID).Scan(&count); err != nil {
		return false, err
	}
	return count < limit, nil
}

func (s *Service) recordWorkspaceCreator(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID, userID UserID) error {
	_, err := s.exec(ctx, tx, `INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?)`, workspaceID, userID)
	return err
}

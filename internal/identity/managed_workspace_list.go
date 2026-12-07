package identity

import (
	"context"
	"database/sql"
)

func (s *Service) ListManagedWorkspaces(ctx context.Context, actor Principal) ([]WorkspaceSummary, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT w.id, w.name, w.locale FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.workspace_id WHERE r.managing_workspace_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id) ORDER BY w.name, w.id`), actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var workspaces []WorkspaceSummary
	for rows.Next() {
		var workspace WorkspaceSummary
		if err := rows.Scan(&workspace.ID, &workspace.Name, &workspace.Locale); err != nil {
			return nil, err
		}
		workspaces = append(workspaces, workspace)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return workspaces, nil
}

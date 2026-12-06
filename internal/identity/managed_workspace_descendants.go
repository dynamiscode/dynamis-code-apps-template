package identity

import (
	"context"
	"database/sql"
	"errors"
)

// ListManagedWorkspaceDescendants returns only descendants the actor may manage.
func (s *Service) ListManagedWorkspaceDescendants(ctx context.Context, actor Principal) ([]WorkspaceSummary, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`WITH RECURSIVE descendants(id) AS (
		SELECT workspace_id FROM managed_workspace_relationships WHERE managing_workspace_id = ?
		UNION SELECT r.workspace_id FROM managed_workspace_relationships r JOIN descendants d ON r.managing_workspace_id = d.id
	) SELECT w.id, w.name, w.locale FROM descendants d JOIN workspaces w ON w.id = d.id JOIN managed_workspace_relationships r ON r.workspace_id = w.id WHERE r.managing_workspace_id <> ? AND w.id <> ? ORDER BY w.name, w.id`), actor.WorkspaceID, actor.WorkspaceID, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	var candidates []WorkspaceSummary
	for rows.Next() {
		var workspace WorkspaceSummary
		if err := rows.Scan(&workspace.ID, &workspace.Name, &workspace.Locale); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, workspace)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var visible []WorkspaceSummary
	for _, workspace := range candidates {
		for _, category := range []ManagementCategory{ManagementLimits, ManagementFeatures, ManagementConnections} {
			err := s.authorizeManagedWorkspace(ctx, tx, actor, workspace.ID, category)
			if err == nil {
				visible = append(visible, workspace)
				break
			}
			if !errors.Is(err, ErrForbidden) {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return visible, nil
}

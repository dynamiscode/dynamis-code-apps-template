package identity

import "context"

func (s *Service) WorkspaceCreatorAttributionIncomplete(ctx context.Context, actor UserID) (bool, error) {
	if !s.IsInstanceAdmin(ctx, actor) {
		return false, ErrForbidden
	}
	var unknown bool
	err := s.queryRow(ctx, s.db, `SELECT EXISTS (SELECT 1 FROM workspaces w LEFT JOIN workspace_creator_attributions a ON a.workspace_id = w.id WHERE a.creator_user_id IS NULL AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id))`).Scan(&unknown)
	return unknown, err
}

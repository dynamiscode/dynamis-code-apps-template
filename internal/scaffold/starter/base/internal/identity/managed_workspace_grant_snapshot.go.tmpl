package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type managementAuthorityLink struct {
	Workspace WorkspaceID
	Parent    WorkspaceID
	Revision  int64
}

func (s *Service) managementAuthoritySnapshot(ctx context.Context, q rowQueryer, workspace WorkspaceID) (string, error) {
	var links []managementAuthorityLink
	seen := map[WorkspaceID]bool{}
	for {
		if seen[workspace] {
			return "", ErrForbidden
		}
		seen[workspace] = true
		link := managementAuthorityLink{Workspace: workspace}
		err := s.queryRow(ctx, q, `SELECT managing_workspace_id, grants_revision FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&link.Parent, &link.Revision)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return "", err
		}
		links = append(links, link)
		workspace = link.Parent
	}
	encoded, err := json.Marshal(links)
	return string(encoded), err
}

func (s *Service) managementRequestSnapshot(ctx context.Context, q rowQueryer, manager, target WorkspaceID, before, proposed ManagementGrants) (string, error) {
	authority, err := s.managementAuthoritySnapshot(ctx, q, manager)
	if err != nil {
		return "", err
	}
	allowed, err := s.managementDelegation(ctx, q, manager)
	if err != nil {
		return "", err
	}
	impact, descendants, err := s.managedGrantImpact(ctx, q, target, before, proposed, allowed)
	if err != nil {
		return "", err
	}
	return encodeManagementRequestSnapshot(authority, impact, descendants), nil
}

func encodeManagementRequestSnapshot(authority string, impact ManagementGrants, descendants string) string {
	return "v2\n" + authority + "\n" + encodeManagementGrants(impact) + "\n" + descendants
}

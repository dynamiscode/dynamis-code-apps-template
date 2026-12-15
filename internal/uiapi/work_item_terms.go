package uiapi

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *Handler) workItemLabels(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID) (engagement.Labels, error) {
	if h.home == nil {
		return engagement.Labels{}, nil
	}
	return h.home.Labels(ctx, principal, workspaceID)
}

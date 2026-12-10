package uiapi

import (
	"context"
	"errors"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listviews"
)

func (h *Handler) listViewColumnDefaults(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, list string) (map[string]bool, error) {
	switch list {
	case listviews.ListClients:
		columns := map[string]bool{"displayName": true, "id": false, "email": true, "phone": false, "notes": false, "createdAt": false, "updatedAt": false}
		if h.clientsList != nil {
			fields, err := h.clientsList.ListFields(ctx, actor, workspace, clients.ListFieldsInput{})
			if err != nil && !errors.Is(err, identity.ErrForbidden) {
				return nil, err
			}
			for _, field := range fields {
				columns[field.ID.String()] = false
			}
		}
		return columns, nil
	case listviews.ListFiles:
		return map[string]bool{"original_name": true, "id": false, "detected_mime": true, "size": false, "created_at": false}, nil
	case listviews.ListMembers:
		return map[string]bool{"id": false, "email": true, "role": true, "created_at": false}, nil
	case listviews.ListTransactions:
		return map[string]bool{"description": true, "date": true, "direction": true, "amount": true, "method": true, "category": true, "client": true, "note": true, "status": true}, nil
	default:
		return nil, listviews.ErrInvalidInput
	}
}

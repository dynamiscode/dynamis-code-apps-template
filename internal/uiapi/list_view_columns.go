package uiapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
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

func (h *Handler) setListViewColumns(w http.ResponseWriter, r *http.Request) {
	actor, workspace, list, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	var input struct {
		Visible map[string]bool `json:"visible"`
		Order   []string        `json:"order"`
	}
	if !decodeListViewBody(w, r, &input) {
		return
	}
	defaults, err := h.listViewColumnDefaults(r.Context(), actor, workspace, list)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	for key := range input.Visible {
		if _, ok := defaults[key]; !ok {
			h.listViewProblem(w, r, listviews.ErrInvalidInput)
			return
		}
	}
	if err := h.listViewPrefs.ApplyView(r.Context(), actor, workspace, list, input.Visible, input.Order, defaults); err != nil {
		if errors.Is(err, listprefs.ErrInvalidInput) {
			err = listviews.ErrInvalidInput
		}
		h.listViewProblem(w, r, err)
		return
	}
	h.listViewsContext(w, r, actor, workspace, list, http.StatusOK)
}

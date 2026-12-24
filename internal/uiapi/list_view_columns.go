package uiapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
)

func (h *Handler) listViewColumnDefaults(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, list string) (map[string]bool, error) {
	var fields listviews.ClientFieldLister
	if h.clientsList != nil {
		fields = h.clientsList
	}
	return h.listViews.ColumnDefaults(ctx, actor, workspace, list, fields)
}

func (h *Handler) setListViewColumns(w http.ResponseWriter, r *http.Request) {
	actor, workspace, list, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	var input struct {
		Visible map[string]bool `json:"visible"`
		Order   []string        `json:"order"`
		Reset   bool            `json:"reset"`
	}
	if !decodeListViewBody(w, r, &input) {
		return
	}
	if input.Reset {
		if err := h.listViewPrefs.Reset(r.Context(), actor, workspace, list); err != nil {
			if errors.Is(err, listprefs.ErrInvalidInput) {
				err = listviews.ErrInvalidInput
			}
			h.listViewProblem(w, r, err)
			return
		}
		h.listViewsContext(w, r, actor, workspace, list, http.StatusOK)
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

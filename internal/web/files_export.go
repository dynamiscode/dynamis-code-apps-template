package web

import (
	"net/http"
	"strconv"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) fileExportPage(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(w, r, workspace, "")
	if !ok {
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 {
			h.renderError(w, http.StatusBadRequest)
			return
		}
	}
	files, err := h.files.ListOwnerExportPage(r.Context(), principal, workspace, appfiles.ListInput{Limit: 50, Page: page, Sort: "created_at"})
	if err != nil {
		h.renderError(w, http.StatusForbidden)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{Title: "Export files", NavPage: "management", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, data, func(data viewmodel.PageData) templ.Component { return fileExportPage(data, files) })
}

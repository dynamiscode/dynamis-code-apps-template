package web

import (
	"errors"
	"net/http"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) fileVersions(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "files:read")
	if !ok {
		return
	}
	file, err := h.files.Get(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		if errors.Is(err, appfiles.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
			h.renderError(writer, http.StatusNotFound)
		} else {
			h.renderError(writer, http.StatusServiceUnavailable)
		}
		return
	}
	versions, err := h.files.Versions(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.renderError(writer, http.StatusServiceUnavailable)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusServiceUnavailable)
		return
	}
	var upload browserUploadView
	if principal.Permissions["files:create"] {
		upload, err = h.prepareBrowserUpload(request.Context(), principal, workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusServiceUnavailable)
			return
		}
	}
	page := viewmodel.PageData{Title: "File versions", NavPage: "files", NavSection: "workspace", CSRF: csrf, CurrentPath: h.filesPath(workspaceID), Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces}
	h.renderInvitationComponent(writer, request, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		return fileVersionsPage(page, file, versions, principal.Permissions["files:create"], upload)
	})
}

package web

import (
	"errors"
	"net/http"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) fileCopy(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	suffix := ""
	if len(request.URL.RawQuery) <= 4096 {
		if _, valid := parseFileListQuery(request.URL.Query(), h.cfg.DefaultPageSize); valid {
			if encoded := cloneClientQuery(request.URL.Query()).Encode(); encoded != "" {
				suffix = "?" + encoded
			}
		}
	}
	data := fileCopyPageData{Path: request.URL.Path + suffix, ReturnPath: h.filesPath(workspaceID) + suffix}
	var err error
	status := http.StatusOK
	if request.Method == http.MethodPost {
		if request.ParseForm() != nil || !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
			h.renderError(writer, http.StatusForbidden)
			return
		}
		data.OperationID = request.FormValue("operationId")
		copied, copyErr := h.files.Copy(request.Context(), principal, workspaceID, fileID, data.OperationID, auditContext(request))
		data.Name = copied.OriginalName
		switch {
		case errors.Is(copyErr, appfiles.ErrLimit):
			data.Error = "files.error_workspace_limit"
			data.Terminal = true
		case copyErr != nil:
			data.Error = "files.copy_unknown"
			data.Pending = true
			status = http.StatusServiceUnavailable
		case copied.Status == appfiles.Ready:
			data.ResultID = copied.ID.String()
			data.ResultPath = h.filesPath(workspaceID) + "/" + data.ResultID + "/content"
		case copied.Status == appfiles.Failed:
			data.Error = "files.copy_failed"
			data.Terminal = true
		default:
			data.Pending = true
		}
	} else {
		source, sourceErr := h.files.Get(request.Context(), principal, workspaceID, fileID)
		if sourceErr != nil {
			if errors.Is(sourceErr, appfiles.ErrNotFound) || errors.Is(sourceErr, identity.ErrForbidden) {
				h.renderError(writer, http.StatusNotFound)
			} else {
				h.renderError(writer, http.StatusServiceUnavailable)
			}
			return
		}
		data.Name = source.OriginalName
		data.OperationID, err = id.New()
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Copy file", NavPage: "files", NavSection: "workspace", CSRF: csrf, Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces}
	h.renderInvitationComponent(writer, request, status, page, func(page viewmodel.PageData) templ.Component {
		data.Page = page
		return fileCopyPage(data)
	})
}

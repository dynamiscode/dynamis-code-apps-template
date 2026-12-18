package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

// workspaceExportPermission is the legacy export gate: the same string the
// Go page check and the portability service's transactional recheck use.
const workspaceExportPermission = identity.Permission("exports:create")

type workspaceExportService interface {
	Export(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error)
}

type workspaceExportSettingsJSON struct {
	WorkspaceID   int64  `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	CanExport     bool   `json:"canExport"`
}

// workspaceExportAuthorize mirrors the legacy page gate: exports:create is
// required, and denial is 403 for a workspace member, 404 otherwise.
func (h *Handler) workspaceExportAuthorize(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, workspaceExportPermission)
	if err == nil {
		return principal, true
	}
	status, code := http.StatusNotFound, "export-not-found"
	if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
		status, code = http.StatusForbidden, "workspace-export-denied"
	}
	writeProblem(w, status, code, "The requested workspace export is not available.", requestID(r))
	return identity.Principal{}, false
}

func (h *Handler) workspaceExportIsMember(r *http.Request, userID identity.UserID, workspaceID identity.WorkspaceID) bool {
	workspaces, err := h.identity.ListWorkspaces(r.Context(), userID)
	if err != nil {
		return false
	}
	for _, workspace := range workspaces {
		if workspace.ID == workspaceID {
			return true
		}
	}
	return false
}

func parseWorkspaceExportID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

// workspaceExportSettings serves the export page facts. The legacy page
// renders no persisted settings: it names the workspace and offers the
// download, so the read carries only identity plus the permission fact.
func (h *Handler) workspaceExportSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseWorkspaceExportID(w, r)
	if !ok {
		return
	}
	if _, ok := h.workspaceExportAuthorize(w, r, session, workspaceID); !ok {
		return
	}
	name := ""
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "workspace-export-failed", "Unable to load workspace export settings.", requestID(r))
		return
	}
	for _, workspace := range workspaces {
		if workspace.ID == workspaceID {
			name = workspace.Name
		}
	}
	writeJSON(w, http.StatusOK, workspaceExportSettingsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: name, CanExport: true,
	})
}

// workspaceExportDownload streams the workspace JSON through the existing
// portability service, mirroring the legacy download exactly: same gate,
// same headers, and the same denial mapping when the exporter refuses
// (403 when workspace:read still allows, 404 otherwise). The service
// rechecks exports:create transactionally before building the export.
func (h *Handler) workspaceExportDownload(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseWorkspaceExportID(w, r)
	if !ok {
		return
	}
	principal, ok := h.workspaceExportAuthorize(w, r, session, workspaceID)
	if !ok {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	encoded, err := h.workspaceExport.Export(r.Context(), principal, workspaceID, audit)
	if err != nil {
		status, code := http.StatusInternalServerError, "workspace-export-failed"
		if errors.Is(err, portability.ErrLimit) {
			status, code = http.StatusConflict, "export-limit"
		} else if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrInvalidToken) {
			status, code = http.StatusNotFound, "export-not-found"
			if plan, readErr := h.identity.PlanResourceAccess(r.Context(), principal, workspaceID, identity.WorkspaceRead); readErr == nil && plan.Allows(identity.ResourceAttributes{}) {
				status, code = http.StatusForbidden, "workspace-export-denied"
			}
		}
		writeProblem(w, status, code, "The workspace export could not be completed.", requestID(r))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="workspace-export.json"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encoded)
}

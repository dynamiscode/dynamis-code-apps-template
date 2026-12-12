package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// fileCopyService is the slice of the files service the copy page needs.
// The concrete files.Service satisfies it; tests substitute a fake.
type fileCopyService interface {
	Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID appfiles.FileID) (appfiles.File, error)
	Copy(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, sourceID appfiles.FileID, operationID string, audit identity.AuditContext) (appfiles.File, error)
	Versions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID appfiles.FileID) ([]appfiles.FileVersion, error)
	UploadBrowser(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, originalName string, source io.Reader, operationID string, versionOf appfiles.FileID, audit identity.AuditContext) (appfiles.File, error)
	BrowserUnacknowledged(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (appfiles.FileID, appfiles.UploadStatus, error)
	Open(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID appfiles.FileID) (appfiles.File, io.ReadCloser, error)
	CancelUpload(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID appfiles.FileID) error
	AcknowledgeBrowserOperation(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID appfiles.FileID) error
	ListOwnerExportPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input appfiles.ListInput) (appfiles.Page, error)
	OpenOwnerExport(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fileID appfiles.FileID) (appfiles.File, io.ReadCloser, error)
	ListPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input appfiles.ListInput) (appfiles.Page, error)
}

type fileCopyContextJSON struct {
	WorkspaceID int64  `json:"workspaceId"`
	FileID      string `json:"fileId"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	OperationID string `json:"operationId"`
}

type fileCopyRequestJSON struct {
	OperationID string `json:"operationId"`
}

type fileCopyResultJSON struct {
	Status      string `json:"status"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	OperationID string `json:"operationId,omitempty"`
}

// fileCopyActor mirrors the legacy page gate: a session authorized for
// files:create in the workspace. A malformed file id conceals as not-found,
// exactly like the legacy page, after authorization.
func (h *Handler) fileCopyActor(w http.ResponseWriter, r *http.Request) (identity.Session, identity.Principal, identity.WorkspaceID, appfiles.FileID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, 0, 0, false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, 0, false
	}
	workspaceID := identity.WorkspaceID(parsedWorkspace)
	actor, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.Permission("files:create"))
	if err != nil {
		writeProblem(w, http.StatusForbidden, "file-copy-denied", "This workspace is not available with your current permissions.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, 0, false
	}
	fileID := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
	if fileID == 0 {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, 0, false
	}
	return session, actor, workspaceID, fileID, true
}

func (h *Handler) fileCopyContext(w http.ResponseWriter, r *http.Request) {
	_, actor, workspaceID, fileID, ok := h.fileCopyActor(w, r)
	if !ok {
		return
	}
	source, err := h.files.Get(r.Context(), actor, workspaceID, fileID)
	if err != nil {
		writeFileCopyProblem(w, r, err)
		return
	}
	operationID, err := id.New()
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "file-copy-failed", "The file copy could not be prepared.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, fileCopyContextJSON{
		WorkspaceID: int64(workspaceID), FileID: fileID.String(),
		Name: source.OriginalName, Size: source.Size, OperationID: operationID,
	})
}

func (h *Handler) fileCopy(w http.ResponseWriter, r *http.Request) {
	session, actor, workspaceID, fileID, ok := h.fileCopyActor(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input fileCopyRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-operation", "The copy operation is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	copied, err := h.files.Copy(r.Context(), actor, workspaceID, fileID, input.OperationID, audit)
	if err != nil {
		writeFileCopyProblem(w, r, err)
		return
	}
	switch copied.Status {
	case appfiles.Ready:
		writeJSON(w, http.StatusOK, fileCopyResultJSON{Status: "ready", ID: copied.ID.String(), Name: copied.OriginalName})
	case appfiles.Failed:
		writeProblem(w, http.StatusConflict, "copy-failed", "The copy did not complete.", requestID(r))
	default:
		writeJSON(w, http.StatusOK, fileCopyResultJSON{
			Status: "pending", ID: copied.ID.String(), Name: copied.OriginalName, OperationID: input.OperationID,
		})
	}
}

func writeFileCopyProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, appfiles.ErrLimit):
		writeProblem(w, http.StatusConflict, "workspace-limit", "The file storage limit was reached.", requestID(r))
	case errors.Is(err, appfiles.ErrOperationConflict):
		writeProblem(w, http.StatusConflict, "operation-conflict", "This operation belongs to a different copy request.", requestID(r))
	case errors.Is(err, appfiles.ErrInvalidInput):
		writeProblem(w, http.StatusBadRequest, "invalid-operation", "The copy operation is invalid.", requestID(r))
	case errors.Is(err, appfiles.ErrNotFound), errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusServiceUnavailable, "copy-unknown", "The copy outcome is unknown.", requestID(r))
	}
}

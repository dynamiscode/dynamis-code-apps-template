package uiapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type fileVersionJSON struct {
	ID            string `json:"id"`
	VersionNumber int64  `json:"versionNumber"`
	OriginalName  string `json:"originalName"`
	Size          int64  `json:"size"`
}

type fileVersionRecoveryJSON struct {
	FileID         string `json:"fileId"`
	State          string `json:"state"`
	CleanupPending bool   `json:"cleanupPending"`
}

type fileVersionsContextJSON struct {
	WorkspaceID int64                    `json:"workspaceId"`
	FileID      string                   `json:"fileId"`
	Name        string                   `json:"name"`
	Size        int64                    `json:"size"`
	CanUpload   bool                     `json:"canUpload"`
	OperationID string                   `json:"operationId,omitempty"`
	Recovery    *fileVersionRecoveryJSON `json:"recovery"`
	Versions    []fileVersionJSON        `json:"versions"`
}

type fileVersionUploadResultJSON struct {
	Status string `json:"status"`
	ID     string `json:"id"`
	Name   string `json:"name"`
}

// fileVersionsActor mirrors the legacy gates: reads need files:read,
// uploads need files:create. A malformed file id conceals as not-found
// after authorization, exactly like the legacy page.
func (h *Handler) fileVersionsActor(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Session, identity.Principal, identity.WorkspaceID, appfiles.FileID, bool) {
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
	actor, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "file-versions-denied", "This workspace is not available with your current permissions.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, 0, false
	}
	fileID := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
	if fileID == 0 {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, 0, false
	}
	return session, actor, workspaceID, fileID, true
}

func (h *Handler) fileVersionsContext(w http.ResponseWriter, r *http.Request) {
	_, actor, workspaceID, fileID, ok := h.fileVersionsActor(w, r, identity.Permission("files:read"))
	if !ok {
		return
	}
	file, err := h.files.Get(r.Context(), actor, workspaceID, fileID)
	if err != nil {
		writeFileVersionsProblem(w, r, err)
		return
	}
	versions, err := h.files.Versions(r.Context(), actor, workspaceID, fileID)
	if err != nil {
		writeFileVersionsProblem(w, r, err)
		return
	}
	result := fileVersionsContextJSON{
		WorkspaceID: int64(workspaceID), FileID: fileID.String(), Name: file.OriginalName, Size: file.Size,
		CanUpload: actor.Permissions["files:create"], Versions: make([]fileVersionJSON, 0, len(versions)),
	}
	for _, version := range versions {
		result.Versions = append(result.Versions, fileVersionJSON{
			ID: version.ID.String(), VersionNumber: version.VersionNumber,
			OriginalName: version.OriginalName, Size: version.Size,
		})
	}
	if result.CanUpload {
		recoveryID, status, err := h.files.BrowserUnacknowledged(r.Context(), actor, workspaceID)
		if err != nil {
			writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
			return
		}
		result.OperationID, err = id.New()
		if err != nil {
			writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
			return
		}
		if recoveryID != 0 {
			result.Recovery = &fileVersionRecoveryJSON{
				FileID: recoveryID.String(), State: status.State, CleanupPending: status.CleanupPending,
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

// fileVersionUpload streams a multipart form (operationId + file parts)
// into a new retained version, extending the legacy filesUpload state
// machine behind session + CSRF headers instead of a form csrf part.
func (h *Handler) fileVersionUpload(w http.ResponseWriter, r *http.Request) {
	session, actor, workspaceID, fileID, ok := h.fileVersionsActor(w, r, identity.Permission("files:create"))
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
		return
	}
	if r.Header.Get("X-UI-Native-Form") == "1" {
		part, err := reader.NextPart()
		if err != nil || part.FormName() != "csrf" {
			writeProblem(w, http.StatusForbidden, "csrf-invalid", "The CSRF token is invalid.", requestID(r))
			return
		}
		token, err := io.ReadAll(io.LimitReader(part, 4097))
		_ = part.Close()
		if err != nil || len(token) > 4096 || !h.identity.VerifyCSRF(r.Context(), session.ID, string(token)) {
			writeProblem(w, http.StatusForbidden, "csrf-invalid", "The CSRF token is invalid.", requestID(r))
			return
		}
	}
	operationID := ""
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
			return
		}
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
			return
		}
		switch part.FormName() {
		case "operationId":
			token, err := io.ReadAll(io.LimitReader(part, 129))
			_ = part.Close()
			if err != nil || len(token) < 1 || len(token) > 128 {
				writeProblem(w, http.StatusUnprocessableEntity, "file-invalid", "The selected file is invalid.", requestID(r))
				return
			}
			operationID = string(token)
		case "file":
			if part.FileName() == "" {
				_ = part.Close()
				writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
				return
			}
			if operationID == "" {
				operationID, err = id.New()
				if err != nil {
					writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
					return
				}
			}
			audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
			file, err := h.files.UploadBrowser(r.Context(), actor, workspaceID, part.FileName(), part, operationID, fileID, audit)
			_ = part.Close()
			if err == nil && file.Status != appfiles.Ready {
				err = appfiles.ErrNotReady
			}
			if err != nil {
				writeFileUploadProblem(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, fileVersionUploadResultJSON{
				Status: "ready", ID: file.ID.String(), Name: file.OriginalName,
			})
			return
		default:
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
		}
	}
}

// fileVersionDownload streams one retained version's content. Membership
// in the parent file's version lineage is checked first; anything else
// conceals as not-found, like the legacy content route.
func (h *Handler) fileVersionDownload(w http.ResponseWriter, r *http.Request) {
	_, actor, workspaceID, fileID, ok := h.fileVersionsActor(w, r, identity.Permission("files:read"))
	if !ok {
		return
	}
	versionID := appfiles.ParseFileIDOrZero(r.PathValue("versionFileId"))
	if versionID == 0 {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return
	}
	versions, err := h.files.Versions(r.Context(), actor, workspaceID, fileID)
	if err != nil {
		writeFileVersionsProblem(w, r, err)
		return
	}
	member := false
	for _, version := range versions {
		if version.ID == versionID {
			member = true
			break
		}
	}
	if !member {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return
	}
	file, reader, err := h.files.Open(r.Context(), actor, workspaceID, versionID)
	if err != nil {
		writeFileVersionsProblem(w, r, err)
		return
	}
	defer reader.Close()
	mimeType := "application/octet-stream"
	if file.DetectedMIME != nil {
		mimeType = *file.DetectedMIME
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.OriginalName}))
	w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

func writeFileVersionsProblem(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, appfiles.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return
	}
	writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
}

// writeFileUploadProblem mirrors the legacy filesUpload error mapping.
func writeFileUploadProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, appfiles.ErrObjectLimit):
		writeProblem(w, http.StatusRequestEntityTooLarge, "file-oversize", "The file exceeds the per-file size limit.", requestID(r))
	case errors.Is(err, appfiles.ErrLimit):
		writeProblem(w, http.StatusConflict, "file-workspace-limit", "The file storage limit was reached.", requestID(r))
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeProblem(w, http.StatusConflict, "file-accounting", "Storage accounting is unavailable.", requestID(r))
	case errors.Is(err, appfiles.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "file-invalid", "The selected file is invalid.", requestID(r))
	case errors.Is(err, appfiles.ErrNotReady), errors.Is(err, appfiles.ErrOperationConflict):
		writeProblem(w, http.StatusConflict, "file-pending", "We cannot confirm this retry. Check the previous upload before starting a new upload.", requestID(r))
	case errors.Is(err, appfiles.ErrNotFound), errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown. Check your files before retrying.", requestID(r))
	}
}

// fileVersionCancelUpload cancels the session user's unfinished browser
// upload, mirroring the legacy recovery cancel action.
func (h *Handler) fileVersionCancelUpload(w http.ResponseWriter, r *http.Request) {
	h.fileVersionRecoveryAction(w, r, false)
}

// fileVersionAcknowledgeUpload records that the creator saw the terminal
// outcome of an earlier browser upload.
func (h *Handler) fileVersionAcknowledgeUpload(w http.ResponseWriter, r *http.Request) {
	h.fileVersionRecoveryAction(w, r, true)
}

func (h *Handler) fileVersionRecoveryAction(w http.ResponseWriter, r *http.Request, acknowledge bool) {
	session, actor, workspaceID, fileID, ok := h.fileVersionsActor(w, r, identity.Permission("files:create"))
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var err error
	if acknowledge {
		err = h.files.AcknowledgeBrowserOperation(r.Context(), actor, workspaceID, fileID)
	} else {
		err = h.files.CancelUpload(r.Context(), actor, workspaceID, fileID)
	}
	if err != nil {
		if errors.Is(err, appfiles.ErrNotReady) || errors.Is(err, appfiles.ErrInvalidTransition) {
			writeProblem(w, http.StatusConflict, "file-pending", "We cannot confirm this retry. Check the previous upload before starting a new upload.", requestID(r))
			return
		}
		writeFileUploadProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

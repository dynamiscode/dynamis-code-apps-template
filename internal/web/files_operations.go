package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type browserUploadView struct {
	OperationID string
	FileID      appfiles.FileID
	Status      appfiles.UploadStatus
}

func (h *Handler) prepareBrowserUpload(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID) (browserUploadView, error) {
	var view browserUploadView
	var err error
	view.FileID, view.Status, err = h.files.BrowserUnacknowledged(ctx, principal, workspaceID)
	if err != nil {
		return view, err
	}
	view.OperationID, err = id.New()
	return view, err
}

func (h *Handler) browserFileFormAction(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	principal, session, _, ok := h.workspaceSession(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	if request.ParseForm() != nil || !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	var err error
	if request.PathValue("action") == "cancel" {
		err = h.files.CancelUpload(request.Context(), principal, workspaceID, fileID)
	} else if request.PathValue("action") == "acknowledge" {
		err = h.files.AcknowledgeBrowserOperation(request.Context(), principal, workspaceID, fileID)
	} else {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	if err != nil && !errors.Is(err, appfiles.ErrNotReady) && !errors.Is(err, appfiles.ErrInvalidTransition) {
		h.renderError(writer, http.StatusServiceUnavailable)
		return
	}
	h.redirect(writer, request, h.filesPath(workspaceID))
}
func (h *Handler) browserFileOperation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, _, ok := h.workspaceSession(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	if request.Method != http.MethodGet && !h.identity.VerifyCSRF(request.Context(), session.ID, request.Header.Get("X-CSRF-Token")) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if request.Method == http.MethodGet && request.PathValue("fileId") == "" {
		id, status, err := h.files.BrowserUnacknowledged(request.Context(), principal, workspaceID)
		if err != nil {
			h.browserFileOperationError(writer, err)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		if id == 0 {
			_ = json.NewEncoder(writer).Encode(map[string]any{"id": nil})
		} else {
			_ = json.NewEncoder(writer).Encode(struct {
				ID appfiles.FileID `json:"id"`
				appfiles.UploadStatus
			}{id, status})
		}
		return
	}
	if request.Method == http.MethodPost && request.PathValue("fileId") != "" {
		if err := h.files.AcknowledgeBrowserOperation(request.Context(), principal, workspaceID, fileID); err != nil {
			h.browserFileOperationError(writer, err)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]bool{"acknowledged": true})
		return
	}
	if request.Method == http.MethodPost {
		var input struct {
			OriginalName string `json:"originalName"`
			Size         int64  `json:"size"`
			ContentType  string `json:"contentType"`
			OperationID  string `json:"operationId"`
			VersionOf    string `json:"versionOf"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 8192))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil || input.OperationID == "" {
			h.browserFileOperationError(writer, appfiles.ErrInvalidInput)
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			h.browserFileOperationError(writer, appfiles.ErrInvalidInput)
			return
		}
		fileInput := appfiles.InitiateInput{OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID, RecoverInBrowser: true}
		var file appfiles.File
		var err error
		if input.VersionOf == "" {
			file, err = h.files.Initiate(request.Context(), principal, workspaceID, fileInput, auditContext(request))
		} else {
			file, err = h.files.InitiateVersion(request.Context(), principal, workspaceID, appfiles.ParseFileIDOrZero(input.VersionOf), fileInput, auditContext(request))
		}
		if err != nil {
			h.browserFileOperationError(writer, err)
			return
		}
		fileID = file.ID
	} else if fileID == 0 {
		h.browserFileOperationError(writer, appfiles.ErrInvalidInput)
		return
	} else if request.Method == http.MethodDelete {
		if err := h.files.CancelUpload(request.Context(), principal, workspaceID, fileID); err != nil {
			h.browserFileOperationError(writer, err)
			return
		}
	} else if request.Method == http.MethodPut {
		if h.cfg.FileMaxBodyBytes > 0 {
			request.Body = http.MaxBytesReader(writer, request.Body, h.cfg.FileMaxBodyBytes)
		}
		file, err := h.files.PutContent(request.Context(), principal, workspaceID, fileID, request.Body, auditContext(request))
		if err == nil && file.Status == appfiles.Pending && h.files.RequiresCompletion() {
			_, err = h.files.Complete(request.Context(), principal, workspaceID, fileID, auditContext(request))
		}
		if err != nil {
			h.browserFileOperationError(writer, err)
			return
		}
	}
	status, err := h.files.UploadStatus(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.browserFileOperationError(writer, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(struct {
		ID appfiles.FileID `json:"id"`
		appfiles.UploadStatus
	}{fileID, status})
}

func (h *Handler) browserFileOperationError(writer http.ResponseWriter, err error) {
	status, code := http.StatusServiceUnavailable, "unknown"
	switch {
	case errors.Is(err, appfiles.ErrLimit):
		status, code = http.StatusConflict, "limit"
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		status, code = http.StatusConflict, "accounting"
	case errors.Is(err, appfiles.ErrObjectLimit):
		status, code = http.StatusRequestEntityTooLarge, "oversize"
	case errors.Is(err, appfiles.ErrInvalidInput):
		status, code = http.StatusBadRequest, "invalid"
	case errors.Is(err, appfiles.ErrOperationConflict):
		status, code = http.StatusConflict, "conflict"
	case errors.Is(err, appfiles.ErrNotFound), errors.Is(err, identity.ErrForbidden):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, appfiles.ErrNotReady), errors.Is(err, appfiles.ErrInvalidTransition):
		status, code = http.StatusConflict, "pending"
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]string{"error": code})
}

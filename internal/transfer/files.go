package transfer

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type Files interface {
	UploadBrowser(context.Context, identity.Principal, identity.WorkspaceID, string, io.Reader, string, appfiles.FileID, identity.AuditContext) (appfiles.File, error)
	Open(context.Context, identity.Principal, identity.WorkspaceID, appfiles.FileID) (appfiles.File, io.ReadCloser, error)
	OpenOwnerExport(context.Context, identity.Principal, identity.WorkspaceID, appfiles.FileID) (appfiles.File, io.ReadCloser, error)
}

func (h *Handler) Upload(service Files, maxBodyBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
		principal, session, ok := h.workspaceSession(w, r, workspaceID, "files:create")
		if !ok {
			return
		}
		if maxBodyBytes > 0 {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes+(1<<20))
		}
		reader, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "files.error_choose", http.StatusUnprocessableEntity)
			return
		}
		csrfPart, err := reader.NextPart()
		if err != nil || csrfPart.FormName() != "csrf" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		token, err := io.ReadAll(io.LimitReader(csrfPart, 4097))
		if err != nil || len(token) > 4096 || !h.identity.VerifyCSRF(r.Context(), session.ID, string(token)) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		upload, err := reader.NextPart()
		if err != nil {
			http.Error(w, "files.error_choose", http.StatusUnprocessableEntity)
			return
		}
		var operationID string
		if upload.FormName() == "operationId" {
			token, readErr := io.ReadAll(io.LimitReader(upload, 129))
			if readErr != nil || len(token) < 1 || len(token) > 128 {
				http.Error(w, "files.error_invalid", http.StatusUnprocessableEntity)
				return
			}
			operationID = string(token)
			upload, err = reader.NextPart()
		} else {
			operationID, err = id.New()
			if err != nil {
				http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		if err != nil || upload.FormName() != "file" || upload.FileName() == "" {
			http.Error(w, "files.error_choose", http.StatusUnprocessableEntity)
			return
		}
		versionOf := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
		file, err := service.UploadBrowser(r.Context(), principal, workspaceID, upload.FileName(), upload, operationID, versionOf, auditContext(r))
		if err == nil && file.Status != appfiles.Ready {
			err = appfiles.ErrNotReady
		}
		if err != nil {
			errorKey := "files.error_upload"
			var maxBytesErr *http.MaxBytesError
			switch {
			case errors.As(err, &maxBytesErr), errors.Is(err, appfiles.ErrObjectLimit):
				errorKey = "files.error_oversize"
			case errors.Is(err, appfiles.ErrLimit):
				errorKey = "files.error_workspace_limit"
			case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
				errorKey = "files.error_accounting"
			case errors.Is(err, appfiles.ErrInvalidInput):
				errorKey = "files.error_invalid"
			case errors.Is(err, appfiles.ErrNotReady), errors.Is(err, appfiles.ErrOperationConflict):
				errorKey = "files.error_pending"
			}
			status := http.StatusUnprocessableEntity
			if errorKey == "files.error_upload" {
				status = http.StatusServiceUnavailable
			}
			http.Error(w, errorKey, status)
			return
		}
		target := "/workspaces/" + workspaceID.String() + "/files"
		if _, err := h.identity.AuthorizePrincipal(r.Context(), principal, workspaceID, "files:read"); err != nil {
			target += "?uploaded=1"
		}
		redirect(w, r, target)
	}
}

func (h *Handler) Download(service Files) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
		fileID := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
		export := r.URL.Query().Get("export") == "1"
		if len(r.URL.Query()) != 0 && (!export || len(r.URL.Query()) != 1) {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		permission := identity.Permission("files:read")
		if export {
			permission = ""
		}
		principal, _, ok := h.workspaceSession(w, r, workspaceID, permission)
		if !ok {
			return
		}
		var file appfiles.File
		var reader io.ReadCloser
		var err error
		if export {
			file, reader, err = service.OpenOwnerExport(r.Context(), principal, workspaceID, fileID)
		} else {
			file, reader, err = service.Open(r.Context(), principal, workspaceID, fileID)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer reader.Close()
		contentType := "application/octet-stream"
		if file.DetectedMIME != nil {
			contentType = *file.DetectedMIME
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.OriginalName}))
		w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, reader)
	}
}

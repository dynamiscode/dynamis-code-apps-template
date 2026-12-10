package uiapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *Handler) filesExportActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.WorkspaceID, bool) {
	if _, ok := h.accountSession(w, r); !ok {
		return identity.Principal{}, 0, false
	}
	workspace, ok := parseWorkspaceExportID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	secret, _ := sessionSecret(r)
	actor, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspace, "")
	if err != nil {
		writeProblem(w, http.StatusNotFound, "files-export-not-found", "The requested file export is not available.", requestID(r))
		return identity.Principal{}, 0, false
	}
	return actor, workspace, true
}

func (h *Handler) filesExportPage(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.filesExportActor(w, r)
	if !ok {
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 1000000 {
			writeProblem(w, http.StatusBadRequest, "invalid-page", "The page is invalid.", requestID(r))
			return
		}
	}
	result, err := h.files.ListOwnerExportPage(r.Context(), actor, workspace, appfiles.ListInput{Limit: 50, Page: page, Sort: "created_at"})
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "files-export-denied", "The requested file export is not available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusServiceUnavailable, "files-export-unavailable", "The file export is unavailable.", requestID(r))
		return
	}
	files := make([]fileVersionJSON, 0, len(result.Files))
	for _, file := range result.Files {
		files = append(files, fileVersionJSON{ID: file.ID.String(), VersionNumber: file.VersionNumber, OriginalName: file.OriginalName, Size: file.Size})
	}
	writeJSON(w, http.StatusOK, struct {
		Files []fileVersionJSON `json:"files"`
		Page  int               `json:"page"`
		Total int               `json:"total"`
	}{files, result.Page, result.Total})
}

func (h *Handler) filesExportDownload(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.filesExportActor(w, r)
	if !ok {
		return
	}
	fileID := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
	file, reader, err := h.files.OpenOwnerExport(r.Context(), actor, workspace, fileID)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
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

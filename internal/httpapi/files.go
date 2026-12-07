package httpapi

import (
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type fileResponse struct {
	appfiles.File
	UploadURL     string            `json:"uploadUrl,omitempty"`
	UploadHeaders map[string]string `json:"uploadHeaders,omitempty"`
	CompleteURL   string            `json:"completeUrl,omitempty"`
	StatusURL     string            `json:"statusUrl,omitempty"`
	DownloadURL   string            `json:"downloadUrl,omitempty"`
}

func (h *handler) listFiles(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if h.files == nil || !onlyQuery(request, "limit", "export", "page") || (request.URL.Query().Has("export") && request.URL.Query().Get("export") != "1") {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	permission := identity.Permission("files:read")
	if request.URL.Query().Get("export") == "1" {
		permission = ""
	} else if request.URL.Query().Has("page") {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	limit := h.cfg.DefaultPageSize
	if raw := request.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > h.cfg.MaxPageSize {
			h.invalidRequest(writer, request, "The file page limit is invalid.")
			return
		}
		limit = value
	}
	if request.URL.Query().Get("export") == "1" {
		page := 1
		if raw := request.URL.Query().Get("page"); raw != "" {
			var err error
			page, err = strconv.Atoi(raw)
			if err != nil || page < 1 {
				h.invalidRequest(writer, request, "The file page is invalid.")
				return
			}
		}
		result, err := h.files.ListOwnerExportPage(request.Context(), principal, workspaceID, appfiles.ListInput{Limit: limit, Page: page, Sort: "created_at"})
		if err != nil {
			h.fileProblem(writer, request, err)
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"files": result.Files, "total": result.Total, "page": result.Page})
		return
	}
	result, err := h.files.List(request.Context(), principal, workspaceID, limit)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"files": result})
}

func (h *handler) createFile(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if h.files == nil || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil {
		h.invalidRequest(writer, request, "The file content type is invalid.")
		return
	}
	var file appfiles.File
	switch mediaType {
	case "multipart/form-data":
		keys := request.Header.Values("Idempotency-Key")
		if len(keys) != 1 || len(keys[0]) > 128 || strings.TrimSpace(keys[0]) == "" {
			h.invalidRequest(writer, request, "A single nonblank Idempotency-Key of at most 128 bytes is required for multipart uploads.")
			return
		}
		digests := request.Header.Values("File-SHA256")
		if len(digests) != 1 || len(digests[0]) != 64 {
			h.invalidRequest(writer, request, "A single 64-character hexadecimal File-SHA256 header is required for multipart uploads.")
			return
		}
		rawDigest, digestErr := hex.DecodeString(digests[0])
		if digestErr != nil {
			h.invalidRequest(writer, request, "A single 64-character hexadecimal File-SHA256 header is required for multipart uploads.")
			return
		}
		var declared [32]byte
		copy(declared[:], rawDigest)
		reader, parseErr := request.MultipartReader()
		if parseErr != nil {
			h.fileProblem(writer, request, appfiles.ErrInvalidInput)
			return
		}
		part, parseErr := reader.NextPart()
		if parseErr != nil || part.FormName() != "file" || part.FileName() == "" {
			h.fileProblem(writer, request, appfiles.ErrInvalidInput)
			return
		}
		file, err = h.files.UploadIdentified(request.Context(), principal, workspaceID, part.FileName(), part, keys[0], declared, h.auditContext(request))
		if err == nil && file.Status != appfiles.Ready {
			err = appfiles.ErrNotReady
		}
	case "application/json":
		var input struct {
			OriginalName string `json:"originalName"`
			Size         int64  `json:"size"`
			ContentType  string `json:"contentType"`
			OperationID  string `json:"operationId"`
		}
		if err := decodeJSON(request, &input); err != nil {
			h.badJSON(writer, request, err)
			return
		}
		file, err = h.files.Initiate(request.Context(), principal, workspaceID, appfiles.InitiateInput{
			OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
		}, h.auditContext(request))
		if err == nil {
			writer.Header().Set("Location", "/api/v1/workspaces/"+workspaceID.String()+"/files/"+file.ID.String())
			writer.Header().Set("Cache-Control", "private, no-store")
			response := h.fileUploadResponse(file)
			if _, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
				body := map[string]any{"id": file.ID, "statusUrl": response.StatusURL}
				if response.UploadURL != "" {
					body["uploadUrl"] = response.UploadURL
				}
				if response.CompleteURL != "" {
					body["completeUrl"] = response.CompleteURL
				}
				writeJSON(writer, http.StatusCreated, body)
			} else {
				writeJSON(writer, http.StatusCreated, response)
			}
			return
		}
	default:
		h.invalidRequest(writer, request, "The file content type is unsupported.")
		return
	}
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	if _, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	response := h.fileDownloadResponse(file)
	writer.Header().Set("Location", "/api/v1/workspaces/"+workspaceID.String()+"/files/"+file.ID.String())
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusCreated, response)
}

func (h *handler) initiateFileUpload(writer http.ResponseWriter, request *http.Request) {
	h.createFile(writer, request)
}

func (h *handler) uploadFileContent(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	file, err := h.files.PutContent(request.Context(), principal, workspaceID, fileID, request.Body, h.auditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	if _, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(writer, http.StatusOK, fileResponse{File: file})
}

func (h *handler) getFileUploadStatus(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	status, err := h.files.UploadStatus(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, status)
}

func (h *handler) cancelFileUpload(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	if err := h.files.CancelUpload(request.Context(), principal, workspaceID, fileID); err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusAccepted)
}

func (h *handler) copyFile(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	var input struct {
		OperationID string `json:"operationId"`
	}
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, err)
		return
	}
	file, err := h.files.Copy(request.Context(), principal, workspaceID, fileID, input.OperationID, h.auditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	status := http.StatusCreated
	if file.Status == appfiles.Pending {
		status = http.StatusAccepted
	} else if file.Status == appfiles.Failed {
		status = http.StatusOK
	}
	writeJSON(writer, status, h.fileUploadResponse(file))
}

func (h *handler) listFileVersions(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:read")
	if !ok {
		return
	}
	versions, err := h.files.Versions(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, map[string]any{"versions": versions})
}

func (h *handler) initiateFileVersion(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	var input struct {
		OriginalName string `json:"originalName"`
		Size         int64  `json:"size"`
		ContentType  string `json:"contentType"`
		OperationID  string `json:"operationId"`
	}
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, err)
		return
	}
	file, err := h.files.InitiateVersion(request.Context(), principal, workspaceID, fileID, appfiles.InitiateInput{
		OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
	}, h.auditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusCreated, h.fileUploadResponse(file))
}

func (h *handler) completeFileUpload(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	file, err := h.files.Complete(request.Context(), principal, workspaceID, fileID, h.auditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	if _, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(writer, http.StatusOK, fileResponse{File: file})
}

func (h *handler) getFile(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "files:read")
	if !ok {
		return
	}
	file, err := h.files.Get(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	response := h.fileDownloadResponse(file)
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, response)
}

func (h *handler) getFileContent(writer http.ResponseWriter, request *http.Request) {
	h.fileContent(writer, request)
}

func (h *handler) fileContent(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.files == nil || !onlyQuery(request, "export") || (request.URL.Query().Has("export") && request.URL.Query().Get("export") != "1") {
		h.invalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	permission := identity.Permission("files:read")
	if request.URL.Query().Get("export") == "1" {
		permission = ""
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	var file appfiles.File
	var reader io.ReadCloser
	var err error
	if request.URL.Query().Get("export") == "1" {
		file, reader, err = h.files.OpenOwnerExport(request.Context(), principal, workspaceID, fileID)
	} else {
		file, reader, err = h.files.Open(request.Context(), principal, workspaceID, fileID)
	}
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	defer reader.Close()
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("Content-Type", contentType(file))
	writer.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.OriginalName}))
	writer.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
	writer.WriteHeader(http.StatusOK)
	_, _ = io.Copy(writer, reader)
}

// fileUploadResponse points every initiated upload at the application's content
// route. Stores that require completion also get the complete route.
func (h *handler) fileUploadResponse(file appfiles.File) fileResponse {
	base := "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String()
	response := fileResponse{File: file, StatusURL: base + "/upload"}
	if file.Status == appfiles.Ready {
		response.DownloadURL = base + "/content"
	}
	if file.Status == appfiles.Pending {
		response.UploadURL = base + "/content"
	}
	if file.Status == appfiles.Pending && h.files.RequiresCompletion() {
		response.CompleteURL = base + "/complete"
	}
	return response
}

func (h *handler) fileDownloadResponse(file appfiles.File) fileResponse {
	return fileResponse{File: file, DownloadURL: "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String() + "/content"}
}

func contentType(file appfiles.File) string {
	if file.DetectedMIME == nil {
		return "application/octet-stream"
	}
	return *file.DetectedMIME
}

func (h *handler) fileProblem(writer http.ResponseWriter, request *http.Request, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeProblem(writer, request, http.StatusRequestEntityTooLarge, "body-too-large", "The file request body exceeds the configured limit.")
		return
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, appfiles.ErrNotFound):
		notFoundProblem(writer, request)
	case errors.Is(err, appfiles.ErrInvalidInput):
		h.invalidRequest(writer, request, "The file input is invalid.")
	case errors.Is(err, appfiles.ErrObjectLimit):
		writeProblem(writer, request, http.StatusRequestEntityTooLarge, "file-too-large", "The file exceeds the configured per-file limit.")
	case errors.Is(err, appfiles.ErrLimit):
		writeProblem(writer, request, http.StatusConflict, "storage-limit", "The workspace file storage limit was reached.")
	case errors.Is(err, appfiles.ErrOperationConflict):
		writeProblem(writer, request, http.StatusConflict, "operation-conflict", "The operation identity does not match this request.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) && errors.Is(err, appfiles.ErrNotSupported):
		writeProblem(writer, request, http.StatusServiceUnavailable, "storage-provider-unverified", "File writes are disabled. Ask the operator to verify the storage provider's write guarantees.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeProblem(writer, request, http.StatusServiceUnavailable, "storage-accounting-unavailable", "Storage accounting is temporarily unavailable. Try again later.")
	case errors.Is(err, appfiles.ErrNotReady):
		writeProblem(writer, request, http.StatusConflict, "file-not-ready", "The file upload is not ready.")
	default:
		h.internal(writer, request)
	}
}

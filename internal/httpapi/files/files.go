package files

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/api"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type handler struct {
	httpapi.Core
	service *appfiles.Service
}

type FileResponse struct {
	appfiles.File
	UploadURL     string            `json:"uploadUrl,omitempty"`
	UploadHeaders map[string]string `json:"uploadHeaders,omitempty"`
	CompleteURL   string            `json:"completeUrl,omitempty"`
	StatusURL     string            `json:"statusUrl,omitempty"`
	DownloadURL   string            `json:"downloadUrl,omitempty"`
}

func Register(router *httpapi.Router, service *appfiles.Service) error {
	if service == nil {
		return fmt.Errorf("register files HTTP: nil service")
	}
	spec, err := api.Compose("files")
	if err != nil {
		return err
	}
	h := &handler{Core: router.Core(), service: service}
	return router.Register(spec, map[string]http.HandlerFunc{
		"listFiles": h.listFiles, "createFile": h.createFile,
		"getFile": h.getFile, "getFileContent": h.getFileContent,
		"initiateFileUpload": h.initiateFileUpload,
		"completeFileUpload": h.completeFileUpload, "uploadFileContent": h.uploadFileContent,
		"getFileUploadStatus": h.getFileUploadStatus, "cancelFileUpload": h.cancelFileUpload,
		"copyFile": h.copyFile, "listFileVersions": h.listFileVersions,
		"initiateFileVersion": h.initiateFileVersion,
	})
}

func (h *handler) listFiles(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if h.service == nil || !httpapi.OnlyQuery(request, "limit", "export", "page") || (request.URL.Query().Has("export") && request.URL.Query().Get("export") != "1") {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	permission := identity.Permission("files:read")
	if request.URL.Query().Get("export") == "1" {
		permission = ""
	} else if request.URL.Query().Has("page") {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	limit := h.Config.DefaultPageSize
	if raw := request.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > h.Config.MaxPageSize {
			h.InvalidRequest(writer, request, "The file page limit is invalid.")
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
				h.InvalidRequest(writer, request, "The file page is invalid.")
				return
			}
		}
		result, err := h.service.ListOwnerExportPage(request.Context(), principal, workspaceID, appfiles.ListInput{Limit: limit, Page: page, Sort: "created_at"})
		if err != nil {
			h.fileProblem(writer, request, err)
			return
		}
		httpapi.WriteJSON(writer, http.StatusOK, map[string]any{"files": result.Files, "total": result.Total, "page": result.Page})
		return
	}
	result, err := h.service.List(request.Context(), principal, workspaceID, limit)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	httpapi.WriteJSON(writer, http.StatusOK, map[string]any{"files": result})
}

func (h *handler) createFile(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if h.service == nil || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil {
		h.InvalidRequest(writer, request, "The file content type is invalid.")
		return
	}
	var file appfiles.File
	switch mediaType {
	case "multipart/form-data":
		keys := request.Header.Values("Idempotency-Key")
		if len(keys) != 1 || len(keys[0]) > 128 || strings.TrimSpace(keys[0]) == "" {
			h.InvalidRequest(writer, request, "A single nonblank Idempotency-Key of at most 128 bytes is required for multipart uploads.")
			return
		}
		digests := request.Header.Values("File-SHA256")
		if len(digests) != 1 || len(digests[0]) != 64 {
			h.InvalidRequest(writer, request, "A single 64-character hexadecimal File-SHA256 header is required for multipart uploads.")
			return
		}
		rawDigest, digestErr := hex.DecodeString(digests[0])
		if digestErr != nil {
			h.InvalidRequest(writer, request, "A single 64-character hexadecimal File-SHA256 header is required for multipart uploads.")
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
		file, err = h.service.UploadIdentified(request.Context(), principal, workspaceID, part.FileName(), part, keys[0], declared, h.AuditContext(request))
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
		if err := httpapi.DecodeJSON(request, &input); err != nil {
			h.BadJSON(writer, request, err)
			return
		}
		file, err = h.service.Initiate(request.Context(), principal, workspaceID, appfiles.InitiateInput{
			OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
		}, h.AuditContext(request))
		if err == nil {
			writer.Header().Set("Location", "/api/v1/workspaces/"+workspaceID.String()+"/files/"+file.ID.String())
			writer.Header().Set("Cache-Control", "private, no-store")
			response := h.fileUploadResponse(file)
			if _, readErr := h.Identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
				body := map[string]any{"id": file.ID, "statusUrl": response.StatusURL}
				if response.UploadURL != "" {
					body["uploadUrl"] = response.UploadURL
				}
				if response.CompleteURL != "" {
					body["completeUrl"] = response.CompleteURL
				}
				httpapi.WriteJSON(writer, http.StatusCreated, body)
			} else {
				httpapi.WriteJSON(writer, http.StatusCreated, response)
			}
			return
		}
	default:
		h.InvalidRequest(writer, request, "The file content type is unsupported.")
		return
	}
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	if _, readErr := h.Identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	response := h.fileDownloadResponse(file)
	writer.Header().Set("Location", "/api/v1/workspaces/"+workspaceID.String()+"/files/"+file.ID.String())
	writer.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(writer, http.StatusCreated, response)
}

func (h *handler) initiateFileUpload(writer http.ResponseWriter, request *http.Request) {
	h.createFile(writer, request)
}

func (h *handler) uploadFileContent(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	file, err := h.service.PutContent(request.Context(), principal, workspaceID, fileID, request.Body, h.AuditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	if _, readErr := h.Identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	httpapi.WriteJSON(writer, http.StatusOK, FileResponse{File: file})
}

func (h *handler) getFileUploadStatus(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	status, err := h.service.UploadStatus(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(writer, http.StatusOK, status)
}

func (h *handler) cancelFileUpload(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	if err := h.service.CancelUpload(request.Context(), principal, workspaceID, fileID); err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusAccepted)
}

func (h *handler) copyFile(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	var input struct {
		OperationID string `json:"operationId"`
	}
	if err := httpapi.DecodeJSON(request, &input); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	file, err := h.service.Copy(request.Context(), principal, workspaceID, fileID, input.OperationID, h.AuditContext(request))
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
	httpapi.WriteJSON(writer, status, h.fileUploadResponse(file))
}

func (h *handler) listFileVersions(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:read")
	if !ok {
		return
	}
	versions, err := h.service.Versions(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(writer, http.StatusOK, map[string]any{"versions": versions})
}

func (h *handler) initiateFileVersion(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fileID := appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || workspaceID == 0 || fileID == 0 || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	var input struct {
		OriginalName string `json:"originalName"`
		Size         int64  `json:"size"`
		ContentType  string `json:"contentType"`
		OperationID  string `json:"operationId"`
	}
	if err := httpapi.DecodeJSON(request, &input); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	file, err := h.service.InitiateVersion(request.Context(), principal, workspaceID, fileID, appfiles.InitiateInput{
		OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
	}, h.AuditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(writer, http.StatusCreated, h.fileUploadResponse(file))
}

func (h *handler) completeFileUpload(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:create")
	if !ok {
		return
	}
	file, err := h.service.Complete(request.Context(), principal, workspaceID, fileID, h.AuditContext(request))
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	if _, readErr := h.Identity.AuthorizePrincipal(request.Context(), principal, workspaceID, "files:read"); readErr != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	httpapi.WriteJSON(writer, http.StatusOK, FileResponse{File: file})
}

func (h *handler) getFile(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || len(request.URL.Query()) != 0 {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "files:read")
	if !ok {
		return
	}
	file, err := h.service.Get(request.Context(), principal, workspaceID, fileID)
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	response := h.fileDownloadResponse(file)
	writer.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(writer, http.StatusOK, response)
}

func (h *handler) getFileContent(writer http.ResponseWriter, request *http.Request) {
	h.fileContent(writer, request)
}

func (h *handler) fileContent(writer http.ResponseWriter, request *http.Request) {
	workspaceID, fileID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId")), appfiles.ParseFileIDOrZero(request.PathValue("fileId"))
	if h.service == nil || !httpapi.OnlyQuery(request, "export", "preview") || (request.URL.Query().Has("export") && request.URL.Query().Get("export") != "1") || (request.URL.Query().Has("preview") && request.URL.Query().Get("preview") != "1") || (request.URL.Query().Get("export") == "1" && request.URL.Query().Has("preview")) {
		h.InvalidRequest(writer, request, "The file parameters are invalid.")
		return
	}
	permission := identity.Permission("files:read")
	if request.URL.Query().Get("export") == "1" {
		permission = ""
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	var file appfiles.File
	var reader io.ReadCloser
	var err error
	if request.URL.Query().Get("export") == "1" {
		file, reader, err = h.service.OpenOwnerExport(request.Context(), principal, workspaceID, fileID)
	} else {
		file, reader, err = h.service.Open(request.Context(), principal, workspaceID, fileID)
	}
	if err != nil {
		h.fileProblem(writer, request, err)
		return
	}
	defer reader.Close()
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("Content-Type", contentType(file))
	if request.URL.Query().Get("preview") == "1" && appfiles.PreviewableMIME(contentType(file)) {
		writer.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": file.OriginalName}))
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Content-Security-Policy", "sandbox")
	} else {
		writer.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.OriginalName}))
	}
	writer.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
	writer.WriteHeader(http.StatusOK)
	_, _ = io.Copy(writer, reader)
}

// fileUploadResponse points every initiated upload at the application's content
// route. Stores that require completion also get the complete route.
func (h *handler) fileUploadResponse(file appfiles.File) FileResponse {
	base := "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String()
	response := FileResponse{File: file, StatusURL: base + "/upload"}
	if file.Status == appfiles.Ready {
		response.DownloadURL = base + "/content"
	}
	if file.Status == appfiles.Pending {
		response.UploadURL = base + "/content"
	}
	if file.Status == appfiles.Pending && h.service.RequiresCompletion() {
		response.CompleteURL = base + "/complete"
	}
	return response
}

func (h *handler) fileDownloadResponse(file appfiles.File) FileResponse {
	return FileResponse{File: file, DownloadURL: "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String() + "/content"}
}

func contentType(file appfiles.File) string {
	if file.DetectedMIME == nil {
		return "application/octet-stream"
	}
	return *file.DetectedMIME
}

func (h *handler) fileProblem(writer http.ResponseWriter, request *http.Request, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		httpapi.WriteProblem(writer, request, http.StatusRequestEntityTooLarge, "body-too-large", "The file request body exceeds the configured limit.")
		return
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, appfiles.ErrNotFound):
		httpapi.NotFoundProblem(writer, request)
	case errors.Is(err, appfiles.ErrInvalidInput):
		h.InvalidRequest(writer, request, "The file input is invalid.")
	case errors.Is(err, appfiles.ErrObjectLimit):
		httpapi.WriteProblem(writer, request, http.StatusRequestEntityTooLarge, "file-too-large", "The file exceeds the configured per-file limit.")
	case errors.Is(err, appfiles.ErrLimit):
		httpapi.WriteProblem(writer, request, http.StatusConflict, "storage-limit", "The workspace file storage limit was reached.")
	case errors.Is(err, appfiles.ErrOperationConflict):
		httpapi.WriteProblem(writer, request, http.StatusConflict, "operation-conflict", "The operation identity does not match this request.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) && errors.Is(err, appfiles.ErrNotSupported):
		httpapi.WriteProblem(writer, request, http.StatusServiceUnavailable, "storage-provider-unverified", "File writes are disabled. Ask the operator to verify the storage provider's write guarantees.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		httpapi.WriteProblem(writer, request, http.StatusServiceUnavailable, "storage-accounting-unavailable", "Storage accounting is temporarily unavailable. Try again later.")
	case errors.Is(err, appfiles.ErrNotReady):
		httpapi.WriteProblem(writer, request, http.StatusConflict, "file-not-ready", "The file upload is not ready.")
	default:
		h.Internal(writer, request)
	}
}

package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const (
	fileAPIPrefix = "/api/v1/workspaces/{workspaceId}/files"
	fileUIPrefix  = "/_internal/ui/v1/workspaces/{workspaceId}/files"
)

func fileAPIQueryError() error { return errors.New("the file query is invalid") }

func fileNoQuery(r *http.Request) error {
	if len(r.URL.Query()) != 0 {
		return fileAPIQueryError()
	}
	return nil
}

func filePathID(r *http.Request) (string, error) {
	fileID := r.PathValue("fileId")
	if fileID == "" {
		return "", errors.New("fileId is required")
	}
	return fileID, nil
}

func fileJSONInput(fields map[string]any) (json.RawMessage, error) {
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func fileJSONWithPath(r *http.Request, fields map[string]json.RawMessage) (json.RawMessage, error) {
	fileID, err := filePathID(r)
	if err != nil {
		return nil, err
	}
	encodedID, err := json.Marshal(fileID)
	if err != nil {
		return nil, err
	}
	fields["fileId"] = encodedID
	return json.Marshal(fields)
}

func fileStrictJSONObject(r *http.Request, allowed map[string]bool) (map[string]json.RawMessage, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, errors.New("Content-Type must be application/json")
	}
	decoder := json.NewDecoder(r.Body)
	var body map[string]json.RawMessage
	if err := decoder.Decode(&body); err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errors.New("the request body must be a JSON object")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("request body must contain one JSON value")
	}
	for key := range body {
		if !allowed[key] {
			return nil, fmt.Errorf("unknown field %q", key)
		}
	}
	return body, nil
}

func decodeAPINoQueryFileID(r *http.Request) (json.RawMessage, error) {
	if err := fileNoQuery(r); err != nil {
		return nil, err
	}
	fileID, err := filePathID(r)
	if err != nil {
		return nil, err
	}
	return fileJSONInput(map[string]any{"fileId": fileID})
}

func decodeUIReadFileID(r *http.Request) (json.RawMessage, error) {
	fileID := r.PathValue("fileId")
	if _, err := ParseFileID(fileID); err != nil {
		return nil, fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found."}
	}
	return fileJSONInput(map[string]any{"fileId": fileID})
}

func decodeUIListFiles(r *http.Request) (json.RawMessage, error) {
	return fileJSONInput(map[string]any{"query": r.URL.RawQuery})
}

func decodeAPIListFiles(r *http.Request) (json.RawMessage, error) {
	values := r.URL.Query()
	for key, entries := range values {
		if key != "limit" && key != "export" && key != "page" {
			return nil, fileAPIQueryError()
		}
		if len(entries) != 1 || entries[0] == "" {
			return nil, fileAPIQueryError()
		}
	}
	export := values.Get("export")
	if export != "" && export != "1" {
		return nil, fileAPIQueryError()
	}
	limit := 50
	if raw := values.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			return nil, fileAPIQueryError()
		}
		limit = value
	}
	page := 0
	if values.Has("page") {
		if export != "1" {
			return nil, fileAPIQueryError()
		}
		value, err := strconv.Atoi(values.Get("page"))
		if err != nil || value < 1 || value > 1000000 {
			return nil, fileAPIQueryError()
		}
		page = value
	}
	return fileJSONInput(map[string]any{"limit": limit, "page": page, "export": export == "1"})
}

func decodeAPICreateFile(r *http.Request) (json.RawMessage, error) {
	if err := fileNoQuery(r); err != nil {
		return nil, err
	}
	body, err := fileStrictJSONObject(r, map[string]bool{
		"originalName": true, "size": true, "contentType": true, "operationId": true,
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(body)
}

func decodeAPICreateFileRoute(r *http.Request) (json.RawMessage, error) {
	if err := fileNoQuery(r); err != nil {
		return nil, err
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil, errors.New("the file content type is invalid")
	}
	switch mediaType {
	case "application/json":
		raw, err := decodeAPICreateFile(r)
		if err != nil {
			return nil, err
		}
		attachFileRoute(r, fileRoute{HTTP: true})
		return raw, nil
	case "multipart/form-data":
		keys := r.Header.Values("Idempotency-Key")
		if len(keys) != 1 || len(keys[0]) > 128 || strings.TrimSpace(keys[0]) == "" {
			return nil, errors.New("a single nonblank Idempotency-Key of at most 128 bytes is required for multipart uploads")
		}
		digests := r.Header.Values("File-SHA256")
		if len(digests) != 1 || len(digests[0]) != 64 {
			return nil, errors.New("a single 64-character hexadecimal File-SHA256 header is required for multipart uploads")
		}
		rawDigest, digestErr := hex.DecodeString(digests[0])
		if digestErr != nil {
			return nil, errors.New("a single 64-character hexadecimal File-SHA256 header is required for multipart uploads")
		}
		var declared [sha256.Size]byte
		copy(declared[:], rawDigest)
		reader, parseErr := r.MultipartReader()
		if parseErr != nil {
			return nil, ErrInvalidInput
		}
		part, parseErr := reader.NextPart()
		if parseErr != nil || part.FormName() != "file" || part.FileName() == "" {
			return nil, ErrInvalidInput
		}
		attachFileRoute(r, fileRoute{HTTP: true, Transfer: &fileTransfer{
			Stream: part, Multipart: true, OriginalName: part.FileName(),
			OperationID: keys[0], ContentType: part.Header.Get("Content-Type"), DeclaredSHA256: &declared,
		}})
		return fileJSONInput(map[string]any{
			"originalName": part.FileName(), "size": 0,
			"contentType": part.Header.Get("Content-Type"), "operationId": keys[0],
		})
	default:
		return nil, errors.New("the file content type is unsupported")
	}
}

func decodeUICreateFileRoute(r *http.Request) (json.RawMessage, error) {
	transfer, err := fileMultipartTransfer(r)
	if err != nil {
		return nil, err
	}
	attachFileRoute(r, fileRoute{HTTP: true, Transfer: transfer})
	return fileJSONInput(map[string]any{
		"originalName": transfer.OriginalName, "size": 0,
		"contentType": transfer.ContentType, "operationId": transfer.OperationID,
	})
}

func decodeUIVersionUploadRoute(r *http.Request) (json.RawMessage, error) {
	fileID, err := filePathID(r)
	if err != nil {
		return nil, fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found."}
	}
	transfer, err := fileMultipartTransfer(r)
	if err != nil {
		return nil, err
	}
	attachFileRoute(r, fileRoute{HTTP: true, Transfer: transfer})
	return fileJSONInput(map[string]any{
		"fileId": fileID, "originalName": transfer.OriginalName, "size": 0,
		"contentType": transfer.ContentType, "operationId": transfer.OperationID,
	})
}

func decodeAPIContentUpload(r *http.Request) (json.RawMessage, error) {
	if err := fileNoQuery(r); err != nil {
		return nil, err
	}
	fileID, err := filePathID(r)
	if err != nil {
		return nil, err
	}
	attachFileRoute(r, fileRoute{HTTP: true, Transfer: &fileTransfer{Stream: r.Body}})
	return fileJSONInput(map[string]any{"fileId": fileID})
}

func decodeAPIContentDownload(r *http.Request) (json.RawMessage, error) {
	values := r.URL.Query()
	for key, entries := range values {
		if key != "export" && key != "preview" {
			return nil, fileAPIQueryError()
		}
		if len(entries) != 1 || entries[0] != "1" {
			return nil, fileAPIQueryError()
		}
	}
	if values.Get("export") == "1" && values.Has("preview") {
		return nil, fileAPIQueryError()
	}
	fileID, err := filePathID(r)
	if err != nil {
		return nil, err
	}
	attachFileRoute(r, fileRoute{HTTP: true})
	return fileJSONInput(map[string]any{
		"fileId": fileID, "export": values.Get("export") == "1", "preview": values.Get("preview") == "1",
	})
}

func decodeUIContentDownload(r *http.Request) (json.RawMessage, error) {
	fileID, err := filePathID(r)
	if err != nil {
		return nil, fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found."}
	}
	attachFileRoute(r, fileRoute{HTTP: true})
	return fileJSONInput(map[string]any{
		"fileId": fileID, "preview": r.URL.Query().Get("preview") == "1",
	})
}

func decodeUIVersionDownload(r *http.Request) (json.RawMessage, error) {
	fileID, err := filePathID(r)
	if err != nil {
		return nil, fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found."}
	}
	versionID := r.PathValue("versionFileId")
	if versionID == "" {
		return nil, fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found."}
	}
	attachFileRoute(r, fileRoute{HTTP: true})
	return fileJSONInput(map[string]any{"fileId": fileID, "versionFileId": versionID})
}

func decodeUIExportDownload(r *http.Request) (json.RawMessage, error) {
	fileID, err := filePathID(r)
	if err != nil {
		return nil, fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found."}
	}
	attachFileRoute(r, fileRoute{HTTP: true})
	return fileJSONInput(map[string]any{"fileId": fileID})
}

func decodeAPIVersionUpload(r *http.Request) (json.RawMessage, error) {
	if err := fileNoQuery(r); err != nil {
		return nil, err
	}
	body, err := fileStrictJSONObject(r, map[string]bool{
		"originalName": true, "size": true, "contentType": true, "operationId": true,
	})
	if err != nil {
		return nil, err
	}
	return fileJSONWithPath(r, body)
}

func decodeAPICopyFile(r *http.Request) (json.RawMessage, error) {
	if err := fileNoQuery(r); err != nil {
		return nil, err
	}
	body, err := fileStrictJSONObject(r, map[string]bool{"operationId": true})
	if err != nil {
		return nil, err
	}
	return fileJSONWithPath(r, body)
}

func decodeUICopyFile(r *http.Request) (json.RawMessage, error) {
	decoder := json.NewDecoder(r.Body)
	var body map[string]json.RawMessage
	if err := decoder.Decode(&body); err != nil {
		return nil, err
	}
	if body == nil {
		body = map[string]json.RawMessage{}
	}
	return fileJSONWithPath(r, body)
}

func decodeUIEmptyActionFileID(r *http.Request) (json.RawMessage, error) {
	fileID, err := filePathID(r)
	if err != nil {
		return nil, err
	}
	return fileJSONInput(map[string]any{"fileId": fileID})
}

func decodeUIExportPage(r *http.Request) (json.RawMessage, error) {
	page := 0
	if raw := r.URL.Query().Get("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 1000000 {
			return nil, errors.New("the page is invalid")
		}
		page = value
	}
	return fileJSONInput(map[string]any{"page": page})
}

func fileUseCaseOptions(descriptor string, options ...usecases.Option) []usecases.Option {
	return append(options, fileAPIRoutes(descriptor)...)
}

func fileAPIRouteHeaders() map[string]string {
	return map[string]string{"Cache-Control": "private, no-store"}
}

func fileAPIRoutes(descriptor string) []usecases.Option {
	switch descriptor {
	case "files_list":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodGet,
				Path: fileAPIPrefix, SuccessStatus: http.StatusOK, DecodeRequest: decodeAPIListFiles,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path: fileUIPrefix, SuccessStatus: http.StatusOK, DecodeRequest: decodeUIListFiles,
			}),
		}
	case "files_get":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodGet,
				Path: fileAPIPrefix + "/{fileId}", SuccessStatus: http.StatusOK,
				ResponseHeaders: fileAPIRouteHeaders(), DecodeRequest: decodeAPINoQueryFileID,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path: fileUIPrefix + "/{fileId}", SuccessStatus: http.StatusOK, DecodeRequest: decodeUIReadFileID,
			}),
		}
	case "files_create":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost,
				Path: fileAPIPrefix, SuccessStatus: http.StatusCreated,
				StreamRequest: true, DecodeRequest: decodeAPICreateFileRoute,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
				Path: fileUIPrefix, SuccessStatus: http.StatusOK,
				StreamRequest: true, DecodeRequest: decodeUICreateFileRoute,
			}),
		}
	case "files_upload_content":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPut,
				Path: fileAPIPrefix + "/{fileId}/content", SuccessStatus: http.StatusOK,
				StreamRequest: true, DecodeRequest: decodeAPIContentUpload,
			}),
		}
	case "files_content_download":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodGet,
				Path: fileAPIPrefix + "/{fileId}/content", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeAPIContentDownload,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path: fileUIPrefix + "/{fileId}/content", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeUIContentDownload,
			}),
		}
	case "files_version_download":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path: fileUIPrefix + "/{fileId}/versions/{versionFileId}/content", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeUIVersionDownload,
			}),
		}
	case "files_export_download":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path:          "/_internal/ui/v1/workspaces/{workspaceId}/settings/files/export/{fileId}/download",
				SuccessStatus: http.StatusOK, DecodeRequest: decodeUIExportDownload,
			}),
		}
	case "files_upload_initiate":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost,
				Path: fileAPIPrefix + "/uploads", SuccessStatus: http.StatusCreated,
				ResponseHeaders: fileAPIRouteHeaders(), DecodeRequest: decodeAPICreateFile,
			}),
		}
	case "files_upload_complete":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost,
				Path: fileAPIPrefix + "/{fileId}/complete", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeAPINoQueryFileID,
			}),
		}
	case "files_upload_status_get":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodGet,
				Path: fileAPIPrefix + "/{fileId}/upload", SuccessStatus: http.StatusOK,
				ResponseHeaders: fileAPIRouteHeaders(), DecodeRequest: decodeAPINoQueryFileID,
			}),
		}
	case "files_upload_cancel":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
				Path: fileAPIPrefix + "/{fileId}/upload", SuccessStatus: http.StatusAccepted,
				DecodeRequest: decodeAPINoQueryFileID,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
				Path: fileUIPrefix + "/{fileId}/operation/cancel", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeUIEmptyActionFileID,
			}),
		}
	case "files_upload_acknowledge":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
				Path: fileUIPrefix + "/{fileId}/operation/acknowledge", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeUIEmptyActionFileID,
			}),
		}
	case "files_copy":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost,
				Path: fileAPIPrefix + "/{fileId}/copy", SuccessStatus: http.StatusCreated,
				ResponseHeaders: fileAPIRouteHeaders(), DecodeRequest: decodeAPICopyFile,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
				Path: fileUIPrefix + "/{fileId}/copy", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeUICopyFile,
			}),
		}
	case "files_versions_list":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodGet,
				Path: fileAPIPrefix + "/{fileId}/versions", SuccessStatus: http.StatusOK,
				ResponseHeaders: fileAPIRouteHeaders(), DecodeRequest: decodeAPINoQueryFileID,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path: fileUIPrefix + "/{fileId}/versions", SuccessStatus: http.StatusOK,
				DecodeRequest: decodeUIReadFileID,
			}),
		}
	case "files_version_upload":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost,
				Path: fileAPIPrefix + "/{fileId}/versions", SuccessStatus: http.StatusCreated,
				ResponseHeaders: fileAPIRouteHeaders(), DecodeRequest: decodeAPIVersionUpload,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
				Path: fileUIPrefix + "/{fileId}/versions", SuccessStatus: http.StatusOK,
				StreamRequest: true, DecodeRequest: decodeUIVersionUploadRoute,
			}),
		}
	case "files_export_get":
		return []usecases.Option{
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
				Path:          "/_internal/ui/v1/workspaces/{workspaceId}/settings/files/export",
				SuccessStatus: http.StatusOK, DecodeRequest: decodeUIExportPage,
			}),
		}
	default:
		return nil
	}
}

type fileAPIResponse struct {
	File
	UploadURL     string            `json:"uploadUrl,omitempty"`
	UploadHeaders map[string]string `json:"uploadHeaders,omitempty"`
	CompleteURL   string            `json:"completeUrl,omitempty"`
	StatusURL     string            `json:"statusUrl,omitempty"`
	DownloadURL   string            `json:"downloadUrl,omitempty"`
}

type fileAPITrimmedUploadResponse struct {
	ID          string `json:"id"`
	UploadURL   string `json:"uploadUrl,omitempty"`
	CompleteURL string `json:"completeUrl,omitempty"`
	StatusURL   string `json:"statusUrl,omitempty"`
}

type fileUIDetailView struct {
	WorkspaceID int64  `json:"workspaceId"`
	FileID      string `json:"fileId"`
	Name        string `json:"name"`
	Mime        string `json:"mime"`
	Size        int64  `json:"size"`
}

type fileUICopyResultView struct {
	Status      string `json:"status"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	OperationID string `json:"operationId,omitempty"`
}

func (s *Service) apiFileUploadResponse(file File) fileAPIResponse {
	base := fileAPIPrefixBase(file)
	response := fileAPIResponse{File: file, StatusURL: base + "/upload"}
	if file.Status == Ready {
		response.DownloadURL = base + "/content"
	}
	if file.Status == Pending {
		response.UploadURL = base + "/content"
	}
	if file.Status == Pending && s.store != nil && s.RequiresCompletion() {
		response.CompleteURL = base + "/complete"
	}
	return response
}

func fileAPIPrefixBase(file File) string {
	return "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String()
}

func (s *Service) apiFileDownloadResponse(file File) fileAPIResponse {
	return fileAPIResponse{File: file, DownloadURL: fileAPIPrefixBase(file) + "/content"}
}

func (s *Service) apiFileTrimmedUploadResponse(file File) fileAPITrimmedUploadResponse {
	full := s.apiFileUploadResponse(file)
	return fileAPITrimmedUploadResponse{
		ID: file.ID.String(), UploadURL: full.UploadURL,
		CompleteURL: full.CompleteURL, StatusURL: full.StatusURL,
	}
}

func (s *Service) apiFileUploadResponseFor(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, ex usecases.Execution, file File) any {
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, "files:read"); err != nil {
		return s.apiFileTrimmedUploadResponse(file)
	}
	return s.apiFileUploadResponse(file)
}

func fileMIME(file File) string {
	if file.DetectedMIME != nil {
		return *file.DetectedMIME
	}
	return "application/octet-stream"
}

func fileUIDetailOf(file File, workspaceID identity.WorkspaceID) fileUIDetailView {
	return fileUIDetailView{
		WorkspaceID: int64(workspaceID), FileID: file.ID.String(),
		Name: file.OriginalName, Mime: fileMIME(file), Size: file.Size,
	}
}

type fileHTTPProblem struct {
	status int
	code   string
	detail string
	cause  error
}

func (e fileHTTPProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.code + ": " + e.detail
}

func (e fileHTTPProblem) Unwrap() error { return e.cause }

func (e fileHTTPProblem) HTTPProblem() (int, string, string) {
	return e.status, e.code, e.detail
}

func fileAPISurfaceError(surface usecases.Surface, err error, invalidIsNotFound bool) error {
	if surface != usecases.SurfaceAPI {
		return fileUseCaseError(err)
	}
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytes):
		return fileHTTPProblem{status: http.StatusRequestEntityTooLarge, code: "body-too-large", detail: "The file request body exceeds the configured limit.", cause: err}
	case errors.Is(err, ErrObjectLimit):
		return fileHTTPProblem{status: http.StatusRequestEntityTooLarge, code: "file-too-large", detail: "The file exceeds the configured per-file limit.", cause: err}
	case errors.Is(err, ErrLimit):
		return fileHTTPProblem{status: http.StatusConflict, code: "storage-limit", detail: "The workspace file storage limit was reached.", cause: err}
	case errors.Is(err, ErrOperationConflict):
		return fileHTTPProblem{status: http.StatusConflict, code: "operation-conflict", detail: "The operation identity does not match this request.", cause: err}
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) && errors.Is(err, ErrNotSupported):
		return fileHTTPProblem{status: http.StatusServiceUnavailable, code: "storage-provider-unverified", detail: "File writes are disabled. Ask the operator to verify the storage provider's write guarantees.", cause: err}
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		return fileHTTPProblem{status: http.StatusServiceUnavailable, code: "storage-accounting-unavailable", detail: "Storage accounting is temporarily unavailable. Try again later.", cause: err}
	case errors.Is(err, ErrNotReady):
		return fileHTTPProblem{status: http.StatusConflict, code: "file-not-ready", detail: "The file upload is not ready.", cause: err}
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrInvalidFileID):
		return identity.ErrNotFound
	case errors.Is(err, ErrInvalidInput), errors.Is(err, usecases.ErrInvalidInput):
		if invalidIsNotFound {
			return identity.ErrNotFound
		}
		if errors.Is(err, usecases.ErrInvalidInput) {
			return err
		}
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, identity.ErrForbidden):
		return identity.ErrForbidden
	default:
		return err
	}
}

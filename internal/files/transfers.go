package files

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// fileRouteKey carries HTTP route framing that JSON inputs cannot express:
// the live multipart or binary request stream and whether the request arrived
// through a registry route. Decoders attach it to the request context; the
// HTTP adapter passes that context to the kernel and handler.
type fileRouteKey struct{}

type fileRoute struct {
	HTTP     bool
	Transfer *fileTransfer
}

type fileTransfer struct {
	Stream         io.ReadCloser
	Multipart      bool
	OriginalName   string
	OperationID    string
	ContentType    string
	DeclaredSHA256 *[sha256.Size]byte
}

func (t *fileTransfer) Close() {
	if t != nil && t.Stream != nil {
		_ = t.Stream.Close()
		t.Stream = nil
	}
}

func attachFileRoute(r *http.Request, route fileRoute) {
	*r = *r.WithContext(context.WithValue(r.Context(), fileRouteKey{}, route))
}

func fileRouteFromContext(ctx context.Context) fileRoute {
	route, _ := ctx.Value(fileRouteKey{}).(fileRoute)
	return route
}

// fileTransportResult lets a handler return legacy status and headers while
// the adapter still writes the JSON body through the normal response path.
type fileTransportResult struct {
	body    any
	status  int
	headers map[string]string
}

func (r fileTransportResult) MarshalJSON() ([]byte, error) {
	if r.body == nil {
		return []byte("null"), nil
	}
	return json.Marshal(r.body)
}

func (r fileTransportResult) HTTPStatusCode() int { return r.status }

func (r fileTransportResult) HTTPHeaders() map[string]string { return r.headers }

type fileUIUploadResultView struct {
	Status string `json:"status"`
	ID     string `json:"id"`
	Name   string `json:"name"`
}

// fileStreamResponse streams retained content after the kernel authorizes and
// audits the request. Headers are computed from the opened file metadata.
type fileStreamResponse struct {
	file    File
	reader  io.ReadCloser
	preview bool
}

func (r *fileStreamResponse) HTTPHeaders() map[string]string {
	mimeType := fileMIME(r.file)
	headers := map[string]string{
		"Cache-Control":  "private, no-store",
		"Content-Type":   mimeType,
		"Content-Length": strconv.FormatInt(r.file.Size, 10),
	}
	if r.preview && PreviewableMIME(mimeType) {
		headers["Content-Disposition"] = mime.FormatMediaType("inline", map[string]string{"filename": r.file.OriginalName})
		headers["X-Content-Type-Options"] = "nosniff"
		headers["Content-Security-Policy"] = "sandbox"
	} else {
		headers["Content-Disposition"] = mime.FormatMediaType("attachment", map[string]string{"filename": r.file.OriginalName})
	}
	return headers
}

func (r *fileStreamResponse) WriteHTTPBody(writer http.ResponseWriter) {
	defer r.Close()
	_, _ = io.Copy(writer, r.reader)
}

func (r *fileStreamResponse) Close() error {
	if r == nil || r.reader == nil {
		return nil
	}
	err := r.reader.Close()
	r.reader = nil
	return err
}

func fileUIUploadError(err error) error {
	switch {
	case errors.Is(err, ErrObjectLimit):
		return fileHTTPProblem{status: http.StatusRequestEntityTooLarge, code: "file-oversize", detail: "The file exceeds the per-file size limit.", cause: err}
	case errors.Is(err, ErrLimit):
		return fileHTTPProblem{status: http.StatusConflict, code: "file-workspace-limit", detail: "The file storage limit was reached.", cause: err}
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		return fileHTTPProblem{status: http.StatusConflict, code: "file-accounting", detail: "Storage accounting is unavailable.", cause: err}
	case errors.Is(err, ErrInvalidInput):
		return fileHTTPProblem{status: http.StatusUnprocessableEntity, code: "file-invalid", detail: "The selected file is invalid.", cause: err}
	case errors.Is(err, ErrNotReady), errors.Is(err, ErrOperationConflict), errors.Is(err, ErrInvalidTransition):
		return fileHTTPProblem{status: http.StatusConflict, code: "file-pending", detail: "We cannot confirm this retry. Check the previous upload before starting a new upload.", cause: err}
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrForbidden):
		return fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found.", cause: err}
	default:
		return fileHTTPProblem{status: http.StatusServiceUnavailable, code: "file-unknown", detail: "The upload outcome is unknown. Check your files before retrying.", cause: err}
	}
}

func fileUIDownloadError(err error) error {
	if errors.Is(err, ErrNotFound) || errors.Is(err, identity.ErrForbidden) || errors.Is(err, ErrInvalidFileID) || errors.Is(err, usecases.ErrInvalidInput) {
		return fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found.", cause: err}
	}
	return fileHTTPProblem{status: http.StatusServiceUnavailable, code: "file-unknown", detail: "The upload outcome is unknown.", cause: err}
}

func fileUIExportDownloadError(err error) error {
	return fileHTTPProblem{status: http.StatusNotFound, code: "file-not-found", detail: "The requested file was not found.", cause: err}
}

func fileMultipartChooseProblem() error {
	return fileHTTPProblem{status: http.StatusUnprocessableEntity, code: "file-choose", detail: "Choose a supported file to upload."}
}

func fileMultipartInvalidProblem() error {
	return fileHTTPProblem{status: http.StatusUnprocessableEntity, code: "file-invalid", detail: "The selected file is invalid."}
}

func fileMultipartCSRFProblem() error {
	return fileHTTPProblem{status: http.StatusForbidden, code: "csrf-invalid", detail: "The CSRF token is invalid."}
}

// fileMultipartTransfer parses only the framing of a browser multipart upload.
// The file part stays streaming for the service boundary.
func fileMultipartTransfer(r *http.Request) (*fileTransfer, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, fileMultipartChooseProblem()
	}
	if r.Header.Get("X-UI-Native-Form") == "1" {
		part, err := reader.NextPart()
		if err != nil || part.FormName() != "csrf" {
			return nil, fileMultipartCSRFProblem()
		}
		token, readErr := io.ReadAll(io.LimitReader(part, 4097))
		_ = part.Close()
		if readErr != nil || len(token) == 0 || len(token) > 4096 {
			return nil, fileMultipartCSRFProblem()
		}
	}
	transfer := &fileTransfer{Multipart: true}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, fileMultipartChooseProblem()
		}
		if err != nil {
			return nil, fileMultipartChooseProblem()
		}
		switch part.FormName() {
		case "operationId":
			token, readErr := io.ReadAll(io.LimitReader(part, 129))
			_ = part.Close()
			if readErr != nil || len(token) < 1 || len(token) > 128 {
				return nil, fileMultipartInvalidProblem()
			}
			transfer.OperationID = string(token)
		case "file":
			if part.FileName() == "" {
				_ = part.Close()
				return nil, fileMultipartChooseProblem()
			}
			transfer.Stream = part
			transfer.OriginalName = part.FileName()
			transfer.ContentType = part.Header.Get("Content-Type")
			return transfer, nil
		default:
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
		}
	}
}

func (s *Service) uploadMultipartAPI(ctx context.Context, ex usecases.Execution, transfer *fileTransfer) (usecases.Reply[any], error) {
	if transfer == nil || transfer.Stream == nil || transfer.DeclaredSHA256 == nil {
		return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, ErrInvalidInput, false)
	}
	file, err := s.UploadIdentified(ctx, ex.Actor, ex.WorkspaceID, transfer.OriginalName, transfer.Stream, transfer.OperationID, *transfer.DeclaredSHA256, identity.AuditContext{RequestID: ex.RequestID})
	if err == nil && file.Status != Ready {
		err = ErrNotReady
	}
	if err != nil {
		// multipart.Part.Close drains the unread body; leave early rejections undrained.
		return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
	}
	transfer.Close()
	if _, readErr := s.auth.AuthorizePrincipal(ctx, ex.Actor, ex.WorkspaceID, "files:read"); readErr != nil {
		return usecases.Reply[any]{
			Data:      fileTransportResult{status: http.StatusNoContent},
			Summary:   "Uploaded " + file.OriginalName + ".",
			Reference: fileReference(file.ID),
		}, nil
	}
	location := "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String()
	return usecases.Reply[any]{
		Data: fileTransportResult{
			body: s.apiFileDownloadResponse(file), status: http.StatusCreated,
			headers: map[string]string{"Location": location, "Cache-Control": "private, no-store"},
		},
		Summary:   "Uploaded " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}, nil
}

func (s *Service) createInitiateAPI(ctx context.Context, ex usecases.Execution, file File) (usecases.Reply[any], error) {
	headers := map[string]string{
		"Location":      "/api/v1/workspaces/" + file.WorkspaceID.String() + "/files/" + file.ID.String(),
		"Cache-Control": "private, no-store",
	}
	body := any(s.apiFileUploadResponse(file))
	if _, readErr := s.auth.AuthorizePrincipal(ctx, ex.Actor, ex.WorkspaceID, "files:read"); readErr != nil {
		body = s.apiFileTrimmedUploadResponse(file)
	}
	return usecases.Reply[any]{
		Data:      fileTransportResult{body: body, status: http.StatusCreated, headers: headers},
		Summary:   "Created file " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}, nil
}

func (s *Service) uploadBrowserReply(ctx context.Context, ex usecases.Execution, transfer *fileTransfer, versionOf FileID) (usecases.Reply[any], error) {
	if transfer == nil || transfer.Stream == nil {
		return usecases.Reply[any]{}, fileMultipartChooseProblem()
	}
	operationID := transfer.OperationID
	if operationID == "" {
		generated, err := id.New()
		if err != nil {
			transfer.Close()
			return usecases.Reply[any]{}, fileHTTPProblem{status: http.StatusServiceUnavailable, code: "file-unknown", detail: "The upload outcome is unknown."}
		}
		operationID = generated
	}
	file, err := s.UploadBrowser(ctx, ex.Actor, ex.WorkspaceID, transfer.OriginalName, transfer.Stream, operationID, versionOf, identity.AuditContext{RequestID: ex.RequestID})
	if err == nil && file.Status != Ready {
		err = ErrNotReady
	}
	if err != nil {
		return usecases.Reply[any]{}, fileUIUploadError(err)
	}
	transfer.Close()
	return usecases.Reply[any]{
		Data:      fileUIUploadResultView{Status: "ready", ID: file.ID.String(), Name: file.OriginalName},
		Summary:   "Uploaded " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}, nil
}

func (s *Service) uploadContentReply(ctx context.Context, ex usecases.Execution, file File) usecases.Reply[any] {
	if _, readErr := s.auth.AuthorizePrincipal(ctx, ex.Actor, ex.WorkspaceID, "files:read"); readErr != nil {
		return usecases.Reply[any]{
			Data:      fileTransportResult{status: http.StatusNoContent},
			Summary:   "Uploaded content for " + file.OriginalName + ".",
			Reference: fileReference(file.ID),
		}
	}
	return usecases.Reply[any]{
		Data:      fileTransportResult{body: fileAPIResponse{File: file}, status: http.StatusOK},
		Summary:   "Uploaded content for " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}
}

func fileDownloadError(surface usecases.Surface, err error) error {
	if surface == usecases.SurfacePrivateUI {
		return fileUIDownloadError(err)
	}
	return fileAPISurfaceError(surface, err, true)
}

func (s *Service) contentDownload(ctx context.Context, ex usecases.Execution, input fileContentDownloadInput) (usecases.Reply[any], error) {
	fileID, err := parseUseCaseFileID(input.FileID)
	if err != nil {
		return usecases.Reply[any]{}, fileDownloadError(ex.Surface, err)
	}
	var file File
	var reader io.ReadCloser
	if input.Export {
		file, reader, err = s.OpenOwnerExport(ctx, ex.Actor, ex.WorkspaceID, fileID)
	} else {
		file, reader, err = s.Open(ctx, ex.Actor, ex.WorkspaceID, fileID)
	}
	if err != nil {
		return usecases.Reply[any]{}, fileDownloadError(ex.Surface, err)
	}
	return usecases.Reply[any]{
		Data:      &fileStreamResponse{file: file, reader: reader, preview: input.Preview},
		Summary:   "Downloaded " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}, nil
}

func (s *Service) versionDownload(ctx context.Context, ex usecases.Execution, input fileVersionDownloadInput) (usecases.Reply[any], error) {
	fileID, err := parseUseCaseFileID(input.FileID)
	if err != nil {
		return usecases.Reply[any]{}, fileUIDownloadError(err)
	}
	versionID, err := parseUseCaseFileID(input.VersionFileID)
	if err != nil {
		return usecases.Reply[any]{}, fileUIDownloadError(err)
	}
	file, reader, err := s.OpenVersion(ctx, ex.Actor, ex.WorkspaceID, fileID, versionID)
	if err != nil {
		return usecases.Reply[any]{}, fileUIDownloadError(err)
	}
	return usecases.Reply[any]{
		Data:      &fileStreamResponse{file: file, reader: reader},
		Summary:   "Downloaded " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}, nil
}

func (s *Service) exportDownload(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[any], error) {
	fileID, err := parseUseCaseFileID(input.FileID)
	if err != nil {
		return usecases.Reply[any]{}, fileUIExportDownloadError(err)
	}
	file, reader, err := s.OpenOwnerExport(ctx, ex.Actor, ex.WorkspaceID, fileID)
	if err != nil {
		return usecases.Reply[any]{}, fileUIExportDownloadError(err)
	}
	return usecases.Reply[any]{
		Data:      &fileStreamResponse{file: file, reader: reader},
		Summary:   "Exported " + file.OriginalName + ".",
		Reference: fileReference(file.ID),
	}, nil
}

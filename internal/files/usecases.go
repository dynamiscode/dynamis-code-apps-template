package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type fileGetInput struct {
	FileID string `json:"fileId"`
}

type fileVersionsInput struct {
	FileID string `json:"fileId"`
}

type fileContentDownloadInput struct {
	FileID  string `json:"fileId"`
	Export  bool   `json:"export,omitempty"`
	Preview bool   `json:"preview,omitempty"`
}

type fileVersionDownloadInput struct {
	FileID        string `json:"fileId"`
	VersionFileID string `json:"versionFileId"`
}

type fileUploadInitiateInput struct {
	OriginalName string `json:"originalName"`
	Size         int64  `json:"size"`
	ContentType  string `json:"contentType,omitempty"`
	OperationID  string `json:"operationId,omitempty"`
}

type fileCopyInput struct {
	FileID      string `json:"fileId"`
	OperationID string `json:"operationId"`
}

type fileVersionUploadInput struct {
	FileID       string `json:"fileId"`
	OriginalName string `json:"originalName"`
	Size         int64  `json:"size"`
	ContentType  string `json:"contentType,omitempty"`
	OperationID  string `json:"operationId"`
}

type fileListInput struct {
	Query  string `json:"query,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Page   int    `json:"page,omitempty"`
	Export bool   `json:"export,omitempty"`
}

type fileExportInput struct {
	Page int `json:"page,omitempty"`
}

type fileReadView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	MIME         string `json:"mime,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
	VersionCount int    `json:"versionCount,omitempty"`
}

type fileVersionView struct {
	ID            string `json:"id"`
	VersionNumber int64  `json:"versionNumber"`
	Name          string `json:"name"`
	Size          int64  `json:"size"`
}

type fileListItemView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	MIME      string `json:"mime"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type fileRecoveryView struct {
	FileID         string `json:"fileId"`
	State          string `json:"state"`
	CleanupPending bool   `json:"cleanupPending"`
}

type fileVersionsView struct {
	WorkspaceID int64             `json:"workspaceId"`
	FileID      string            `json:"fileId"`
	Name        string            `json:"name"`
	Size        int64             `json:"size"`
	CanUpload   bool              `json:"canUpload"`
	OperationID string            `json:"operationId,omitempty"`
	Recovery    *fileRecoveryView `json:"recovery"`
	Versions    []FileVersion     `json:"versions"`
}

func (s *Service) uploadContext(ctx context.Context, ex usecases.Execution) (string, *fileRecoveryView, error) {
	if ex.Surface != usecases.SurfacePrivateUI || !ex.Actor.Permissions["files:create"] {
		return "", nil, nil
	}
	recoveryID, status, err := s.BrowserUnacknowledged(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return "", nil, fileUseCaseError(err)
	}
	operationID, err := id.New()
	if err != nil || recoveryID == 0 {
		return operationID, nil, err
	}
	return operationID, &fileRecoveryView{FileID: recoveryID.String(), State: status.State, CleanupPending: status.CleanupPending}, nil
}

// fileListView is the private-UI files screen context (FilesListContext);
// the API surface returns its own bounded map above.
// shortcut: creator-without-read (upload-only) legacy state is unreachable here because the kernel requires files:read for this descriptor; restore only if that mode returns.
type fileListView struct {
	WorkspaceID int64              `json:"workspaceId"`
	Locale      string             `json:"locale"`
	CanRead     bool               `json:"canRead"`
	CanUpload   bool               `json:"canUpload"`
	Files       []fileListItemView `json:"files"`
	Total       int                `json:"total"`
	Page        int                `json:"page"`
	Limit       int                `json:"limit"`
	Search      string             `json:"search"`
	MIME        string             `json:"mime"`
	MinSize     *int64             `json:"minSize,omitempty"`
	MaxSize     *int64             `json:"maxSize,omitempty"`
	Sort        string             `json:"sort"`
	Match       string             `json:"match"`
	OperationID string             `json:"operationId,omitempty"`
	Recovery    *fileRecoveryView  `json:"recovery"`
}

func (s *Service) workspaceLocale(ctx context.Context, userID identity.UserID, workspaceID identity.WorkspaceID) string {
	if s.auth == nil {
		return "en"
	}
	if summaries, err := s.auth.ListWorkspaces(ctx, userID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID && summary.Locale != "" {
				return summary.Locale
			}
		}
	}
	if profile, err := s.auth.GetUserProfile(ctx, userID); err == nil && profile.Locale != "" {
		return profile.Locale
	}
	return "en"
}

type fileExportEntryView struct {
	ID            string `json:"id"`
	VersionNumber int64  `json:"versionNumber"`
	OriginalName  string `json:"originalName"`
	Size          int64  `json:"size"`
}

type fileExportView struct {
	Files []fileExportEntryView `json:"files"`
	Page  int                   `json:"page"`
	Total int                   `json:"total"`
}

type fileOperationView struct {
	FileID string `json:"fileId"`
	State  string `json:"state"`
}

func fileMeta(id, title, description string, risk usecases.Risk, permissions []identity.Permission, surfaces []usecases.Surface) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

func fileUseCaseError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrInvalidFileID):
		return fmt.Errorf("%w: file not found", identity.ErrForbidden)
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: file access denied", identity.ErrForbidden)
	case errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func fileReadViewOf(file File, versions int) fileReadView {
	view := fileReadView{
		ID: file.ID.String(), Name: file.OriginalName, Size: file.Size, Status: string(file.Status),
		CreatedAt: file.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: file.UpdatedAt.UTC().Format(time.RFC3339),
		VersionCount: versions,
	}
	if file.DetectedMIME != nil {
		view.MIME = *file.DetectedMIME
	}
	if file.SHA256 != nil {
		view.SHA256 = *file.SHA256
	}
	return view
}

func parseUseCaseFileID(raw string) (FileID, error) {
	fileID, err := ParseFileID(raw)
	if err != nil {
		return 0, fmt.Errorf("%w: fileId is invalid", usecases.ErrInvalidInput)
	}
	return fileID, nil
}

func fileReference(fileID FileID) *usecases.Reference {
	return &usecases.Reference{Type: "file", ID: fileID.String()}
}

func fileStatePrecondition(file File) (string, string) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%d|%s|%s", file.ID, file.OriginalName, file.Size, file.Status, file.UpdatedAt.UTC().Format(time.RFC3339Nano))))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("File %s is %s at %d bytes, last updated %s.", file.OriginalName, file.Status, file.Size, file.UpdatedAt.UTC().Format(time.RFC3339))
}

func fileCreateProposal(input fileUploadInitiateInput, title, consequences string) (workspacetools.Proposal, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	precondition := sha256.Sum256(append([]byte(title+"|"), raw...))
	return workspacetools.Proposal{
		TargetType: "file", TargetSummary: title,
		Consequences:        consequences,
		PreconditionHash:    hex.EncodeToString(precondition[:]),
		PreconditionSummary: "No existing file record; the upload request arguments are pinned.",
		Arguments:           raw,
	}, nil
}

func (s *Service) sourceFileProposal(ctx context.Context, ex usecases.Execution, rawFileID string, arguments any, summary, consequences string) (workspacetools.Proposal, error) {
	fileID, err := parseUseCaseFileID(rawFileID)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	file, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, fileID)
	if err != nil {
		return workspacetools.Proposal{}, fileUseCaseError(err)
	}
	hash, precondition := fileStatePrecondition(file)
	raw, err := json.Marshal(arguments)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "file", TargetKey: int64(file.ID), TargetSummary: summary + " " + file.OriginalName,
		Consequences:        consequences,
		PreconditionHash:    hash,
		PreconditionSummary: precondition,
		Arguments:           raw,
	}, nil
}

func (s *Service) uploadStatusProposal(ctx context.Context, ex usecases.Execution, input fileGetInput, summary, consequences string) (workspacetools.Proposal, error) {
	fileID, err := parseUseCaseFileID(input.FileID)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	status, err := s.UploadStatus(ctx, ex.Actor, ex.WorkspaceID, fileID)
	if err != nil {
		return workspacetools.Proposal{}, fileUseCaseError(err)
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("upload|%d|%s|%t", fileID, status.State, status.CleanupPending)))
	raw, err := json.Marshal(input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "file", TargetKey: int64(fileID), TargetSummary: summary,
		Consequences:        consequences,
		PreconditionHash:    hex.EncodeToString(hash[:]),
		PreconditionSummary: fmt.Sprintf("Upload state is %s (cleanup pending: %t).", status.State, status.CleanupPending),
		Arguments:           raw,
	}, nil
}

// UseCases registers file metadata and control actions on the shared registry.
// Content transfer stays on the Service boundary methods (UploadIdentified,
// UploadBrowser, PutContent, Open, OpenVersion, OpenOwnerExport) because JSON
// use-case inputs cannot carry binary payloads; those methods apply the same
// authorization and audit ownership as the JSON actions.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("file use cases require the files service")
	}
	readPermissions := []identity.Permission{"files:read"}
	createPermissions := []identity.Permission{"files:create"}
	exportPermissions := []identity.Permission{"exports:create"}
	allReadSurfaces := []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP, usecases.SurfaceAssistant}
	apiAssistant := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceAssistant}
	uiAPIAssistant := []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceAssistant}
	uiOnly := []usecases.Surface{usecases.SurfacePrivateUI}
	listSurfaces := []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceAssistant}

	list, err := usecases.Define(
		fileMeta("files_list", "List files", "List one bounded page of authorized workspace files using the same query parameters as the files screen (q, mime, min_size, max_size, sort, match, page, limit).", usecases.RiskRead, readPermissions, listSurfaces),
		func(ctx context.Context, ex usecases.Execution, input fileListInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceAPI {
				limit := input.Limit
				if limit == 0 {
					limit = 50
				}
				if input.Export {
					page := input.Page
					if page == 0 {
						page = 1
					}
					result, err := s.ListOwnerExportPage(ctx, ex.Actor, ex.WorkspaceID, ListInput{Limit: limit, Page: page, Sort: "created_at"})
					if err != nil {
						return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
					}
					files := result.Files
					if files == nil {
						files = []File{}
					}
					return usecases.Reply[any]{
						Data:    map[string]any{"files": files, "total": result.Total, "page": result.Page},
						Summary: fmt.Sprintf("Listed %d of %d file(s) for export.", len(files), result.Total),
					}, nil
				}
				files, err := s.List(ctx, ex.Actor, ex.WorkspaceID, limit)
				if err != nil {
					return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
				}
				if files == nil {
					files = []File{}
				}
				return usecases.Reply[any]{
					Data:    map[string]any{"files": files},
					Summary: fmt.Sprintf("Listed %d file(s).", len(files)),
				}, nil
			}
			values, err := url.ParseQuery(strings.TrimSpace(input.Query))
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: query is invalid", usecases.ErrInvalidInput)
			}
			parsed, err := ParseListQuery(values)
			if err != nil {
				return usecases.Reply[any]{}, fmt.Errorf("%w: query is invalid", usecases.ErrInvalidInput)
			}
			if ex.Surface == usecases.SurfaceAssistant && parsed.Input.Limit > 20 {
				parsed.Input.Limit = 20
			}
			page, err := s.ListPage(ctx, ex.Actor, ex.WorkspaceID, parsed.Input)
			if err != nil {
				return usecases.Reply[any]{}, fileUseCaseError(err)
			}
			items := make([]fileListItemView, 0, len(page.Files))
			for _, file := range page.Files {
				mimeType := "application/octet-stream"
				if file.DetectedMIME != nil && *file.DetectedMIME != "" {
					mimeType = *file.DetectedMIME
				}
				items = append(items, fileListItemView{
					ID: file.ID.String(), Name: file.OriginalName, Size: file.Size, MIME: mimeType,
					CreatedAt: file.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: file.UpdatedAt.UTC().Format(time.RFC3339),
				})
			}
			view := fileListView{
				WorkspaceID: int64(ex.WorkspaceID), Locale: s.workspaceLocale(ctx, ex.Actor.UserID, ex.WorkspaceID),
				CanRead: ex.Actor.Permissions["files:read"], CanUpload: ex.Actor.Permissions["files:create"],
				Files: items, Total: page.Total, Page: parsed.Input.Page, Limit: parsed.Input.Limit,
				Search: parsed.Input.Search, MIME: parsed.Input.MIME, Sort: parsed.Sort, Match: parsed.Input.Match,
				MinSize: parsed.Input.MinSize, MaxSize: parsed.Input.MaxSize,
			}
			view.OperationID, view.Recovery, err = s.uploadContext(ctx, ex)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{
				Data:    view,
				Summary: fmt.Sprintf("Listed %d of %d file(s).", len(items), page.Total),
			}, nil
		},
		fileAPIRoutes("files_list")...,
	)
	if err != nil {
		return nil, err
	}
	get, err := usecases.Define(
		fileMeta("files_get", "Read file metadata", "Read metadata and the current ready version count for one authorized workspace file. Does not return file content.", usecases.RiskRead, readPermissions, allReadSurfaces),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, true)
			}
			file, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, true)
			}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{
					Data:      s.apiFileDownloadResponse(file),
					Summary:   "Read file metadata for " + file.OriginalName + ".",
					Reference: fileReference(file.ID),
				}, nil
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data:      fileUIDetailOf(file, ex.WorkspaceID),
					Summary:   "Read file metadata for " + file.OriginalName + ".",
					Reference: fileReference(file.ID),
				}, nil
			}
			versions, err := s.Versions(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[any]{}, fileUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:      fileReadViewOf(file, len(versions)),
				Summary:   "Read file metadata for " + file.OriginalName + ".",
				Reference: fileReference(file.ID),
			}, nil
		},
		fileAPIRoutes("files_get")...,
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(
		fileMeta("files_create", "Create file", "Create an authorized workspace file from a declared JSON initiation or a streamed multipart upload.", usecases.RiskWrite, createPermissions, uiAPIAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileUploadInitiateInput) (usecases.Reply[any], error) {
			route := fileRouteFromContext(ctx)
			if route.Transfer != nil && route.Transfer.Multipart {
				if ex.Surface == usecases.SurfacePrivateUI {
					return s.uploadBrowserReply(ctx, ex, route.Transfer, 0)
				}
				return s.uploadMultipartAPI(ctx, ex, route.Transfer)
			}
			file, err := s.Initiate(ctx, ex.Actor, ex.WorkspaceID, InitiateInput{
				OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			if ex.Surface == usecases.SurfaceAPI && route.HTTP {
				return s.createInitiateAPI(ctx, ex, file)
			}
			return usecases.Reply[any]{
				Data:      fileReadViewOf(file, 0),
				Summary:   "Created file " + file.OriginalName + ".",
				Reference: fileReference(file.ID),
			}, nil
		}, fileUseCaseOptions("files_create", usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			return fileCreateProposal(value.(fileUploadInitiateInput), "Create file upload", "Reserves one pending workspace file upload; no stored content changes until the upload completes.")
		}))...,
	)
	if err != nil {
		return nil, err
	}
	initiate, err := usecases.Define(
		fileMeta("files_upload_initiate", "Initiate file upload", "Initiate an authorized workspace file upload with a declared name, size, and content type.", usecases.RiskWrite, createPermissions, apiAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileUploadInitiateInput) (usecases.Reply[any], error) {
			file, err := s.Initiate(ctx, ex.Actor, ex.WorkspaceID, InitiateInput{
				OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			data := any(fileReadViewOf(file, 0))
			if ex.Surface == usecases.SurfaceAPI {
				data = s.apiFileUploadResponseFor(ctx, ex.Actor, ex.WorkspaceID, ex, file)
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Initiated upload for " + file.OriginalName + ".",
				Reference: fileReference(file.ID),
			}, nil
		}, fileUseCaseOptions("files_upload_initiate", usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			return fileCreateProposal(value.(fileUploadInitiateInput), "Initiate file upload", "Reserves one pending workspace file upload with the declared size and type.")
		}))...,
	)
	if err != nil {
		return nil, err
	}
	complete, err := usecases.Define(
		fileMeta("files_upload_complete", "Complete file upload", "Verify the stored object and finalize a pending authorized file upload.", usecases.RiskWrite, createPermissions, apiAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, true)
			}
			file, err := s.Complete(ctx, ex.Actor, ex.WorkspaceID, fileID, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			data := any(fileReadViewOf(file, 0))
			if ex.Surface == usecases.SurfaceAPI {
				if _, readErr := s.auth.AuthorizePrincipal(ctx, ex.Actor, ex.WorkspaceID, "files:read"); readErr != nil {
					data = nil
				} else {
					data = fileAPIResponse{File: file}
				}
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Completed upload for " + file.OriginalName + ".",
				Reference: fileReference(file.ID),
			}, nil
		}, fileUseCaseOptions("files_upload_complete", usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			return s.uploadStatusProposal(ctx, ex, value.(fileGetInput), "Complete file upload", "Verifies the stored object and marks the pending upload ready.")
		}))...,
	)
	if err != nil {
		return nil, err
	}
	status, err := usecases.Define(
		fileMeta("files_upload_status_get", "Read upload status", "Read the upload outcome and cleanup state for an authorized file operation created by the current member.", usecases.RiskRead, createPermissions, apiAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[UploadStatus], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[UploadStatus]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			upload, err := s.UploadStatus(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[UploadStatus]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			return usecases.Reply[UploadStatus]{
				Data:      upload,
				Summary:   "Upload state is " + upload.State + ".",
				Reference: fileReference(fileID),
			}, nil
		},
		fileAPIRoutes("files_upload_status_get")...,
	)
	if err != nil {
		return nil, err
	}
	cancel, err := usecases.Define(
		fileMeta("files_upload_cancel", "Cancel file upload", "Cancel an unfinished authorized file upload; temporary content may still be awaiting cleanup.", usecases.RiskWrite, createPermissions, uiAPIAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			if err := s.CancelUpload(ctx, ex.Actor, ex.WorkspaceID, fileID); err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			var data any = fileOperationView{FileID: fileID.String(), State: "canceled"}
			switch ex.Surface {
			case usecases.SurfaceAPI:
				data = nil
			case usecases.SurfacePrivateUI:
				data = map[string]bool{"ok": true}
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Canceled the file upload.",
				Reference: fileReference(fileID),
			}, nil
		}, fileUseCaseOptions("files_upload_cancel", usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			return s.uploadStatusProposal(ctx, ex, value.(fileGetInput), "Cancel file upload", "Marks the pending upload canceled and schedules temporary object cleanup.")
		}))...,
	)
	if err != nil {
		return nil, err
	}
	acknowledge, err := usecases.Define(
		fileMeta("files_upload_acknowledge", "Acknowledge file upload", "Record that the creator saw the terminal outcome of an authorized browser upload operation.", usecases.RiskWrite, createPermissions, uiOnly),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[map[string]bool], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[map[string]bool]{}, err
			}
			if err := s.AcknowledgeBrowserOperation(ctx, ex.Actor, ex.WorkspaceID, fileID); err != nil {
				return usecases.Reply[map[string]bool]{}, fileUseCaseError(err)
			}
			return usecases.Reply[map[string]bool]{
				Data:      map[string]bool{"ok": true},
				Summary:   "Acknowledged the file upload outcome.",
				Reference: fileReference(fileID),
			}, nil
		},
		fileAPIRoutes("files_upload_acknowledge")...,
	)
	if err != nil {
		return nil, err
	}
	copyFile, err := usecases.Define(
		fileMeta("files_copy", "Copy file", "Copy one authorized file into a separate workspace file using a caller-generated operation identity.", usecases.RiskWrite, createPermissions, uiAPIAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileCopyInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			file, err := s.Copy(ctx, ex.Actor, ex.WorkspaceID, fileID, input.OperationID, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			var data any = fileReadViewOf(file, 0)
			switch ex.Surface {
			case usecases.SurfaceAPI:
				data = s.apiFileUploadResponse(file)
			case usecases.SurfacePrivateUI:
				switch file.Status {
				case Ready:
					data = fileUICopyResultView{Status: "ready", ID: file.ID.String(), Name: file.OriginalName}
				case Failed:
					data = fileUICopyResultView{Status: "failed", ID: file.ID.String(), Name: file.OriginalName}
				default:
					data = fileUICopyResultView{Status: "pending", ID: file.ID.String(), Name: file.OriginalName, OperationID: input.OperationID}
				}
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Copied file " + file.OriginalName + ".",
				Reference: fileReference(file.ID),
			}, nil
		}, fileUseCaseOptions("files_copy", usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(fileCopyInput)
			return s.sourceFileProposal(ctx, ex, input.FileID, input, "Copy file", "Creates a separate logical file from the current ready source content.")
		}))...,
	)
	if err != nil {
		return nil, err
	}
	versions, err := usecases.Define(
		fileMeta("files_versions_list", "List file versions", "List the ready versions for one authorized workspace file, newest first. Does not return file content.", usecases.RiskRead, readPermissions, allReadSurfaces),
		func(ctx context.Context, ex usecases.Execution, input fileVersionsInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			items, err := s.Versions(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			if ex.Surface == usecases.SurfaceAPI {
				if items == nil {
					items = []FileVersion{}
				}
				return usecases.Reply[any]{
					Data:      map[string]any{"versions": items},
					Summary:   fmt.Sprintf("Listed %d ready version(s).", len(items)),
					Reference: fileReference(fileID),
				}, nil
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				file, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, fileID)
				if err != nil {
					return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, true)
				}
				operationID, recovery, err := s.uploadContext(ctx, ex)
				if err != nil {
					return usecases.Reply[any]{}, err
				}
				return usecases.Reply[any]{
					Data: fileVersionsView{
						WorkspaceID: int64(ex.WorkspaceID), FileID: fileID.String(), Name: file.OriginalName, Size: file.Size,
						CanUpload: ex.Actor.Permissions["files:create"], OperationID: operationID, Recovery: recovery, Versions: items,
					},
					Summary:   fmt.Sprintf("Listed %d ready version(s).", len(items)),
					Reference: fileReference(fileID),
				}, nil
			}
			views := make([]fileVersionView, 0, len(items))
			for _, item := range items {
				views = append(views, fileVersionView{
					ID: item.ID.String(), VersionNumber: item.VersionNumber, Name: item.OriginalName, Size: item.Size,
				})
			}
			return usecases.Reply[any]{
				Data:      views,
				Summary:   fmt.Sprintf("Listed %d ready version(s).", len(views)),
				Reference: fileReference(fileID),
			}, nil
		},
		fileAPIRoutes("files_versions_list")...,
	)
	if err != nil {
		return nil, err
	}
	versionUpload, err := usecases.Define(
		fileMeta("files_version_upload", "Upload file version", "Reserve a retained new version of an authorized file using a declared JSON initiation or a streamed browser upload.", usecases.RiskWrite, createPermissions, uiAPIAssistant),
		func(ctx context.Context, ex usecases.Execution, input fileVersionUploadInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				if ex.Surface == usecases.SurfacePrivateUI {
					return usecases.Reply[any]{}, fileUIDownloadError(err)
				}
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			route := fileRouteFromContext(ctx)
			if ex.Surface == usecases.SurfacePrivateUI && route.Transfer != nil && route.Transfer.Multipart {
				return s.uploadBrowserReply(ctx, ex, route.Transfer, fileID)
			}
			file, err := s.InitiateVersion(ctx, ex.Actor, ex.WorkspaceID, fileID, InitiateInput{
				OriginalName: input.OriginalName, Size: input.Size, ContentType: input.ContentType, OperationID: input.OperationID,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			data := any(fileReadViewOf(file, 0))
			if ex.Surface == usecases.SurfaceAPI {
				data = s.apiFileUploadResponse(file)
			}
			return usecases.Reply[any]{
				Data:      data,
				Summary:   "Initiated a new version of " + file.OriginalName + ".",
				Reference: fileReference(file.ID),
			}, nil
		}, fileUseCaseOptions("files_version_upload", usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(fileVersionUploadInput)
			return s.sourceFileProposal(ctx, ex, input.FileID, input, "Upload new version of", "Reserves a retained new version of an existing file; source content is unchanged.")
		}))...,
	)
	if err != nil {
		return nil, err
	}
	exportGet, err := usecases.Define(
		fileMeta("files_export_get", "List files for export", "List one bounded owner-export page of ready workspace files, including retained versions.", usecases.RiskRead, exportPermissions, uiOnly),
		func(ctx context.Context, ex usecases.Execution, input fileExportInput) (usecases.Reply[fileExportView], error) {
			page := input.Page
			if page == 0 {
				page = 1
			}
			result, err := s.ListOwnerExportPage(ctx, ex.Actor, ex.WorkspaceID, ListInput{Limit: 50, Page: page, Sort: "created_at"})
			if err != nil {
				return usecases.Reply[fileExportView]{}, fileUseCaseError(err)
			}
			files := make([]fileExportEntryView, 0, len(result.Files))
			for _, file := range result.Files {
				files = append(files, fileExportEntryView{
					ID: file.ID.String(), VersionNumber: file.VersionNumber, OriginalName: file.OriginalName, Size: file.Size,
				})
			}
			return usecases.Reply[fileExportView]{
				Data:    fileExportView{Files: files, Page: result.Page, Total: result.Total},
				Summary: fmt.Sprintf("Listed %d of %d file(s) for export.", len(files), result.Total),
			}, nil
		},
		fileAPIRoutes("files_export_get")...,
	)
	if err != nil {
		return nil, err
	}
	uploadContent, err := usecases.Define(
		fileMeta("files_upload_content", "Upload file content", "Stream the declared bytes of a pending authorized workspace file upload.", usecases.RiskWrite, createPermissions, []usecases.Surface{usecases.SurfaceAPI}),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[any], error) {
			fileID, err := parseUseCaseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, true)
			}
			route := fileRouteFromContext(ctx)
			if route.Transfer == nil || route.Transfer.Stream == nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, ErrInvalidInput, false)
			}
			file, err := s.PutContent(ctx, ex.Actor, ex.WorkspaceID, fileID, route.Transfer.Stream, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, fileAPISurfaceError(ex.Surface, err, false)
			}
			return s.uploadContentReply(ctx, ex, file), nil
		},
		fileAPIRoutes("files_upload_content")...,
	)
	if err != nil {
		return nil, err
	}
	contentDownload, err := usecases.Define(
		fileMeta("files_content_download", "Download file content", "Stream the retained content of one authorized workspace file.", usecases.RiskRead, readPermissions, []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI}),
		func(ctx context.Context, ex usecases.Execution, input fileContentDownloadInput) (usecases.Reply[any], error) {
			return s.contentDownload(ctx, ex, input)
		},
		fileAPIRoutes("files_content_download")...,
	)
	if err != nil {
		return nil, err
	}
	versionDownload, err := usecases.Define(
		fileMeta("files_version_download", "Download file version", "Stream one retained ready version belonging to an authorized workspace file.", usecases.RiskRead, readPermissions, uiOnly),
		func(ctx context.Context, ex usecases.Execution, input fileVersionDownloadInput) (usecases.Reply[any], error) {
			return s.versionDownload(ctx, ex, input)
		},
		fileAPIRoutes("files_version_download")...,
	)
	if err != nil {
		return nil, err
	}
	exportDownload, err := usecases.Define(
		fileMeta("files_export_download", "Download exported file", "Stream one retained file version for an authorized owner export.", usecases.RiskRead, exportPermissions, uiOnly),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[any], error) {
			return s.exportDownload(ctx, ex, input)
		},
		fileAPIRoutes("files_export_download")...,
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{
		list, get, create, initiate, complete, status, cancel, acknowledge, copyFile, versions, versionUpload, exportGet,
		uploadContent, contentDownload, versionDownload, exportDownload,
	}, nil
}

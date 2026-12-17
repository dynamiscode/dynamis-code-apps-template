package files

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type fileGetInput struct {
	FileID string `json:"fileId"`
}

type fileVersionsInput struct {
	FileID string `json:"fileId"`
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

func fileReadMeta(id, title, description string) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{"files:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant},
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

// UseCases registers read-only file metadata actions on the shared registry.
// File content is never returned through assistant or MCP tools.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("file use cases require the files service")
	}
	get, err := usecases.Define(
		fileReadMeta("files_get_v1", "Read file metadata", "Read metadata and the current ready version count for one authorized workspace file. Does not return file content."),
		func(ctx context.Context, ex usecases.Execution, input fileGetInput) (usecases.Reply[fileReadView], error) {
			fileID, err := ParseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[fileReadView]{}, fmt.Errorf("%w: fileId is invalid", usecases.ErrInvalidInput)
			}
			file, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[fileReadView]{}, fileUseCaseError(err)
			}
			versions, err := s.Versions(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[fileReadView]{}, fileUseCaseError(err)
			}
			return usecases.Reply[fileReadView]{
				Data:      fileReadViewOf(file, len(versions)),
				Summary:   "Read file metadata for " + file.OriginalName + ".",
				Reference: &usecases.Reference{Type: "file", ID: file.ID.String()},
			}, nil
		},
	)
	if err != nil {
		return nil, err
	}
	versions, err := usecases.Define(
		fileReadMeta("files_versions_list_v1", "List file versions", "List the ready versions for one authorized workspace file, newest first. Does not return file content."),
		func(ctx context.Context, ex usecases.Execution, input fileVersionsInput) (usecases.Reply[[]fileVersionView], error) {
			fileID, err := ParseFileID(input.FileID)
			if err != nil {
				return usecases.Reply[[]fileVersionView]{}, fmt.Errorf("%w: fileId is invalid", usecases.ErrInvalidInput)
			}
			items, err := s.Versions(ctx, ex.Actor, ex.WorkspaceID, fileID)
			if err != nil {
				return usecases.Reply[[]fileVersionView]{}, fileUseCaseError(err)
			}
			views := make([]fileVersionView, 0, len(items))
			for _, item := range items {
				views = append(views, fileVersionView{
					ID: item.ID.String(), VersionNumber: item.VersionNumber, Name: item.OriginalName, Size: item.Size,
				})
			}
			return usecases.Reply[[]fileVersionView]{
				Data:      views,
				Summary:   fmt.Sprintf("Listed %d ready version(s).", len(views)),
				Reference: &usecases.Reference{Type: "file", ID: input.FileID},
			}, nil
		},
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{get, versions}, nil
}

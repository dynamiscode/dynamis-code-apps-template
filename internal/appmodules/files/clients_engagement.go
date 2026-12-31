package files

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// AttachEngagement enables agreement-file links only when both Clients and Files are selected.
func AttachEngagement(engagementService *engagement.Service, fileService *appfiles.Service) {
	engagementService.SetAgreementFileLookup(func(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, fileID string) (int64, error) {
		key, err := id.DecodeKey(id.TypeFile, fileID)
		if err != nil {
			return 0, engagement.ErrInvalidInput
		}
		if _, err := fileService.GetInTx(ctx, tx, workspaceID, appfiles.FileID(key)); errors.Is(err, appfiles.ErrNotFound) {
			return 0, engagement.ErrInvalidInput
		} else if err != nil {
			return 0, err
		}
		return key, nil
	})
	engagementService.SetAgreementFileList(func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, number int) (engagement.AgreementFilePage, error) {
		input := appfiles.ListInput{Limit: 100, Page: number, Sort: "original_name"}
		page, err := fileService.ListPage(ctx, actor, workspaceID, input)
		if err == nil && page.Page > max(1, (page.Total+99)/100) {
			input.Page = max(1, (page.Total+99)/100)
			page, err = fileService.ListPage(ctx, actor, workspaceID, input)
		}
		if err != nil {
			return engagement.AgreementFilePage{}, err
		}
		options := make([]engagement.AgreementFileOption, len(page.Files))
		for i, file := range page.Files {
			options[i] = engagement.AgreementFileOption{ID: file.ID.String(), Name: file.OriginalName}
		}
		return engagement.AgreementFilePage{Files: options, Page: page.Page, Total: page.Total}, nil
	})
}

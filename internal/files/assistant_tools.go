package files

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

// AssistantTools returns the read-only files list use case available to the
// optional AI capability. It calls the same list service and shared route
// query validation as the files screen and never returns file content or
// storage keys.
func (s *Service) AssistantTools() []workspacetools.Tool {
	return []workspacetools.Tool{
		{
			Name: "files_list_v1", Title: "List files",
			Description: "List one bounded page of authorized workspace files using the same query parameters as the files screen (q, mime, min_size, max_size, sort, match, page, limit).",
			Permission:  identity.Permission("files:read"), Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"query": map[string]any{"type": "string", "maxLength": 2048},
			}),
			Execute: s.assistantListFiles,
		},
	}
}

func (s *Service) assistantListFiles(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	values, err := url.ParseQuery(strings.TrimSpace(args.Query))
	if err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	parsed, err := ParseListQuery(values)
	if err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	if parsed.Input.Limit > 20 {
		parsed.Input.Limit = 20
	}
	page, err := s.ListPage(ctx, actor, workspaceID, parsed.Input)
	if err != nil {
		if err == ErrInvalidInput {
			return workspacetools.Result{}, workspacetools.ErrInvalidArguments
		}
		return workspacetools.Result{}, err
	}
	entries := make([]map[string]any, 0, len(page.Files))
	for _, file := range page.Files {
		mimeType := "application/octet-stream"
		if file.DetectedMIME != nil && *file.DetectedMIME != "" {
			mimeType = *file.DetectedMIME
		}
		entries = append(entries, map[string]any{
			"id": file.ID.String(), "name": file.OriginalName, "size": file.Size, "mime": mimeType,
			"createdAt": file.CreatedAt.UTC().Format(time.RFC3339), "updatedAt": file.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return workspacetools.Result{
		Output:  map[string]any{"files": entries, "total": page.Total, "page": parsed.Input.Page, "limit": parsed.Input.Limit},
		Summary: fmt.Sprintf("Listed %d of %d file(s).", len(entries), page.Total),
	}, nil
}

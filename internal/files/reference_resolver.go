package files

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/identity"
)

const referenceSampleLimit = 5

// RegisterAssistantReferences registers the file record and file list
// reference handlers with the assistant reference resolver.
func (s *Service) RegisterAssistantReferences(resolver *assistantrefs.Resolver) {
	resolver.RegisterRecord(assistantrefs.TypeFile, s.resolveAssistantFileReference)
	resolver.RegisterList(assistantrefs.TypeFiles, s.resolveAssistantFilesListReference)
}

func (s *Service) resolveAssistantFileReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, rawID string) (string, string, json.RawMessage, bool) {
	fileID := ParseFileIDOrZero(rawID)
	if fileID == 0 {
		return "", "", nil, false
	}
	file, err := s.Get(ctx, actor, workspaceID, fileID)
	if err != nil {
		return "", "", nil, false
	}
	label := strings.TrimSpace(file.OriginalName)
	if label == "" {
		label = "File"
	}
	mimeType := "application/octet-stream"
	if file.DetectedMIME != nil && *file.DetectedMIME != "" {
		mimeType = *file.DetectedMIME
	}
	contextJSON, _ := json.Marshal(map[string]any{
		"recordType": "file", "id": file.ID.String(), "label": label, "mime": mimeType, "size": file.Size,
	})
	return label, "File · " + mimeType, contextJSON, true
}

func assistantDescribeFiles(input ListInput) string {
	parts := []string{}
	if search := strings.TrimSpace(input.Search); search != "" {
		parts = append(parts, fmt.Sprintf("search “%s”", assistantrefs.Truncate(search, 40)))
	}
	if input.MIME != "" {
		parts = append(parts, "type "+assistantrefs.Truncate(input.MIME, 40))
	}
	if input.MinSize != nil || input.MaxSize != nil {
		switch {
		case input.MinSize != nil && input.MaxSize != nil:
			parts = append(parts, fmt.Sprintf("size %d–%d bytes", *input.MinSize, *input.MaxSize))
		case input.MinSize != nil:
			parts = append(parts, fmt.Sprintf("size at least %d bytes", *input.MinSize))
		default:
			parts = append(parts, fmt.Sprintf("size at most %d bytes", *input.MaxSize))
		}
	}
	if input.Match == "any" && (input.MIME != "" || input.MinSize != nil || input.MaxSize != nil) {
		parts = append(parts, "match any")
	}
	if input.Sort != "" {
		direction := "asc"
		if input.Descending {
			direction = "desc"
		}
		parts = append(parts, fmt.Sprintf("sort %s %s", input.Sort, direction))
	}
	if len(parts) == 0 {
		return "Files · all"
	}
	return assistantrefs.Truncate("Files · "+strings.Join(parts, " · "), 200)
}

func (s *Service) resolveAssistantFilesListReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, values url.Values) (string, string, string, json.RawMessage, bool) {
	parsed, err := ParseListQuery(values)
	if err != nil {
		return "", "", "", nil, false
	}
	parsed.Input.Page = 1
	parsed.Input.Limit = referenceSampleLimit
	page, err := s.ListPage(ctx, actor, workspaceID, parsed.Input)
	if err != nil {
		return "", "", "", nil, false
	}
	sample := make([]map[string]any, 0, len(page.Files))
	for _, file := range page.Files {
		mimeType := "application/octet-stream"
		if file.DetectedMIME != nil && *file.DetectedMIME != "" {
			mimeType = *file.DetectedMIME
		}
		sample = append(sample, map[string]any{"id": file.ID.String(), "name": file.OriginalName, "mime": mimeType, "size": file.Size})
	}
	query := EncodeListQuery(parsed.Input)
	contextJSON, _ := json.Marshal(map[string]any{"query": query, "total": page.Total, "sample": sample})
	return assistantDescribeFiles(parsed.Input), assistantrefs.MatchSummary(page.Total, "file", "files"), query, contextJSON, true
}

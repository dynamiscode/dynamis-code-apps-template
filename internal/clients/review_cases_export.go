package clients

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// ReviewCasesExportSource contributes review cases independently of other client records.
type ReviewCasesExportSource struct{ *Service }

// ExportSection adds cases and their referenced timeline entries to the bounded export.
func (s ReviewCasesExportSource) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (map[string]any, int, error) {
	casesPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "review_cases:read")
	if errors.Is(err, identity.ErrForbidden) {
		casesPlan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, "review_cases:read")
	}
	if errors.Is(err, identity.ErrForbidden) && actor.Role == identity.Owner {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	clientsPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	if errors.Is(err, identity.ErrForbidden) {
		clientsPlan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	}
	if errors.Is(err, identity.ErrForbidden) && actor.Role == identity.Owner {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	clientSQL, clientArgs := clientPredicate(clientsPlan)
	var alternatives []string
	var caseArgs []any
	for _, grant := range casesPlan.Grants {
		if len(grant) == 0 {
			alternatives = []string{"1 = 1"}
			caseArgs = nil
			break
		}
		valid := true
		for _, condition := range grant {
			if condition != identity.RoleConditionAssignedToCurrentMember {
				valid = false
			}
		}
		if valid {
			alternatives = append(alternatives, "c.assignee_id = ?")
			caseArgs = append(caseArgs, casesPlan.UserID)
		}
	}
	if len(alternatives) == 0 {
		return nil, 0, identity.ErrForbidden
	}
	query := `SELECT c.id FROM review_cases c WHERE c.workspace_id = ? AND c.client_id IN (SELECT id FROM clients WHERE workspace_id = ? AND ` + clientSQL + `) AND (` + strings.Join(alternatives, " OR ") + `) ORDER BY c.id LIMIT ?`
	args := []any{workspaceID, workspaceID}
	args = append(args, clientArgs...)
	args = append(args, caseArgs...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return nil, 0, err
	}
	var ids []ReviewCaseID
	for rows.Next() {
		var key ReviewCaseID
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return nil, 0, err
		}
		ids = append(ids, key)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	result := make([]ReviewCase, 0, len(ids))
	sources := []TimelineEntry{}
	seen := map[TimelineEntryID]bool{}
	count := 0
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	for _, key := range ids {
		if count >= limit {
			return nil, count, nil
		}
		value, err := s.reviewCaseInTx(ctx, tx, actor, workspaceID, key, "review_cases:read")
		if err != nil {
			return nil, 0, err
		}
		result = append(result, value)
		count++
		if value.ResolvedAt != "" {
			count++
		}
		for sourceID := value.SourceID; sourceID != nil && !seen[*sourceID]; {
			if count >= limit {
				return nil, count, nil
			}
			var source TimelineEntry
			var author, corrects sql.NullInt64
			var created string
			err = s.queryRow(ctx, tx, `SELECT id, client_id, author_id, entry_type, channel, text, corrects_id, created_at FROM client_timeline_entries WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, value.ClientID, *sourceID).Scan(&source.ID, &source.ClientID, &author, &source.Type, &source.Channel, &source.Text, &corrects, &created)
			if err != nil {
				return nil, 0, err
			}
			if author.Valid && (readMembers || author.Int64 == int64(actor.UserID)) {
				user := identity.UserID(author.Int64)
				source.AuthorID = &user
			}
			if corrects.Valid {
				id := TimelineEntryID(corrects.Int64)
				source.CorrectsID = &id
			}
			source.CreatedAt, err = parseTime(created)
			if err != nil {
				return nil, 0, err
			}
			sources = append(sources, source)
			seen[*sourceID] = true
			sourceID = source.CorrectsID
			count++
		}
	}
	return map[string]any{"reviewCases": result, "reviewCaseSources": sources}, count, nil
}

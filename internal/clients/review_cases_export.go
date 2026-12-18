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
		value, err := s.exportCaseInTx(ctx, tx, actor, workspaceID, key, casesPlan, clientsPlan, readMembers)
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

// exportCaseInTx reads one selected case using the owner-recovery-aware plans
// already computed for the export, so a restricted feature cannot re-deny it.
func (s ReviewCasesExportSource) exportCaseInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, key ReviewCaseID, casesPlan, clientsPlan identity.ResourceAccessPlan, readMembers bool) (ReviewCase, error) {
	var value ReviewCase
	var assignee, source, creator, resolver, clientCreator sql.NullInt64
	var resolution, resolvedAt sql.NullString
	err := s.queryRow(ctx, tx, `SELECT c.id, c.client_id, c.assignee_id, c.source_timeline_entry_id, c.created_by_user_id, c.reason, c.next_action, c.created_at, r.actor_user_id, r.note, r.created_at, (SELECT created_by_user_id FROM clients WHERE workspace_id = c.workspace_id AND id = c.client_id) FROM review_cases c LEFT JOIN review_case_resolutions r ON r.case_id = c.id AND r.workspace_id = c.workspace_id WHERE c.workspace_id = ? AND c.id = ?`, workspaceID, key).Scan(&value.ID, &value.ClientID, &assignee, &source, &creator, &value.Reason, &value.NextAction, &value.CreatedAt, &resolver, &resolution, &resolvedAt, &clientCreator)
	if errors.Is(err, sql.ErrNoRows) {
		return ReviewCase{}, ErrNotFound
	}
	if err != nil {
		return ReviewCase{}, err
	}
	if assignee.Valid {
		value.AssigneeID = identity.UserID(assignee.Int64)
	}
	if !casesPlan.Allows(identity.ResourceAttributes{AssignedTo: value.AssigneeID}) {
		return ReviewCase{}, ErrNotFound
	}
	if !clientsPlan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(clientCreator.Int64)}) {
		return ReviewCase{}, ErrNotFound
	}
	if source.Valid {
		sourceID := TimelineEntryID(source.Int64)
		value.SourceID = &sourceID
	}
	if resolution.Valid {
		value.Resolution = resolution.String
	}
	if resolvedAt.Valid {
		value.ResolvedAt = resolvedAt.String
	}
	if !readMembers && value.AssigneeID != actor.UserID {
		value.AssigneeID = 0
	}
	if creator.Valid && (readMembers || creator.Int64 == int64(actor.UserID)) {
		user := identity.UserID(creator.Int64)
		value.CreatedByID = &user
	}
	if resolver.Valid && (readMembers || resolver.Int64 == int64(actor.UserID)) {
		user := identity.UserID(resolver.Int64)
		value.ResolvedByID = &user
	}
	return value, nil
}

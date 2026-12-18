package replysources

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type ReplySourceExport struct{ Service *Service }

type replySourceExportRecord struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Question   string          `json:"question"`
	Answer     string          `json:"answer"`
	EntryID    *CatalogEntryID `json:"entryId,omitempty"`
	PriceID    *CatalogPriceID `json:"priceId,omitempty"`
	Revision   int64           `json:"revision"`
	ArchivedAt *string         `json:"archivedAt,omitempty"`
}

type replySourceApprovalExportRecord struct {
	ID            string           `json:"id"`
	SourceID      string           `json:"sourceId"`
	Revision      int64            `json:"revision"`
	EntryRevision *int64           `json:"entryRevision,omitempty"`
	PriceRevision *int64           `json:"priceRevision,omitempty"`
	Content       string           `json:"content"`
	Actor         *identity.UserID `json:"actor,omitempty"`
	ApprovedAt    string           `json:"approvedAt"`
}

func (source ReplySourceExport) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	s := source.Service
	if err := s.replySourceAuthorize(ctx, tx, actor, workspace); err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, kind, question, answer, catalog_entry_id, catalog_price_id, revision, archived_at FROM reply_sources WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	sources := []replySourceExportRecord{}
	for rows.Next() {
		var key int64
		var record replySourceExportRecord
		if err := rows.Scan(&key, &record.Kind, &record.Question, &record.Answer, &record.EntryID, &record.PriceID, &record.Revision, &record.ArchivedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		record.ID = id.EncodeKey(id.TypeReplySource, key)
		sources = append(sources, record)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for _, record := range sources {
		if err := s.replySourceFactAccess(ctx, tx, actor, workspace, record.Kind); err != nil {
			return nil, 0, err
		}
	}
	count := len(sources)
	if count >= limit {
		return nil, count, nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, source_id, source_revision, catalog_entry_revision, catalog_price_revision, content, actor_user_id, approved_at FROM reply_source_approvals WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	approvals := []replySourceApprovalExportRecord{}
	for rows.Next() {
		var key, sourceID int64
		var record replySourceApprovalExportRecord
		if err := rows.Scan(&key, &sourceID, &record.Revision, &record.EntryRevision, &record.PriceRevision, &record.Content, &record.Actor, &record.ApprovedAt); err != nil {
			return nil, 0, err
		}
		record.ID = id.EncodeKey(id.TypeReplySourceApproval, key)
		record.SourceID = id.EncodeKey(id.TypeReplySource, sourceID)
		approvals = append(approvals, record)
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for _, approval := range approvals {
		kind := "answer"
		if approval.EntryRevision != nil {
			kind = "catalog_entry"
		}
		if approval.PriceRevision != nil {
			kind = "catalog_price"
		}
		if err := s.replySourceFactAccess(ctx, tx, actor, workspace, kind); err != nil {
			return nil, 0, err
		}
	}
	return map[string]any{"replySources": sources, "replySourceApprovals": approvals}, count, nil
}

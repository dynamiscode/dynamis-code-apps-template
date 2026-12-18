package replysources

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) ListReplySources(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]ReplySource, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.replySourceAuthorize(ctx, tx, actor, workspace); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM reply_sources WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	sources := make([]ReplySource, 0, len(ids))
	for _, id := range ids {
		source, err := s.replySourceInTx(ctx, tx, actor, workspace, id)
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return sources, nil
}

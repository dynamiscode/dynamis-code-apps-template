package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type accountRevision struct {
	AccountID AccountID       `json:"accountId"`
	Revision  int64           `json:"revision"`
	Name      string          `json:"name"`
	Archived  bool            `json:"archived"`
	CreatedBy identity.UserID `json:"createdBy"`
	CreatedAt string          `json:"createdAt"`
}

func (s *Service) exportAccounts(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if err := s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); errors.Is(err, identity.ErrForbidden) {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	for _, permission := range []identity.Permission{"currencies:read", "members:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return nil, 0, err
		}
	}
	if err := requireKnownSources(ctx, tx, workspace, 0); err != nil {
		return nil, 0, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return nil, 0, err
	}
	accounts := []Account{}
	movements := []Movement{}
	revisions := []accountRevision{}
	rows, err := tx.QueryContext(ctx, `SELECT `+accountFields+` FROM finance_accounts a WHERE a.workspace_id = $1 ORDER BY a.id LIMIT $2`, workspace, limit, today)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		value, err := scanAccount(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		accounts = append(accounts, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(accounts) >= limit {
		return nil, len(accounts), nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, account_id, amount_minor, effective_on, source_type, source_id, created_by, created_at FROM finance_account_movements WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit-len(accounts))
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value Movement
		if err := rows.Scan(&value.ID, &value.AccountID, &value.AmountMinor, &value.EffectiveOn, &value.SourceType, &value.SourceID, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		movements = append(movements, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(accounts)+len(movements) >= limit {
		return nil, len(accounts) + len(movements), nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT account_id, revision, name, archived, created_by, created_at FROM finance_account_revisions WHERE workspace_id = $1 ORDER BY account_id, revision LIMIT $2`, workspace, limit-len(accounts)-len(movements))
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value accountRevision
		if err := rows.Scan(&value.AccountID, &value.Revision, &value.Name, &value.Archived, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		revisions = append(revisions, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"financeAccounts": accounts, "financeAccountMovements": movements, "financeAccountRevisions": revisions}, len(accounts) + len(movements) + len(revisions), nil
}

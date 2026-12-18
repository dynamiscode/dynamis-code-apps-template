package transactions

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func linkedEntry(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry EntryID) (bool, error) {
	var linked bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM transactions_entry_links WHERE workspace_id = $1 AND entry_id = $2)`, workspace, entry).Scan(&linked)
	return linked, err
}

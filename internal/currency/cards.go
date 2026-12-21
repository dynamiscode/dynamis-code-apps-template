package currency

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) checkCardCurrencies(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, retained map[string]bool) error {
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "61100000-0000-4000-8000-000000000522").Scan(&installed); err != nil {
		return err
	}
	if !installed {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT currency FROM finance_cards WHERE workspace_id=$1`, workspace)
	if err != nil {
		return err
	}
	affected := false
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return err
		}
		if !retained[code] {
			affected = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !affected {
		return nil
	}
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND role IN ('owner','admin'))`, workspace, actor.UserID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return identity.ErrForbidden
	}
	return ErrInUse
}

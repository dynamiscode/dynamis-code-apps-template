package database

import (
	"context"
	"database/sql"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func backfillPresetProposalExpiry(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver) error {
	rows, err := tx.QueryContext(ctx, `SELECT p.id, p.created_at FROM managed_workspace_grant_proposals p JOIN management_preset_proposals s ON s.proposal_id = p.id`)
	if err != nil {
		return err
	}
	type proposal struct {
		id      int64
		created string
	}
	var proposals []proposal
	for rows.Next() {
		var item proposal
		if err := rows.Scan(&item.id, &item.created); err != nil {
			rows.Close()
			return err
		}
		proposals = append(proposals, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range proposals {
		created, err := time.Parse(time.RFC3339Nano, item.created)
		if err != nil {
			return err
		}
		expires := created.Add(7 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05.000000000Z")
		if _, err := tx.ExecContext(ctx, Rebind(driver, `UPDATE management_preset_proposals SET expires_at = ? WHERE proposal_id = ?`), expires, item.id); err != nil {
			return err
		}
	}
	return nil
}

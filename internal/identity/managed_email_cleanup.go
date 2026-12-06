package identity

import (
	"context"
	"database/sql"
	"errors"
)

// RemoveUnauthorizedManagedEmailInTx removes snapshots whose management chain no longer
// authorizes connections. The caller must hold the managed grant graph lock and commit
// the relationship change and cleanup in the same transaction.
func (s *Service) RemoveUnauthorizedManagedEmailInTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT workspace_id, managing_workspace_id FROM managed_email_connections`)
	if err != nil {
		return err
	}
	type pair struct{ target, manager WorkspaceID }
	var snapshots []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.target, &p.manager); err != nil {
			rows.Close()
			return err
		}
		snapshots = append(snapshots, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, p := range snapshots {
		err := s.managedWorkspaceAuthority(ctx, tx, p.manager, p.target, ManagementConnections)
		if errors.Is(err, ErrForbidden) {
			if _, err := s.exec(ctx, tx, `DELETE FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, p.target, p.manager); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

package identity

import (
	"context"
	"database/sql"
	"errors"
)

// RemoveUnauthorizedManagedEmailInTx removes unauthorized snapshots under the
// graph lock. The result means a workspace needs its instance fallback checked.
// It never discloses affected workspace identities or counts.
func (s *Service) RemoveUnauthorizedManagedEmailInTx(ctx context.Context, tx *sql.Tx) (bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT c.workspace_id, c.managing_workspace_id FROM managed_email_connections c WHERE NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = c.workspace_id)`)
	if err != nil {
		return false, err
	}
	type pair struct{ target, manager WorkspaceID }
	var snapshots []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.target, &p.manager); err != nil {
			rows.Close()
			return false, err
		}
		snapshots = append(snapshots, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	affected := map[WorkspaceID]bool{}
	for _, p := range snapshots {
		err := s.managedWorkspaceAuthority(ctx, tx, p.manager, p.target, ManagementConnections)
		if errors.Is(err, ErrForbidden) {
			if _, err := s.exec(ctx, tx, `DELETE FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, p.target, p.manager); err != nil {
				return false, err
			}
			affected[p.target] = true
		} else if err != nil {
			return false, err
		}
	}
	needsFallbackCheck := false
	for target := range affected {
		var remaining int
		if err := s.queryRow(ctx, tx, `SELECT (SELECT COUNT(*) FROM managed_email_connections WHERE workspace_id = ?) + (SELECT COUNT(*) FROM workspace_email_settings WHERE workspace_id = ?)`, target, target).Scan(&remaining); err != nil {
			return false, err
		}
		if remaining != 0 {
			continue
		}
		needsFallbackCheck = true
		owners, err := tx.QueryContext(ctx, s.bind(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`), target, Owner)
		if err != nil {
			return false, err
		}
		var recipients []UserID
		for owners.Next() {
			var recipient UserID
			if err := owners.Scan(&recipient); err != nil {
				owners.Close()
				return false, err
			}
			recipients = append(recipients, recipient)
		}
		if err := owners.Err(); err != nil {
			owners.Close()
			return false, err
		}
		if err := owners.Close(); err != nil {
			return false, err
		}
		for _, recipient := range recipients {
			s.managedEmailFallbackNoticeInTx(ctx, tx, recipient, target, false)
		}
	}
	return needsFallbackCheck, nil
}

func (s *Service) managedEmailFallbackNoticeInTx(ctx context.Context, tx *sql.Tx, recipient UserID, workspace WorkspaceID, manager bool) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT managed_email_notice`); err != nil {
		return
	}
	body := "A managed email connection ended. Check that an instance default is configured, or configure a workspace sender before sending invitations."
	if manager {
		body = "One or more affected workspaces may need an email sender. Ask their owners to check their connection or the instance default."
	}
	_, err := s.CreateNotificationInTx(ctx, tx, Principal{AuthMethod: "system"}, NotificationInput{
		RecipientUserID: recipient, WorkspaceID: workspace, NotificationType: "managed_email",
		Title: "Check workspace email",
		Body:  body,
	}, AuditContext{})
	if err != nil {
		_, _ = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT managed_email_notice`)
	}
	_, _ = tx.ExecContext(ctx, `RELEASE SAVEPOINT managed_email_notice`)
}

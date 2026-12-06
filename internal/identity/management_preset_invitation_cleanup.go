package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (s *Service) cleanupPresetInvitationReviewsInTx(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_reviews WHERE expires_at <= ? OR NOT EXISTS (SELECT 1 FROM workspace_members m WHERE m.id = actor_member_id AND m.workspace_id = managing_workspace_id AND m.user_id = actor_user_id AND m.management_role_revision = actor_role_revision AND m.role IN ('owner', 'admin'))`, timestamp(now)); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT secret_hash, managing_workspace_id, authority_snapshot, source_updated_at FROM management_preset_invitation_reviews`))
	if err != nil {
		return err
	}
	type review struct {
		hash, authority, source string
		workspace               WorkspaceID
	}
	var reviews []review
	for rows.Next() {
		var item review
		if err := rows.Scan(&item.hash, &item.workspace, &item.authority, &item.source); err != nil {
			rows.Close()
			return err
		}
		reviews = append(reviews, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range reviews {
		authority, err := s.managementAuthoritySnapshot(ctx, tx, item.workspace)
		if err != nil {
			return err
		}
		stale := authority != item.authority
		if !stale && item.source != "" {
			var updated string
			err := s.queryRow(ctx, tx, `SELECT updated_at FROM workspace_email_settings WHERE workspace_id = ?`, item.workspace).Scan(&updated)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			stale = errors.Is(err, sql.ErrNoRows) || updated != item.source
		}
		if stale {
			if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_reviews WHERE secret_hash = ?`, item.hash); err != nil {
				return err
			}
		}
	}
	return nil
}

package identity

import (
	"context"
	"database/sql"
	"time"
)

func (s *Service) CleanupExpiredManagedWorkspaceInvitations(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now().UTC()
	if err := s.expirePresetProposalsInTx(ctx, tx, now); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`UPDATE managed_workspace_invitations SET secret_hash = NULL WHERE expires_at <= ? AND secret_hash IS NOT NULL RETURNING id, managing_workspace_id`), timestamp(now))
	if err != nil {
		return err
	}
	type expiredInvitation struct {
		id          int64
		workspaceID WorkspaceID
	}
	var expired []expiredInvitation
	for rows.Next() {
		var item expiredInvitation
		if err := rows.Scan(&item.id, &item.workspaceID); err != nil {
			rows.Close()
			return err
		}
		expired = append(expired, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, query := range []string{
		`DELETE FROM managed_workspace_invitation_handoffs WHERE expires_at <= ? OR invitation_id IN (SELECT id FROM managed_workspace_invitations WHERE expires_at <= ?)`,
		`DELETE FROM managed_workspace_invitation_verifications WHERE expires_at <= ? OR invitation_id IN (SELECT id FROM managed_workspace_invitations WHERE expires_at <= ?)`,
	} {
		if _, err := s.exec(ctx, tx, query, timestamp(now), timestamp(now)); err != nil {
			return err
		}
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_offers WHERE invitation_id IN (SELECT id FROM managed_workspace_invitations WHERE expires_at <= ?)`, timestamp(now)); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_reviews WHERE expires_at <= ?`, timestamp(now)); err != nil {
		return err
	}
	if err := s.cleanupPresetInvitationReviewsInTx(ctx, tx, now); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_grant_reviews WHERE expires_at <= ?`, timestamp(now)); err != nil {
		return err
	}
	for _, item := range expired {
		actor := Principal{WorkspaceID: item.workspaceID, AuthMethod: "system"}
		if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, item.id, "expired", AuditContext{}, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) NextManagedWorkspaceCredentialExpiry(ctx context.Context) (time.Time, error) {
	var next sql.NullString
	err := s.queryRow(ctx, s.db, `SELECT MIN(expires_at) FROM (
		SELECT expires_at FROM managed_workspace_invitations WHERE secret_hash IS NOT NULL
		UNION ALL SELECT expires_at FROM managed_workspace_invitation_handoffs
		UNION ALL SELECT expires_at FROM managed_workspace_invitation_verifications
		UNION ALL SELECT expires_at FROM managed_workspace_grant_reviews
		UNION ALL SELECT expires_at FROM management_preset_reviews
		UNION ALL SELECT expires_at FROM management_preset_proposals
		UNION ALL SELECT expires_at FROM management_preset_invitation_reviews
	) AS credentials`).Scan(&next)
	if err != nil || !next.Valid {
		return time.Time{}, err
	}
	return parseTimestamp(next.String)
}

package identity

import (
	"context"
	"database/sql"
	"time"
)

func (s *Service) expirePresetProposalsInTx(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT p.id, p.workspace_id, p.managing_workspace_id FROM managed_workspace_grant_proposals p JOIN management_preset_proposals s ON s.proposal_id = p.id WHERE p.resolved_at IS NULL AND s.expires_at <= ?`), timestamp(now))
	if err != nil {
		return err
	}
	type expiredProposal struct {
		id              int64
		target, manager WorkspaceID
	}
	var expired []expiredProposal
	for rows.Next() {
		var item expiredProposal
		if err := rows.Scan(&item.id, &item.target, &item.manager); err != nil {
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
	for _, item := range expired {
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET grants_revision = grants_revision + 1 WHERE workspace_id = ?`, item.target); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_grant_proposals SET resolved_at = ?, outcome = 'expired' WHERE id = ? AND resolved_at IS NULL`, timestamp(now), item.id); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_proposals WHERE proposal_id = ?`, item.id); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, AuditEvent{EventType: "managed_workspace.grants_expired", AuthMethod: "system", WorkspaceID: item.manager, TargetType: "workspace", TargetKey: int64(item.target), Action: "managed_workspace.grants_expired", Outcome: "success", CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

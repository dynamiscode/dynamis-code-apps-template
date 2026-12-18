package engagement

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type Agreement struct {
	Recorded bool   `json:"recorded"`
	FileID   string `json:"fileId"`
}

var ErrFilesUnavailable = errors.New("files capability unavailable")

func (s *Service) SetAgreement(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID ID, agreement Agreement, audit identity.AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return err
	}
	if err := s.authorizeEngagementInTx(ctx, tx, actor, workspaceID, engagementID, "engagements:update"); err != nil {
		return err
	}
	var fileID any
	if agreement.FileID != "" {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "files:read")
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return identity.ErrForbidden
		}
		if s.agreementFileLookup == nil {
			return ErrFilesUnavailable
		}
		key, err := s.agreementFileLookup(ctx, tx, workspaceID, agreement.FileID)
		if err != nil {
			return err
		}
		fileID = key
	}
	result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE engagements SET agreement_revision = agreement_revision + CASE WHEN agreement_recorded = ? AND COALESCE(agreement_file_id, 0) = COALESCE(?, CAST(0 AS BIGINT)) THEN 0 ELSE 1 END, agreement_recorded = ?, agreement_file_id = ? WHERE workspace_id = ? AND id = ?`), agreement.Recorded, fileID, agreement.Recorded, fileID, workspaceID, engagementID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotFound
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "engagement.agreement_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspaceID, TargetType: "engagement", TargetKey: int64(engagementID), Action: "engagement.agreement.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: time.Now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

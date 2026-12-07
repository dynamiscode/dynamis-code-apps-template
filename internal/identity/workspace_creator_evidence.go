package identity

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidCreatorEvidence = errors.New("invalid creator evidence")

// AttestWorkspaceCreator records an administrator's verified external evidence.
func (s *Service) AttestWorkspaceCreator(ctx context.Context, actor Principal, workspaceID WorkspaceID, creator UserID, reference string, attested bool, audit AuditContext) error {
	if !s.IsInstanceAdmin(ctx, actor.UserID) {
		return ErrForbidden
	}
	if err := s.RequireInstanceAdminMFA(ctx, actor.UserID, actor.AuthLevel); err != nil {
		return err
	}
	reference = strings.TrimSpace(reference)
	if !attested || workspaceID <= 0 || creator <= 0 || reference == "" || utf8.RuneCountInString(reference) > 500 || strings.IndexFunc(reference, unicode.IsControl) >= 0 {
		return ErrInvalidCreatorEvidence
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admin int
	if err := s.queryRow(ctx, tx, `SELECT 1 FROM instance_admins WHERE user_id = ?`, actor.UserID).Scan(&admin); err != nil {
		return ErrForbidden
	}
	result, err := s.exec(ctx, tx, `UPDATE workspaces SET name = name WHERE id = ?`, workspaceID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrNotFound
	}
	var old sql.NullInt64
	err = s.queryRow(ctx, tx, `SELECT creator_user_id FROM workspace_creator_attributions WHERE workspace_id = ?`, workspaceID).Scan(&old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if old.Valid {
		return ErrInvalidCreatorEvidence
	}
	result, err = s.exec(ctx, tx, `UPDATE users SET email = email WHERE id = ?`, creator)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrNotFound
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?) ON CONFLICT (workspace_id) DO UPDATE SET creator_user_id = excluded.creator_user_id WHERE workspace_creator_attributions.creator_user_id IS NULL`, workspaceID, creator); err != nil {
		return err
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_creator_evidence (workspace_id, creator_user_id, previous_creator_user_id, attested_by_user_id, reference, created_at) VALUES (?, ?, ?, ?, ?, ?)`, workspaceID, creator, old, actor.UserID, reference, timestamp(now)); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.creator_attribution.attested", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, TargetType: "workspace", TargetKey: int64(workspaceID), Action: "workspace.creator_attribution.attest", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"creator_user_id": int64(creator), "previous_creator_user_id": old}), CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}

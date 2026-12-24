package engagement

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type Labels struct {
	Singular string
	Plural   string
}

func validLabel(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= 100
}

func (s *Service) Labels(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (Labels, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return Labels{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, identity.WorkspaceRead); err != nil {
		return Labels{}, identity.ErrForbidden
	}
	labels, err := s.labelsInTx(ctx, tx, workspaceID)
	if err != nil {
		return Labels{}, err
	}
	if err := tx.Commit(); err != nil {
		return Labels{}, err
	}
	return labels, nil
}

func (s *Service) labelsInTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) (Labels, error) {
	var labels Labels
	err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT label, plural_label FROM engagement_labels WHERE workspace_id = ?`), workspaceID).Scan(&labels.Singular, &labels.Plural)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Labels{}, err
	}
	return labels, nil
}

func (s *Service) Label(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (string, error) {
	labels, err := s.Labels(ctx, actor, workspaceID)
	return labels.Singular, err
}

func (s *Service) SetLabel(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, label string, audit identity.AuditContext) error {
	label = strings.TrimSpace(label)
	if !validLabel(label) {
		return ErrInvalidInput
	}
	if label == "" {
		return s.SetLabels(ctx, actor, workspaceID, "", "", audit)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, identity.WorkspaceUpdate); err != nil {
		return identity.ErrForbidden
	}
	_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO engagement_labels (workspace_id, label) VALUES (?, ?) ON CONFLICT (workspace_id) DO UPDATE SET label = excluded.label`), workspaceID, label)
	if err != nil {
		return err
	}
	return s.auditLabelUpdate(ctx, tx, actor, workspaceID, audit)
}

func (s *Service) SetLabels(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, singular, plural string, audit identity.AuditContext) error {
	singular = strings.TrimSpace(singular)
	plural = strings.TrimSpace(plural)
	if !validLabel(singular) || !validLabel(plural) || (singular == "") != (plural == "") {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, identity.WorkspaceUpdate); err != nil {
		return identity.ErrForbidden
	}
	_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO engagement_labels (workspace_id, label, plural_label) VALUES (?, ?, ?) ON CONFLICT (workspace_id) DO UPDATE SET label = excluded.label, plural_label = excluded.plural_label`), workspaceID, singular, plural)
	if err != nil {
		return err
	}
	return s.auditLabelUpdate(ctx, tx, actor, workspaceID, audit)
}

func (s *Service) auditLabelUpdate(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, audit identity.AuditContext) error {
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "engagement_label.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID), Action: "engagement_label.update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: time.Now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type CollectionRevision struct {
	Revision   int64  `json:"revision"`
	ExpectedOn string `json:"expectedOn"`
	CreatedAt  string `json:"createdAt"`
	Author     string `json:"author,omitempty"`
}

type CollectionSchedule struct {
	ExpectedOn string               `json:"expectedOn"`
	Revision   int64                `json:"revision"`
	History    []CollectionRevision `json:"history"`
	CanUpdate  bool                 `json:"canUpdate"`
}

func (s *Service) collectionReceivable(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) (Receivable, error) {
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return Receivable{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return Receivable{}, err
	}
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, id), today)
	if err != nil {
		return Receivable{}, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return Receivable{}, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
	if err != nil {
		return Receivable{}, err
	}
	if !visible {
		return Receivable{}, identity.ErrNotFound
	}
	if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
		return Receivable{}, err
	}
	return r, nil
}

func (s *Service) GetCollectionSchedule(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) (CollectionSchedule, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CollectionSchedule{}, err
	}
	defer tx.Rollback()
	r, err := s.collectionReceivable(ctx, tx, actor, workspace, id)
	if err != nil {
		return CollectionSchedule{}, err
	}
	out := CollectionSchedule{History: []CollectionRevision{}}
	err = s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:update")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return out, err
	}
	out.CanUpdate = err == nil && r.Status != "canceled"
	memberErr := s.authorize(ctx, tx, actor, workspace, "members:read")
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		return out, memberErr
	}
	rows, err := tx.QueryContext(ctx, `SELECT h.revision,h.expected_on,h.created_at,COALESCE(u.email,'')
		FROM finance_receivable_collection_history h
		LEFT JOIN workspace_members m ON m.workspace_id=h.workspace_id AND m.user_id=h.created_by AND ($3 OR h.created_by=$4)
		LEFT JOIN users u ON u.id=m.user_id
		WHERE h.workspace_id=$1 AND h.receivable_id=$2 ORDER BY h.revision`, workspace, id, memberErr == nil, actor.UserID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v CollectionRevision
		if err := rows.Scan(&v.Revision, &v.ExpectedOn, &v.CreatedAt, &v.Author); err != nil {
			return out, err
		}
		out.History = append(out.History, v)
		out.Revision, out.ExpectedOn = v.Revision, v.ExpectedOn
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if err := rows.Close(); err != nil {
		return out, err
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Service) ScheduleCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, expectedOn string, revision int64, operationKey string) error {
	operationKey = strings.TrimSpace(operationKey)
	if id <= 0 || revision < 0 || !validReceivableDate(expectedOn) || operationKey == "" || !validText(operationKey, 200) {
		return ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		err := s.scheduleCollection(ctx, actor, workspace, id, expectedOn, revision, operationKey)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *Service) scheduleCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, expectedOn string, revision int64, operationKey string) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:update"); err != nil {
		return err
	}
	r, err := s.collectionReceivable(ctx, tx, actor, workspace, id)
	if err != nil {
		return err
	}
	var prevID ReceivableID
	var prevRevision int64
	var prevDate string
	var prevActor identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT receivable_id,revision,expected_on,created_by FROM finance_receivable_collection_history WHERE workspace_id=$1 AND operation_key=$2`, workspace, operationKey).Scan(&prevID, &prevRevision, &prevDate, &prevActor)
	if err == nil {
		if prevID != id || prevRevision != revision+1 || prevDate != expectedOn || prevActor != actor.UserID {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if expectedOn < r.IssueOn {
		return ErrInvalidInput
	}
	if r.Status == "canceled" {
		return ErrConflict
	}
	// Lock the receivable alongside correction and receipt transactions.
	result, err := tx.ExecContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 AND revision=$3 AND canceled=FALSE`, workspace, id, r.Revision)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrConflict
	}
	var current int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(revision),0) FROM finance_receivable_collection_history WHERE workspace_id=$1 AND receivable_id=$2`, workspace, id).Scan(&current); err != nil {
		return err
	}
	if current != revision {
		return ErrConflict
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_receivable_collection_history(workspace_id,receivable_id,revision,expected_on,operation_key,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, workspace, id, revision+1, expectedOn, operationKey, actor.UserID, now.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.receivable.collection_scheduled", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_receivable", TargetKey: int64(id), Action: "finance.receivable.collection_schedule", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}

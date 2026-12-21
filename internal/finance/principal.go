package finance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type PrincipalInput struct {
	AccountID                                                               AccountID
	Direction, Amount, Locale, EffectiveOn, Reference, Reason, OperationKey string
	ExpectedBalanceMinor, ExpectedRevision                                  string
}

type PrincipalCorrection struct {
	AccountID                                                                 AccountID
	MovementID                                                                MovementID
	EffectiveOn, Reason, OperationKey, ExpectedBalanceMinor, ExpectedRevision string
}

func (s *Service) RecordPrincipal(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PrincipalInput) (MovementID, error) {
	for attempt := 0; ; attempt++ {
		movement, err := s.recordPrincipal(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return movement, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
	}
}

func (s *Service) recordPrincipal(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PrincipalInput) (MovementID, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.AccountID <= 0 || (input.Direction != "in" && input.Direction != "out") || !validReceivableDate(input.EffectiveOn) || input.Reference == "" || !validText(input.Reference, 1000) || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return 0, ErrInvalidInput
	}
	expected, err := strconv.ParseInt(input.ExpectedBalanceMinor, 10, 64)
	if err != nil || expected < 0 {
		return 0, ErrInvalidInput
	}
	revision, err := strconv.ParseInt(input.ExpectedRevision, 10, 64)
	if err != nil || revision < 1 {
		return 0, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:update", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return 0, err
		}
	}
	var code, openingOn string
	var actualRevision int64
	var archived bool
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,revision,archived,opening_on`, workspace, input.AccountID).Scan(&code, &actualRevision, &archived, &openingOn)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, identity.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return 0, err
	}
	amount, err := transactions.ParseAmount(input.Amount, code, input.Locale)
	if err != nil || amount <= 0 {
		return 0, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	input.ExpectedBalanceMinor = strconv.FormatInt(expected, 10)
	input.ExpectedRevision = strconv.FormatInt(revision, 10)
	encoded, err := json.Marshal(input)
	if err != nil {
		return 0, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	var existing MovementID
	var oldHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT movement_id,request_hash,created_by FROM finance_principal_movements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existing, &oldHash, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return 0, ErrConflict
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return 0, err
	}
	if archived || actualRevision != revision {
		return 0, ErrConflict
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return 0, err
	}
	if used {
		return 0, ErrConflict
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on <= $3`, workspace, input.AccountID, today).Scan(&balance); err != nil {
		return 0, err
	}
	if balance != expected {
		return 0, ErrConflict
	}
	if input.EffectiveOn < openingOn || (input.EffectiveOn < today && input.Reason == "") {
		return 0, ErrInvalidInput
	}
	if input.Direction == "out" {
		amount = -amount
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var source int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_principal_movements (workspace_id,account_id,amount_minor,currency,effective_on,operation_key,request_hash,reference,reason,created_by,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, input.AccountID, amount, code, input.EffectiveOn, input.OperationKey, hash, input.Reference, input.Reason, actor.UserID, created).Scan(&source); err != nil {
		return 0, err
	}
	var movement MovementID
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements (workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES ($1,$2,$3,$4,'principal',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, amount, input.EffectiveOn, strconv.FormatInt(source, 10), actor.UserID, created, input.OperationKey).Scan(&movement); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_principal_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, workspace, source); err != nil {
		return 0, err
	}
	var negative bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running < 0)`, workspace, input.AccountID).Scan(&negative); err != nil {
		return 0, err
	}
	if negative {
		return 0, ErrInvalidInput
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return 0, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.principal.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(input.AccountID), Action: "finance.principal.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return movement, nil
}

func (s *Service) correctPrincipalInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, input PrincipalCorrection) (MovementID, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if input.AccountID <= 0 || input.MovementID <= 0 || !validReceivableDate(input.EffectiveOn) || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return 0, ErrInvalidInput
	}
	expected, err := strconv.ParseInt(input.ExpectedBalanceMinor, 10, 64)
	if err != nil || expected < 0 {
		return 0, ErrInvalidInput
	}
	revision, err := strconv.ParseInt(input.ExpectedRevision, 10, 64)
	if err != nil || revision < 1 {
		return 0, ErrInvalidInput
	}
	input.ExpectedBalanceMinor = strconv.FormatInt(expected, 10)
	input.ExpectedRevision = strconv.FormatInt(revision, 10)
	encoded, err := json.Marshal(input)
	if err != nil {
		return 0, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	var old MovementID
	var oldHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT movement_id,request_hash,created_by FROM finance_principal_movements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&old, &oldHash, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return 0, ErrConflict
		}
		return old, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var actualRevision int64
	var archived bool
	err = tx.QueryRowContext(ctx, `SELECT revision,archived FROM finance_accounts WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID).Scan(&actualRevision, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, identity.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return 0, err
	}
	if archived || actualRevision != revision {
		return 0, ErrConflict
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, input.OperationKey).Scan(&used); err != nil {
		return 0, err
	}
	if used {
		return 0, ErrConflict
	}
	var original int64
	var amount int64
	var currency, effective string
	err = tx.QueryRowContext(ctx, `SELECT p.id,p.amount_minor,p.currency,p.effective_on FROM finance_principal_movements p JOIN finance_account_movements m ON m.workspace_id=p.workspace_id AND m.id=p.movement_id WHERE p.workspace_id=$1 AND p.account_id=$2 AND p.movement_id=$3 AND p.correction_of IS NULL AND m.source_type='principal'`, workspace, input.AccountID, input.MovementID).Scan(&original, &amount, &currency, &effective)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, identity.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if input.EffectiveOn < effective {
		return 0, ErrInvalidInput
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_principal_movements WHERE workspace_id=$1 AND correction_of=$2)`, workspace, original).Scan(&used); err != nil {
		return 0, err
	}
	if used {
		return 0, ErrConflict
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 AND effective_on <= $3`, workspace, input.AccountID, today).Scan(&balance); err != nil {
		return 0, err
	}
	if balance != expected {
		return 0, ErrConflict
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var source int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_principal_movements (workspace_id,account_id,amount_minor,currency,effective_on,operation_key,request_hash,reference,correction_of,reason,created_by,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,'',$8,$9,$10,$11) RETURNING id`, workspace, input.AccountID, -amount, currency, input.EffectiveOn, input.OperationKey, hash, original, input.Reason, actor.UserID, created).Scan(&source); err != nil {
		return 0, err
	}
	var movement MovementID
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements (workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES ($1,$2,$3,$4,'principal_correction',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, -amount, input.EffectiveOn, strconv.FormatInt(source, 10), actor.UserID, created, input.OperationKey).Scan(&movement); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_principal_movements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, workspace, source); err != nil {
		return 0, err
	}
	var negative bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running < 0)`, workspace, input.AccountID).Scan(&negative); err != nil {
		return 0, err
	}
	if negative {
		return 0, ErrInvalidInput
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return 0, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.principal.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_account", TargetKey: int64(input.AccountID), Action: "finance.principal.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return 0, err
	}
	return movement, nil
}

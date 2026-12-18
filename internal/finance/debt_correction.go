package finance

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// CorrectDebtRepayment compensates an allocated principal movement and every repayment it funded.
func (s *Service) CorrectDebtRepayment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PrincipalCorrection) (MovementID, error) {
	for attempt := 0; ; attempt++ {
		movement, err := s.correctDebtRepayment(ctx, actor, workspace, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return movement, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
	}
}
func (s *Service) correctDebtRepayment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input PrincipalCorrection) (MovementID, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
		return 0, err
	}
	var revision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, input.AccountID).Scan(&revision); errors.Is(err, sql.ErrNoRows) {
		return 0, identity.ErrNotFound
	} else if err != nil {
		return 0, err
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return 0, err
	}
	if err := s.authorizeMovementDebts(ctx, tx, actor, workspace, input.MovementID); err != nil {
		return 0, err
	}
	var loan bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_debts WHERE workspace_id=$1 AND loan_movement_id=$2)`, workspace, input.MovementID).Scan(&loan); err != nil {
		return 0, err
	}
	if loan {
		return 0, ErrConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT debt_id FROM finance_debt_repayments WHERE workspace_id=$1 AND movement_id=$2 ORDER BY debt_id`, workspace, input.MovementID)
	if err != nil {
		return 0, err
	}
	var debtIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		debtIDs = append(debtIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if len(debtIDs) == 0 {
		return 0, identity.ErrNotFound
	}
	for _, id := range debtIDs {
		if err := s.requireDebtMovements(ctx, tx, actor, workspace, id); err != nil {
			return 0, err
		}
		var locked int64
		if err := tx.QueryRowContext(ctx, `UPDATE finance_debts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, id).Scan(&locked); err != nil {
			return 0, err
		}
	}
	correction, err := s.correctPrincipalInTx(ctx, tx, actor, workspace, input)
	if err != nil {
		return 0, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT r.id,r.debt_id FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.movement_id=$2 AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id) ORDER BY r.debt_id,r.id`, workspace, input.MovementID)
	if err != nil {
		return 0, err
	}
	type allocation struct{ id, debt int64 }
	var allocations []allocation
	for rows.Next() {
		var a allocation
		if err := rows.Scan(&a.id, &a.debt); err != nil {
			rows.Close()
			return 0, err
		}
		allocations = append(allocations, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	updated := map[int64]bool{}
	for _, a := range allocations {
		if _, err := tx.ExecContext(ctx, `INSERT INTO finance_debt_repayment_reversals(workspace_id,repayment_id,correction_movement_id,effective_on,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, workspace, a.id, correction, input.EffectiveOn, input.Reason, actor.UserID, now.Format(time.RFC3339Nano)); err != nil {
			return 0, err
		}
		updated[a.debt] = true
	}
	for _, id := range debtIDs {
		if !updated[id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE finance_debts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
			return 0, err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.debt.repayment.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_debt", TargetKey: id, Action: "finance.debt.repayment.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return correction, nil
}

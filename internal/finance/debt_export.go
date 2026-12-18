package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) exportDebts(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	if sections == nil {
		return nil, count, nil
	}
	type principalExport struct {
		ID           int64           `json:"id"`
		AccountID    AccountID       `json:"accountId"`
		MovementID   MovementID      `json:"movementId"`
		AmountMinor  int64           `json:"amountMinor,string"`
		Currency     string          `json:"currency"`
		EffectiveOn  string          `json:"effectiveOn"`
		Reference    string          `json:"reference"`
		CorrectionOf *int64          `json:"correctionOf,omitempty"`
		Reason       string          `json:"reason"`
		CreatedBy    identity.UserID `json:"createdBy"`
		CreatedAt    string          `json:"createdAt"`
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,account_id,movement_id,amount_minor,currency,effective_on,reference,correction_of,reason,created_by,created_at FROM finance_principal_movements WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	principal := []principalExport{}
	for rows.Next() {
		var v principalExport
		var correction sql.NullInt64
		if err := rows.Scan(&v.ID, &v.AccountID, &v.MovementID, &v.AmountMinor, &v.Currency, &v.EffectiveOn, &v.Reference, &correction, &v.Reason, &v.CreatedBy, &v.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if correction.Valid {
			v.CorrectionOf = &correction.Int64
		}
		principal = append(principal, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(principal)
	if count >= limit {
		return nil, count, nil
	}
	sections["principalMovements"] = principal
	rows, err = tx.QueryContext(ctx, `SELECT `+debtFields+` FROM finance_debts d WHERE d.workspace_id=$1 ORDER BY d.id`, workspace)
	if err != nil {
		return nil, 0, err
	}
	var candidates []Debt
	for rows.Next() {
		d, err := scanDebt(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		candidates = append(candidates, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	debts := []map[string]any{}
	repayments := []map[string]any{}
	reversals := []map[string]any{}
	for _, d := range candidates {
		visible, err := s.debtVisible(ctx, tx, actor, workspace, d)
		if err != nil {
			return nil, 0, err
		}
		if !visible {
			continue
		}
		if err := s.requireDebtMovements(ctx, tx, actor, workspace, d.ID); err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				continue
			}
			return nil, 0, err
		}
		if err := debtOutstanding(ctx, tx, workspace, &d); err != nil {
			return nil, 0, err
		}
		var reason string
		if err := tx.QueryRowContext(ctx, `SELECT reason FROM finance_debts WHERE workspace_id=$1 AND id=$2`, workspace, d.ID).Scan(&reason); err != nil {
			return nil, 0, err
		}
		debts = append(debts, map[string]any{"debt": d, "reason": reason})
		count++
		if count >= limit {
			return nil, count, nil
		}
		rows, err = tx.QueryContext(ctx, `SELECT r.id,r.movement_id,r.amount_minor,r.effective_on,EXISTS(SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id),r.created_by,r.created_at FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 ORDER BY r.id LIMIT $3`, workspace, d.ID, limit-count)
		if err != nil {
			return nil, 0, err
		}
		var ids []int64
		for rows.Next() {
			var r DebtRepayment
			if err := rows.Scan(&r.ID, &r.MovementID, &r.AmountMinor, &r.EffectiveOn, &r.Reversed, &r.CreatedBy, &r.CreatedAt); err != nil {
				rows.Close()
				return nil, 0, err
			}
			ids = append(ids, r.ID)
			repayments = append(repayments, map[string]any{"debtId": d.ID, "repayment": r})
			count++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		if count >= limit {
			return nil, count, nil
		}
		for _, id := range ids {
			var movement MovementID
			var effective, reason, created string
			var creator identity.UserID
			err = tx.QueryRowContext(ctx, `SELECT correction_movement_id,effective_on,reason,created_by,created_at FROM finance_debt_repayment_reversals WHERE workspace_id=$1 AND repayment_id=$2`, workspace, id).Scan(&movement, &effective, &reason, &creator, &created)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, 0, err
			}
			reversals = append(reversals, map[string]any{"repaymentId": id, "correctionMovementId": movement, "effectiveOn": effective, "reason": reason, "createdBy": creator, "createdAt": created})
			count++
			if count >= limit {
				return nil, count, nil
			}
		}
	}
	sections["debts"] = debts
	sections["debtRepayments"] = repayments
	sections["debtRepaymentReversals"] = reversals
	return sections, count, nil
}

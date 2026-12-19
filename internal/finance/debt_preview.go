package finance

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type DebtRepaymentPreview struct {
	EffectiveOn            string `json:"effectiveOn"`
	Today                  string `json:"today"`
	OutstandingBeforeMinor int64  `json:"outstandingBeforeMinor,string"`
	OutstandingAfterMinor  int64  `json:"outstandingAfterMinor,string"`
}

func debtRepaymentProjection(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, debt Debt, effective string, amount int64) (DebtRepaymentPreview, error) {
	var maximum int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(running),0) FROM (SELECT effective_on,SUM(delta) OVER (ORDER BY effective_on ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM (SELECT effective_on,SUM(delta) AS delta FROM (SELECT r.effective_on,r.amount_minor AS delta FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 UNION ALL SELECT x.effective_on,-r.amount_minor FROM finance_debt_repayment_reversals x JOIN finance_debt_repayments r ON r.workspace_id=x.workspace_id AND r.id=x.repayment_id WHERE r.workspace_id=$1 AND r.debt_id=$2 UNION ALL SELECT $3,$4) changes GROUP BY effective_on) daily) balances WHERE effective_on >= $3`, workspace, debt.ID, effective, amount).Scan(&maximum); err != nil {
		return DebtRepaymentPreview{}, err
	}
	if maximum > debt.PrincipalMinor {
		return DebtRepaymentPreview{}, ErrInvalidInput
	}
	var paid int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(r.amount_minor),0) FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.effective_on<=$3 AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id AND x.effective_on<=$3)`, workspace, debt.ID, effective).Scan(&paid); err != nil {
		return DebtRepaymentPreview{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return DebtRepaymentPreview{}, err
	}
	before := debt.PrincipalMinor - paid
	return DebtRepaymentPreview{EffectiveOn: effective, Today: today, OutstandingBeforeMinor: before, OutstandingAfterMinor: before - amount}, nil
}

func (s *Service) PreviewDebtRepayment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input DebtRepaymentInput) (DebtRepaymentPreview, error) {
	if id <= 0 || input.MovementID <= 0 || input.ExpectedRevision < 1 {
		return DebtRepaymentPreview{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return DebtRepaymentPreview{}, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"finance_accounts:create", "finance_accounts:read", "currencies:read"} {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return DebtRepaymentPreview{}, err
		}
	}
	debt, err := s.loadDebt(ctx, tx, actor, workspace, id)
	if err != nil {
		return DebtRepaymentPreview{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, debt.Currency, input.Locale)
	if err != nil || amount <= 0 {
		return DebtRepaymentPreview{}, ErrInvalidInput
	}
	allocations, err := parseDebtAllocations(input.Allocations, debt.Currency, input.Locale, amount)
	if err != nil {
		return DebtRepaymentPreview{}, err
	}
	if err := s.checkDebtMovement(ctx, tx, actor, workspace, input.MovementID, debt.Currency, debt.StartOn, debt.Direction, false, amount); err != nil {
		return DebtRepaymentPreview{}, err
	}
	if err := s.requireDebtMovements(ctx, tx, actor, workspace, id); err != nil {
		return DebtRepaymentPreview{}, err
	}
	var revision int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_debts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, id).Scan(&revision); err != nil {
		return DebtRepaymentPreview{}, err
	}
	if revision != input.ExpectedRevision {
		return DebtRepaymentPreview{}, ErrConflict
	}
	var effective string
	if err := tx.QueryRowContext(ctx, `SELECT effective_on FROM finance_account_movements WHERE workspace_id=$1 AND id=$2`, workspace, input.MovementID).Scan(&effective); err != nil {
		return DebtRepaymentPreview{}, err
	}
	if err := validateDebtAllocations(ctx, tx, workspace, id, 0, effective, allocations); err != nil {
		return DebtRepaymentPreview{}, err
	}
	preview, err := debtRepaymentProjection(ctx, tx, workspace, debt, effective, amount)
	if err != nil {
		return DebtRepaymentPreview{}, err
	}
	if err := tx.Commit(); err != nil {
		return DebtRepaymentPreview{}, err
	}
	return preview, nil
}

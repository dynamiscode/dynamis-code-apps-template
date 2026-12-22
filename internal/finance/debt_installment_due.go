package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type DebtInstallmentDue struct {
	Debt        Debt            `json:"debt"`
	Installment DebtInstallment `json:"installment"`
}

// ListDebtInstallmentsDue returns authorized installments in an inclusive due-date window.
// Paid and outstanding principal are calculated at the supplied workspace-local cutoff.
func (s *Service) ListDebtInstallmentsDue(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, from, through, cutoff string) ([]DebtInstallmentDue, error) {
	ctx = withReadFeatureAccess(ctx)
	if !validReceivableDate(from) || !validReceivableDate(through) || !validReceivableDate(cutoff) || from > through {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,debt_id,due_on,principal_minor,revision FROM finance_debt_installments WHERE workspace_id=$1 AND due_on >= $2 AND due_on <= $3 ORDER BY due_on,id`, workspace, from, through)
	if err != nil {
		return nil, err
	}
	items := []DebtInstallment{}
	for rows.Next() {
		var item DebtInstallment
		if err := rows.Scan(&item.ID, &item.DebtID, &item.DueOn, &item.PrincipalMinor, &item.Revision); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	debts := make(map[int64]*Debt)
	result := []DebtInstallmentDue{}
	for _, item := range items {
		debt, checked := debts[item.DebtID]
		if !checked {
			d, err := s.loadDebt(ctx, tx, actor, workspace, item.DebtID)
			if errors.Is(err, identity.ErrNotFound) {
				debts[item.DebtID] = nil
				continue
			}
			if err != nil {
				return nil, err
			}
			if err := s.requireDebtMovements(ctx, tx, actor, workspace, item.DebtID); err != nil {
				if errors.Is(err, identity.ErrForbidden) {
					debts[item.DebtID] = nil
					continue
				}
				return nil, err
			}
			var paid int64
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(r.amount_minor),0) FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.effective_on<=$3 AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id AND x.effective_on<=$3)`, workspace, d.ID, cutoff).Scan(&paid); err != nil {
				return nil, err
			}
			d.OutstandingMinor = d.PrincipalMinor - paid
			debt = &d
			debts[item.DebtID] = debt
		}
		if debt == nil {
			continue
		}
		item.PaidMinor, err = activeInstallmentPaid(ctx, tx, workspace, item.ID, cutoff, 0)
		if err != nil {
			return nil, err
		}
		installmentStatus(&item, cutoff)
		result = append(result, DebtInstallmentDue{Debt: *debt, Installment: item})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

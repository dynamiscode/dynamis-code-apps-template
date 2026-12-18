package currency

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) checkDebtCurrencies(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, retained map[string]bool) error {
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, "61100000-0000-4000-8000-000000000448").Scan(&installed); err != nil {
		return err
	}
	if !installed {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.currency,d.client_id,c.id,c.created_by_user_id,d.supplier_id,s.id,(d.loan_movement_id IS NOT NULL OR EXISTS(SELECT 1 FROM finance_debt_repayments r WHERE r.workspace_id=d.workspace_id AND r.debt_id=d.id)) FROM finance_debts d LEFT JOIN clients c ON c.workspace_id=d.workspace_id AND c.id=d.client_id LEFT JOIN suppliers s ON s.workspace_id=d.workspace_id AND s.id=d.supplier_id WHERE d.workspace_id=$1`, workspace)
	if err != nil {
		return err
	}
	type debt struct {
		client, clientFound, creator, supplier, supplierFound sql.NullInt64
		linked                                                bool
	}
	var affected []debt
	for rows.Next() {
		var code string
		var item debt
		if err := rows.Scan(&code, &item.client, &item.clientFound, &item.creator, &item.supplier, &item.supplierFound, &item.linked); err != nil {
			rows.Close()
			return err
		}
		if !retained[code] {
			affected = append(affected, item)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range affected {
		// An account of this currency independently blocks removal; an unmatched link is unsafe.
		if item.linked {
			return identity.ErrForbidden
		}
		if item.client.Valid {
			plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
			if err != nil || !item.clientFound.Valid || !plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(item.creator.Int64)}) {
				return identity.ErrForbidden
			}
		}
		if item.supplier.Valid {
			plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "suppliers:read")
			if err != nil || !item.supplierFound.Valid || !plan.Allows(identity.ResourceAttributes{}) {
				return identity.ErrForbidden
			}
		}
	}
	if len(affected) != 0 {
		return ErrInUse
	}
	return nil
}

package currency

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type exportCurrency struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	Default  bool   `json:"default"`
}

// ExportSection returns workspace currency configuration from the export snapshot.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (map[string]any, int, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "currencies:read")
	if errors.Is(err, identity.ErrForbidden) {
		plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, "currencies:read")
	}
	if errors.Is(err, identity.ErrForbidden) && actor.WorkspaceID == workspaceID {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if !plan.Allows(identity.ResourceAttributes{}) {
		return nil, 0, nil
	}
	if limit <= 0 {
		return nil, 0, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT code, decimals, is_default FROM workspace_currencies WHERE workspace_id = $1 ORDER BY is_default DESC, code LIMIT $2`, workspaceID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	currencies := []exportCurrency{}
	for rows.Next() {
		var currency exportCurrency
		if err := rows.Scan(&currency.Code, &currency.Decimals, &currency.Default); err != nil {
			return nil, 0, err
		}
		currencies = append(currencies, currency)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(currencies) == 0 {
		currencies = append(currencies, exportCurrency{Code: "USD", Decimals: 2, Default: true})
	}
	return map[string]any{"currencies": currencies}, len(currencies), nil
}

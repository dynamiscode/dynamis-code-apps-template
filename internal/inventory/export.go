package inventory

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// ExportSection reads inventory from the caller's bounded workspace snapshot.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if err := s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read"); errors.Is(err, identity.ErrForbidden) {
		var hasProvenance bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cost_allocations WHERE workspace_id=$1) OR EXISTS(SELECT 1 FROM inventory_cost_returns WHERE workspace_id=$1)`, workspace).Scan(&hasProvenance); err != nil {
			return nil, 0, err
		}
		if hasProvenance {
			return nil, 0, identity.ErrForbidden
		}
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	stocks := []Stock{}
	movements := []struct {
		ID          int64           `json:"id"`
		EntryID     catalog.EntryID `json:"entryId"`
		Quantity    int64           `json:"quantity"`
		EffectiveOn string          `json:"effectiveOn"`
		Reason      string          `json:"reason"`
		Kind        string          `json:"kind"`
		CreatedAt   string          `json:"createdAt"`
	}{}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.entry_id,s.unit,s.threshold,s.revision,COALESCE((SELECT SUM(m.quantity) FROM inventory_movements m WHERE m.workspace_id=s.workspace_id AND m.entry_id=s.entry_id AND m.effective_on<=$3),0) FROM inventory_stock s WHERE s.workspace_id=$1 ORDER BY s.entry_id LIMIT $2`, workspace, limit, day)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var v Stock
		if err = rows.Scan(&v.EntryID, &v.Unit, &v.Threshold, &v.Revision, &v.Quantity); err != nil {
			rows.Close()
			return nil, 0, err
		}
		stocks = append(stocks, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	if len(stocks) >= limit {
		return nil, len(stocks), nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT id,entry_id,quantity,effective_on,reason,kind,created_at FROM inventory_movements WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-len(stocks))
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var v struct {
			ID          int64           `json:"id"`
			EntryID     catalog.EntryID `json:"entryId"`
			Quantity    int64           `json:"quantity"`
			EffectiveOn string          `json:"effectiveOn"`
			Reason      string          `json:"reason"`
			Kind        string          `json:"kind"`
			CreatedAt   string          `json:"createdAt"`
		}
		if err = rows.Scan(&v.ID, &v.EntryID, &v.Quantity, &v.EffectiveOn, &v.Reason, &v.Kind, &v.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		movements = append(movements, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	count := len(stocks) + len(movements)
	if count >= limit {
		return nil, count, nil
	}
	sections, count, err := s.exportPurchases(ctx, tx, actor, workspace, map[string]any{"stock": stocks, "movements": movements}, count, limit)
	if err != nil || sections == nil {
		return nil, count, err
	}
	return s.exportCostMovements(ctx, tx, actor, workspace, sections, count, limit)
}

package catalog

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// ExportSection returns the complete catalog, including archived entries and prices.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (map[string]any, int, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "catalog_entries:read")
	if errors.Is(err, identity.ErrForbidden) {
		plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, "catalog_entries:read")
	}
	if errors.Is(err, identity.ErrForbidden) && actor.WorkspaceID == workspaceID {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if !plan.Allows(identity.ResourceAttributes{}) || limit <= 0 {
		return nil, 0, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, name, duration_minutes, revision, archived_at FROM catalog_entries WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspaceID, limit)
	if err != nil {
		return nil, 0, err
	}
	entries := []Entry{}
	indexes := make(map[EntryID]int)
	for rows.Next() {
		var entry Entry
		var archived sql.NullString
		if err := rows.Scan(&entry.ID, &entry.Name, &entry.DurationMinutes, &entry.Revision, &archived); err != nil {
			rows.Close()
			return nil, 0, err
		}
		entry.Archived = archived.Valid
		entry.Prices = []PriceOption{}
		indexes[entry.ID] = len(entries)
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count := len(entries)
	if count >= limit {
		return nil, count, nil
	}
	if count == 0 {
		return map[string]any{"catalogEntries": entries}, 0, nil
	}
	for _, permission := range []identity.Permission{"prices:read", "currencies:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
		if errors.Is(err, identity.ErrForbidden) {
			plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, permission)
		}
		if err != nil {
			return nil, 0, err
		}
		if !plan.Allows(identity.ResourceAttributes{}) {
			return nil, 0, identity.ErrForbidden
		}
	}
	currencies, err := currency.List(ctx, tx, workspaceID)
	if err != nil {
		return nil, 0, err
	}
	validCurrencies := make(map[string]bool, len(currencies))
	for _, configured := range currencies {
		canonical, ok := currency.Canonical(configured.Code)
		validCurrencies[configured.Code] = ok && configured.Decimals == canonical.Decimals
	}
	rows, err = tx.QueryContext(ctx, `SELECT p.entry_id, p.id, p.mode, p.amount, p.currency, p.variant, p.eligibility FROM catalog_prices p JOIN catalog_entries e ON e.id = p.entry_id WHERE e.workspace_id = $1 ORDER BY p.entry_id, p.id LIMIT $2`, workspaceID, limit-count)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var entryID EntryID
		var price PriceOption
		if err := rows.Scan(&entryID, &price.ID, &price.Mode, &price.Amount, &price.Currency, &price.Variant, &price.Eligibility); err != nil {
			return nil, 0, err
		}
		index, ok := indexes[entryID]
		if !ok || !validCurrencies[price.Currency] {
			return nil, 0, identity.ErrForbidden
		}
		entries[index].Prices = append(entries[index].Prices, price)
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if count < limit {
		for _, entry := range entries {
			if len(entry.Prices) == 0 {
				return nil, 0, identity.ErrForbidden
			}
		}
	}
	return map[string]any{"catalogEntries": entries}, count, nil
}

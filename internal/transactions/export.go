package transactions

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// ExportSection exports transaction history and its workspace-owned definitions.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	// A partial history can conceal corrections or related client records.
	for _, permission := range []identity.Permission{"transactions:read", "clients:read", "currencies:read", "payment_methods:read", "expense_categories:read", "members:read"} {
		if err := s.requireRelatedRead(ctx, tx, actor, workspace, permission); err != nil {
			return nil, 0, err
		}
	}

	var broken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM transactions_entries e WHERE e.workspace_id = $1 AND (
			NOT EXISTS (SELECT 1 FROM transactions_payment_methods m WHERE m.workspace_id = e.workspace_id AND m.name = e.payment_method)
			OR (e.client_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM clients c WHERE c.workspace_id = e.workspace_id AND c.id = e.client_id))
			OR (e.category_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_expense_categories c WHERE c.workspace_id = e.workspace_id AND c.id = e.category_id))
			OR (e.replaces_entry_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_entries r WHERE r.workspace_id = e.workspace_id AND r.id = e.replaces_entry_id))
			OR (e.refund_of_entry_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_entries r WHERE r.workspace_id = e.workspace_id AND r.id = e.refund_of_entry_id))
		))`, workspace).Scan(&broken); err != nil {
		return nil, 0, err
	}
	if broken {
		return nil, 0, identity.ErrForbidden
	}

	methods := []Method{}
	rows, err := tx.QueryContext(ctx, `SELECT name, display_name, enabled FROM transactions_payment_methods WHERE workspace_id = $1 ORDER BY name LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var method Method
		if err := rows.Scan(&method.ID, &method.Name, &method.Enabled); err != nil {
			rows.Close()
			return nil, 0, err
		}
		methods = append(methods, method)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}

	categories := []Category{}
	rows, err = tx.QueryContext(ctx, `SELECT id, name, archived FROM transactions_expense_categories WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var category Category
		if err := rows.Scan(&category.ID, &category.Name, &category.Archived); err != nil {
			rows.Close()
			return nil, 0, err
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}

	entries := []Entry{}
	rows, err = tx.QueryContext(ctx, `SELECT e.id, e.direction, e.amount_minor, e.currency, e.payment_method, m.display_name, e.occurred_on, e.client_id, e.note, e.created_by, e.created_at, COALESCE(e.voided_by, 0), COALESCE(e.voided_at, ''), e.void_reason, COALESCE(e.replaces_entry_id, 0), COALESCE(e.refund_of_entry_id, 0), e.category_id, COALESCE(c.name, ''), e.description, e.revision FROM transactions_entries e JOIN transactions_payment_methods m ON m.workspace_id = e.workspace_id AND m.name = e.payment_method LEFT JOIN transactions_expense_categories c ON c.workspace_id = e.workspace_id AND c.id = e.category_id WHERE e.workspace_id = $1 ORDER BY e.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"transactions": entries, "transactionPaymentMethods": methods, "transactionCategories": categories}, len(entries) + len(methods) + len(categories), nil
}

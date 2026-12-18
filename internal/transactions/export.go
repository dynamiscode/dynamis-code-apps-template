package transactions

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// ExportSection exports transaction history and its workspace-owned definitions.
func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	access := func(permission identity.Permission) (identity.ResourceAccessPlan, error) {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if errors.Is(err, identity.ErrForbidden) {
			plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, permission)
		}
		if errors.Is(err, identity.ErrForbidden) {
			return identity.ResourceAccessPlan{}, nil
		}
		return plan, err
	}
	transactions, err := access("transactions:read")
	if err != nil {
		return nil, 0, err
	}
	if len(transactions.Grants) > 0 && !transactions.Allows(identity.ResourceAttributes{}) {
		// A partial history can conceal corrections or related client records.
		return nil, 0, identity.ErrForbidden
	}
	methodsPlan, err := access("payment_methods:read")
	if err != nil {
		return nil, 0, err
	}
	categoriesPlan, err := access("expense_categories:read")
	if err != nil {
		return nil, 0, err
	}
	readTransactions := transactions.Allows(identity.ResourceAttributes{})
	readMethods := methodsPlan.Allows(identity.ResourceAttributes{})
	readCategories := categoriesPlan.Allows(identity.ResourceAttributes{})
	if !readTransactions && !readMethods && !readCategories || limit <= 0 {
		return nil, 0, nil
	}

	if readTransactions {
		var hasEntries, hasClients, hasCategories, broken bool
		if err := tx.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM transactions_entries e WHERE e.workspace_id = $1),
			EXISTS (SELECT 1 FROM transactions_entries e WHERE e.workspace_id = $1 AND e.client_id IS NOT NULL),
			EXISTS (SELECT 1 FROM transactions_entries e WHERE e.workspace_id = $1 AND e.category_id IS NOT NULL),
			EXISTS (SELECT 1 FROM transactions_entries e WHERE e.workspace_id = $1 AND (
				NOT EXISTS (SELECT 1 FROM transactions_payment_methods m WHERE m.workspace_id = e.workspace_id AND m.name = e.payment_method)
				OR (e.client_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM clients c WHERE c.workspace_id = e.workspace_id AND c.id = e.client_id))
				OR (e.category_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_expense_categories c WHERE c.workspace_id = e.workspace_id AND c.id = e.category_id))
				OR (e.replaces_entry_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_entries r WHERE r.workspace_id = e.workspace_id AND r.id = e.replaces_entry_id))
				OR (e.refund_of_entry_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM transactions_entries r WHERE r.workspace_id = e.workspace_id AND r.id = e.refund_of_entry_id))
			))`, workspace).Scan(&hasEntries, &hasClients, &hasCategories, &broken); err != nil {
			return nil, 0, err
		}
		if broken || hasEntries && !readMethods || hasCategories && !readCategories {
			return nil, 0, identity.ErrForbidden
		}
		for _, required := range []struct {
			present    bool
			permission identity.Permission
		}{{hasEntries, "currencies:read"}, {hasEntries, "members:read"}} {
			if !required.present {
				continue
			}
			plan, err := access(required.permission)
			if err != nil {
				return nil, 0, err
			}
			if !plan.Allows(identity.ResourceAttributes{}) {
				return nil, 0, identity.ErrForbidden
			}
		}
		if hasClients {
			plan, err := access("clients:read")
			if err != nil {
				return nil, 0, err
			}
			args := []any{workspace}
			predicate := creatorPredicate(plan, "c.created_by_user_id", &args)
			var inaccessible bool
			err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM transactions_entries e JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id WHERE e.workspace_id = $1 AND NOT COALESCE((`+predicate+`), FALSE))`, args...).Scan(&inaccessible)
			if err != nil {
				return nil, 0, err
			}
			if inaccessible {
				return nil, 0, identity.ErrForbidden
			}
		}
	}

	values := map[string]any{}
	count := 0
	if readMethods {
		rows, err := tx.QueryContext(ctx, `SELECT name, display_name, enabled FROM transactions_payment_methods WHERE workspace_id = $1 ORDER BY name LIMIT $2`, workspace, limit-count)
		if err != nil {
			return nil, 0, err
		}
		methods := []Method{}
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
		values["transactionPaymentMethods"] = methods
		count += len(methods)
		if count >= limit {
			return nil, count, nil
		}
	}
	if readCategories {
		rows, err := tx.QueryContext(ctx, `SELECT id, name, archived FROM transactions_expense_categories WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit-count)
		if err != nil {
			return nil, 0, err
		}
		categories := []Category{}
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
		values["transactionCategories"] = categories
		count += len(categories)
		if count >= limit {
			return nil, count, nil
		}
	}
	if readTransactions {
		rows, err := tx.QueryContext(ctx, `SELECT e.id, e.direction, e.amount_minor, e.currency, e.payment_method, m.display_name, e.occurred_on, e.client_id, e.note, e.created_by, e.created_at, COALESCE(e.voided_by, 0), COALESCE(e.voided_at, ''), e.void_reason, COALESCE(e.replaces_entry_id, 0), COALESCE(e.refund_of_entry_id, 0), e.category_id, COALESCE(c.name, ''), e.description, e.revision FROM transactions_entries e JOIN transactions_payment_methods m ON m.workspace_id = e.workspace_id AND m.name = e.payment_method LEFT JOIN transactions_expense_categories c ON c.workspace_id = e.workspace_id AND c.id = e.category_id WHERE e.workspace_id = $1 ORDER BY e.id LIMIT $2`, workspace, limit-count)
		if err != nil {
			return nil, 0, err
		}
		entries := []Entry{}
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
		values["transactions"] = entries
		count += len(entries)
	}
	return values, count, nil
}

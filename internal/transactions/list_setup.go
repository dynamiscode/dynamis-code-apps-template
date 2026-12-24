package transactions

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// ListSetupRequest selects the transaction list setup facts to load. Each read
// stays gated by its own permission, matching the individual service methods.
type ListSetupRequest struct {
	Currencies    bool
	Methods       bool
	FilterMethods bool
	Categories    bool
	UpdatePlan    bool
	VoidPlan      bool
}

// ListSetup is the transaction list's setup context loaded in one transaction.
type ListSetup struct {
	Currencies    []currency.Currency
	Methods       []Method
	FilterMethods []Method
	Categories    []Category
	Today         string
	Locale        string
	UpdatePlan    identity.ResourceAccessPlan
	VoidPlan      identity.ResourceAccessPlan
	HasUpdate     bool
	HasVoid       bool
}

// ListSetup loads the transaction list's independent setup reads in one
// transaction: setup permission plans, currencies, methods (seeded and read
// once), categories, workspace date/locale, and the update/void access plans.
func (s *Service) ListSetup(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, request ListSetupRequest) (ListSetup, error) {
	out := ListSetup{
		Currencies: []currency.Currency{}, Methods: []Method{},
		FilterMethods: []Method{}, Categories: []Category{},
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ListSetup{}, err
	}
	defer tx.Rollback()
	if request.Currencies {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "currencies:read")
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return ListSetup{}, identity.ErrForbidden
		}
		items, err := currency.List(ctx, tx, workspace)
		if err != nil {
			return ListSetup{}, err
		}
		out.Currencies = items
	}
	if request.Methods || request.FilterMethods {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "payment_methods:read")
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return ListSetup{}, identity.ErrForbidden
		}
		if err := seedMethods(ctx, tx, workspace); err != nil {
			return ListSetup{}, err
		}
		methods, err := listSetupMethods(ctx, tx, workspace)
		if err != nil {
			return ListSetup{}, err
		}
		if request.Methods {
			out.Methods = methods
		}
		if request.FilterMethods {
			out.FilterMethods = methods
		}
	}
	if request.Categories {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "expense_categories:read")
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return ListSetup{}, identity.ErrForbidden
		}
		categories, err := listSetupCategories(ctx, tx, workspace)
		if err != nil {
			return ListSetup{}, err
		}
		out.Categories = categories
	}
	allowed := false
	for _, permission := range []identity.Permission{"transactions:read", "transactions:create", "transaction_totals:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err == nil && (permission == "transactions:read" || plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID})) {
			allowed = true
			break
		}
	}
	if !allowed {
		return ListSetup{}, identity.ErrForbidden
	}
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone, locale FROM workspaces WHERE id = $1`, workspace).Scan(&zone, &out.Locale); err != nil {
		return ListSetup{}, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return ListSetup{}, err
	}
	out.Today = time.Now().In(location).Format("2006-01-02")
	if request.UpdatePlan {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:update")
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return ListSetup{}, err
		}
		out.HasUpdate = err == nil
		if err == nil {
			out.UpdatePlan = plan
		}
	}
	if request.VoidPlan {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:void")
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return ListSetup{}, err
		}
		out.HasVoid = err == nil
		if err == nil {
			out.VoidPlan = plan
		}
	}
	if err := tx.Commit(); err != nil {
		return ListSetup{}, err
	}
	return out, nil
}

func listSetupMethods(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) ([]Method, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.name, m.display_name, m.enabled FROM transactions_payment_methods m WHERE m.workspace_id = $1 ORDER BY m.display_name, m.name`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	methods := []Method{}
	for rows.Next() {
		var method Method
		if err := rows.Scan(&method.ID, &method.Name, &method.Enabled); err != nil {
			return nil, err
		}
		methods = append(methods, method)
	}
	return methods, rows.Err()
}

func listSetupCategories(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) ([]Category, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, archived FROM transactions_expense_categories WHERE workspace_id = $1 ORDER BY name, id`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categories := []Category{}
	for rows.Next() {
		var category Category
		if err := rows.Scan(&category.ID, &category.Name, &category.Archived); err != nil {
			return nil, err
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

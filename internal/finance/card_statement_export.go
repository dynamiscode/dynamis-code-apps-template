package finance

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type cardPaymentExport struct {
	ID          int64           `json:"id"`
	CardID      int64           `json:"cardId"`
	AccountID   int64           `json:"accountId"`
	AmountMinor int64           `json:"amountMinor,string"`
	Currency    string          `json:"currency"`
	EffectiveOn string          `json:"effectiveOn"`
	Reference   string          `json:"reference"`
	Reason      string          `json:"reason"`
	CreatedBy   identity.UserID `json:"createdBy"`
	CreatedAt   string          `json:"createdAt"`
}

type cardStatementExport struct {
	ID                     int64           `json:"id"`
	CardID                 int64           `json:"cardId"`
	StatementOn            string          `json:"statementOn"`
	CalculatedBalanceMinor int64           `json:"calculatedBalanceMinor,string"`
	IssuerBalanceMinor     int64           `json:"issuerBalanceMinor,string"`
	DifferenceMinor        int64           `json:"differenceMinor,string"`
	AvailableCreditMinor   int64           `json:"availableCreditMinor,string"`
	AnnualRate             string          `json:"annualRate,omitempty"`
	MinimumPaymentMinor    *int64          `json:"minimumPaymentMinor,omitempty,string"`
	DueOn                  string          `json:"dueOn,omitempty"`
	Reference              string          `json:"reference"`
	AdjustmentType         string          `json:"adjustmentType,omitempty"`
	CategoryID             *int64          `json:"categoryId,omitempty"`
	Classification         string          `json:"classification,omitempty"`
	Reason                 string          `json:"reason,omitempty"`
	CreatedBy              identity.UserID `json:"createdBy"`
	CreatedAt              string          `json:"createdAt"`
}

type cardStatementAdjustmentExport struct {
	ID             int64           `json:"id"`
	CardID         int64           `json:"cardId"`
	StatementID    int64           `json:"statementId"`
	AmountMinor    int64           `json:"amountMinor,string"`
	EffectiveOn    string          `json:"effectiveOn"`
	AdjustmentType string          `json:"adjustmentType"`
	CategoryID     *int64          `json:"categoryId,omitempty"`
	Classification string          `json:"classification,omitempty"`
	Reason         string          `json:"reason"`
	CreatedBy      identity.UserID `json:"createdBy"`
	CreatedAt      string          `json:"createdAt"`
}

func (s *Service) exportCardStatements(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (int, error) {
	cards := map[int64]struct{}{}
	payments := []cardPaymentExport{}
	rows, err := tx.QueryContext(ctx, `SELECT id,card_id,account_id,amount_minor,currency,effective_on,reference,reason,created_by,created_at FROM finance_card_payments WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var p cardPaymentExport
		if err = rows.Scan(&p.ID, &p.CardID, &p.AccountID, &p.AmountMinor, &p.Currency, &p.EffectiveOn, &p.Reference, &p.Reason, &p.CreatedBy, &p.CreatedAt); err != nil {
			rows.Close()
			return 0, err
		}
		payments = append(payments, p)
		cards[p.CardID] = struct{}{}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	count += len(payments)
	if count >= limit {
		return count, nil
	}

	statements := []cardStatementExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,card_id,statement_on,calculated_balance_minor,issuer_balance_minor,difference_minor,available_credit_minor,annual_rate,minimum_payment_minor,due_on,reference,adjustment_type,category_id,classification,reason,created_by,created_at FROM finance_card_statements WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var statement cardStatementExport
		var minimum, category sql.NullInt64
		if err = rows.Scan(&statement.ID, &statement.CardID, &statement.StatementOn, &statement.CalculatedBalanceMinor, &statement.IssuerBalanceMinor, &statement.DifferenceMinor, &statement.AvailableCreditMinor, &statement.AnnualRate, &minimum, &statement.DueOn, &statement.Reference, &statement.AdjustmentType, &category, &statement.Classification, &statement.Reason, &statement.CreatedBy, &statement.CreatedAt); err != nil {
			rows.Close()
			return 0, err
		}
		if minimum.Valid {
			statement.MinimumPaymentMinor = &minimum.Int64
		}
		if category.Valid {
			statement.CategoryID = &category.Int64
		}
		statements = append(statements, statement)
		cards[statement.CardID] = struct{}{}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	count += len(statements)
	if count >= limit {
		return count, nil
	}

	adjustments := []cardStatementAdjustmentExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,card_id,statement_id,amount_minor,effective_on,adjustment_type,category_id,classification,reason,created_by,created_at FROM finance_card_statement_adjustments WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var adjustment cardStatementAdjustmentExport
		var category sql.NullInt64
		if err = rows.Scan(&adjustment.ID, &adjustment.CardID, &adjustment.StatementID, &adjustment.AmountMinor, &adjustment.EffectiveOn, &adjustment.AdjustmentType, &category, &adjustment.Classification, &adjustment.Reason, &adjustment.CreatedBy, &adjustment.CreatedAt); err != nil {
			rows.Close()
			return 0, err
		}
		if category.Valid {
			adjustment.CategoryID = &category.Int64
		}
		adjustments = append(adjustments, adjustment)
		cards[adjustment.CardID] = struct{}{}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	count += len(adjustments)
	if count >= limit {
		return count, nil
	}
	for card := range cards {
		if err = s.cardPurchaseReadAccess(ctx, tx, actor, workspace, card); err != nil {
			return 0, err
		}
		if err = s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, card); err != nil {
			return 0, err
		}
	}
	hasCategory := false
	for _, statement := range statements {
		hasCategory = hasCategory || statement.CategoryID != nil
	}
	for _, adjustment := range adjustments {
		hasCategory = hasCategory || adjustment.CategoryID != nil
	}
	if hasCategory {
		if err = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return 0, err
		}
	}
	sections["financeCardPayments"] = payments
	sections["financeCardStatements"] = statements
	sections["financeCardStatementAdjustments"] = adjustments
	return count, nil
}

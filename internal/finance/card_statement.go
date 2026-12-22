package finance

import (
	"context"
	"database/sql"
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type CardStatementInput struct {
	StatementOn, IssuerBalance, AvailableCredit, AnnualRate, MinimumPayment, DueOn, Reference, AdjustmentType, Classification, Reason, OperationKey, Locale string
	Revision, CategoryID                                                                                                                                    int64
}

type CardStatementPreview struct {
	Currency, StatementOn, AnnualRate, DueOn, Reference, AdjustmentType, Classification, Reason string
	CalculatedBalance, IssuerBalance, Difference, AvailableCredit, Revision, CategoryID         int64
	MinimumPayment                                                                              *int64
}

type CardStatement struct {
	ID, CalculatedBalance, IssuerBalance, Difference, AvailableCredit, CategoryID                          int64
	MinimumPayment                                                                                         *int64
	Currency, StatementOn, AnnualRate, DueOn, Reference, AdjustmentType, Classification, Reason, CreatedAt string
}

var cardAnnualRatePattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,2})(\.[0-9]{1,6})?$`)

func cardStatementBoundary(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, cardID int64, date string) error {
	var blocked bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_statements WHERE workspace_id=$1 AND card_id=$2 AND statement_on >= $3)`, workspace, cardID, date).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return ErrConflict
	}
	return nil
}

func (s *Service) PreviewCardStatement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input CardStatementInput) (CardStatementPreview, error) {
	ctx = withReadFeatureAccess(ctx)
	return s.cardStatement(ctx, actor, workspace, id, input, false)
}

func (s *Service) ConfirmCardStatement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input CardStatementInput) (CardStatementPreview, error) {
	for attempt := 0; ; attempt++ {
		result, err := s.cardStatement(ctx, actor, workspace, id, input, true)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return CardStatementPreview{}, err
		}
	}
}

func (s *Service) cardStatement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input CardStatementInput, commit bool) (CardStatementPreview, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.AnnualRate = strings.TrimSpace(input.AnnualRate)
	if id <= 0 || input.Revision <= 0 || !validReceivableDate(input.StatementOn) || (input.DueOn != "" && (!validReceivableDate(input.DueOn) || input.DueOn < input.StatementOn)) || input.Reference == "" || !validText(input.Reference, 1000) || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) || (input.AnnualRate != "" && !cardAnnualRatePattern.MatchString(input.AnnualRate)) {
		return CardStatementPreview{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CardStatementPreview{}, err
	}
	defer tx.Rollback()
	if _, err = s.cardReadPlan(ctx, tx, actor, workspace); err != nil {
		return CardStatementPreview{}, err
	}
	if commit {
		var locked int64
		err = tx.QueryRowContext(ctx, `UPDATE finance_cards SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&locked)
		if errors.Is(err, sql.ErrNoRows) {
			return CardStatementPreview{}, identity.ErrNotFound
		}
		if err != nil {
			return CardStatementPreview{}, err
		}
	}
	if err = s.cardPurchaseReadAccess(ctx, tx, actor, workspace, id); err != nil {
		return CardStatementPreview{}, err
	}
	var cardCreator identity.UserID
	if err = tx.QueryRowContext(ctx, `SELECT created_by FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&cardCreator); err != nil {
		return CardStatementPreview{}, err
	}
	updatePlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:update")
	if err != nil || !updatePlan.Allows(identity.ResourceAttributes{CreatedBy: cardCreator}) {
		return CardStatementPreview{}, identity.ErrForbidden
	}
	card, evidence, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardFields+` FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return CardStatementPreview{}, err
	}
	if err = s.cardEvidence(ctx, tx, actor, workspace, evidence); err != nil && !errors.Is(err, identity.ErrNotFound) {
		return CardStatementPreview{}, err
	}
	if err = s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return CardStatementPreview{}, err
	}
	if input.AdjustmentType == "charge_correction" {
		if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
			return CardStatementPreview{}, err
		}
	}
	var categoryArchived bool
	if input.AdjustmentType == "interest" || input.AdjustmentType == "fee" {
		if input.CategoryID < 0 || (input.Classification != "" && input.Classification != "fixed" && input.Classification != "variable") || (commit && (input.CategoryID == 0 || input.Classification == "")) {
			return CardStatementPreview{}, ErrInvalidInput
		}
		if input.CategoryID != 0 {
			if err = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
				return CardStatementPreview{}, err
			}
			query := `SELECT archived FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2`
			if commit {
				query = `UPDATE transactions_expense_categories SET name=name WHERE workspace_id=$1 AND id=$2 RETURNING archived`
			}
			err = tx.QueryRowContext(ctx, query, workspace, input.CategoryID).Scan(&categoryArchived)
			if errors.Is(err, sql.ErrNoRows) {
				return CardStatementPreview{}, ErrInvalidInput
			}
			if err != nil {
				return CardStatementPreview{}, err
			}
		}
	} else if input.CategoryID != 0 || input.Classification != "" {
		return CardStatementPreview{}, ErrInvalidInput
	}
	issuer, err := transactions.ParseAmount(input.IssuerBalance, card.Currency, input.Locale)
	if err != nil || issuer < 0 {
		return CardStatementPreview{}, ErrInvalidInput
	}
	credit, err := transactions.ParseAmount(input.AvailableCredit, card.Currency, input.Locale)
	if err != nil || credit < 0 {
		return CardStatementPreview{}, ErrInvalidInput
	}
	var minimum *int64
	if input.MinimumPayment != "" {
		value, e := transactions.ParseAmount(input.MinimumPayment, card.Currency, input.Locale)
		if e != nil || value < 0 {
			return CardStatementPreview{}, ErrInvalidInput
		}
		minimum = &value
	}
	hash := cardHash(struct {
		ID, Revision, Issuer, Credit, Category                   int64
		Minimum                                                  *int64
		Date, Rate, Due, Reference, Kind, Classification, Reason string
	}{id, input.Revision, issuer, credit, input.CategoryID, minimum, input.StatementOn, input.AnnualRate, input.DueOn, input.Reference, input.AdjustmentType, input.Classification, input.Reason})
	var previousHash string
	var creator identity.UserID
	var prior CardStatementPreview
	var oldMinimum sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT request_hash,created_by,calculated_balance_minor,issuer_balance_minor,difference_minor,available_credit_minor,minimum_payment_minor FROM finance_card_statements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&previousHash, &creator, &prior.CalculatedBalance, &prior.IssuerBalance, &prior.Difference, &prior.AvailableCredit, &oldMinimum)
	if err == nil {
		if !commit || previousHash != hash || creator != actor.UserID {
			return CardStatementPreview{}, ErrConflict
		}
		prior.Currency, prior.StatementOn, prior.AnnualRate, prior.DueOn, prior.Reference, prior.AdjustmentType, prior.Classification, prior.Reason, prior.Revision, prior.CategoryID = card.Currency, input.StatementOn, input.AnnualRate, input.DueOn, input.Reference, input.AdjustmentType, input.Classification, input.Reason, input.Revision, input.CategoryID
		if oldMinimum.Valid {
			prior.MinimumPayment = &oldMinimum.Int64
		}
		return prior, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CardStatementPreview{}, err
	}
	if categoryArchived {
		return CardStatementPreview{}, ErrInvalidInput
	}
	if card.Revision != input.Revision {
		return CardStatementPreview{}, ErrConflict
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return CardStatementPreview{}, err
	}
	if input.StatementOn < card.OpeningOn || input.StatementOn > today {
		return CardStatementPreview{}, ErrInvalidInput
	}
	var stale bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_statements WHERE workspace_id=$1 AND card_id=$2 AND statement_on>$3 UNION ALL SELECT 1 FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 AND effective_on>$3 UNION ALL SELECT 1 FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 AND effective_on>$3 UNION ALL SELECT 1 FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' AND effective_on>$3 UNION ALL SELECT 1 FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on>$3 UNION ALL SELECT 1 FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND effective_on>$3)`, workspace, id, input.StatementOn).Scan(&stale)
	if err != nil {
		return CardStatementPreview{}, err
	}
	if stale {
		return CardStatementPreview{}, ErrConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT amount FROM (SELECT amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3) events`, workspace, id, input.StatementOn)
	if err != nil {
		return CardStatementPreview{}, err
	}
	total := big.NewInt(card.OpeningAmountMinor)
	for rows.Next() {
		var n int64
		if err = rows.Scan(&n); err != nil {
			rows.Close()
			return CardStatementPreview{}, err
		}
		total.Add(total, big.NewInt(n))
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return CardStatementPreview{}, err
	}
	if err = rows.Close(); err != nil {
		return CardStatementPreview{}, err
	}
	if !total.IsInt64() || total.Sign() < 0 {
		return CardStatementPreview{}, ErrConflict
	}
	calculated := total.Int64()
	difference := issuer - calculated
	if difference == 0 {
		if input.AdjustmentType != "" || input.Reason != "" {
			return CardStatementPreview{}, ErrInvalidInput
		}
	} else if commit || input.AdjustmentType != "" {
		if (commit && input.Reason == "") || !((difference > 0 && (input.AdjustmentType == "interest" || input.AdjustmentType == "fee")) || input.AdjustmentType == "charge_correction") {
			return CardStatementPreview{}, ErrInvalidInput
		}
	}
	result := CardStatementPreview{Currency: card.Currency, StatementOn: input.StatementOn, AnnualRate: input.AnnualRate, DueOn: input.DueOn, Reference: input.Reference, AdjustmentType: input.AdjustmentType, Classification: input.Classification, CategoryID: input.CategoryID, Reason: input.Reason, CalculatedBalance: calculated, IssuerBalance: issuer, Difference: difference, AvailableCredit: credit, MinimumPayment: minimum, Revision: input.Revision}
	if !commit {
		return result, nil
	}
	now := time.Now().UTC()
	var statementID int64
	var category any
	if input.CategoryID != 0 {
		category = input.CategoryID
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_card_statements(workspace_id,card_id,statement_on,calculated_balance_minor,issuer_balance_minor,difference_minor,available_credit_minor,annual_rate,minimum_payment_minor,due_on,reference,adjustment_type,category_id,classification,reason,created_by,created_at,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19) RETURNING id`, workspace, id, input.StatementOn, calculated, issuer, difference, credit, input.AnnualRate, minimum, input.DueOn, input.Reference, input.AdjustmentType, category, input.Classification, input.Reason, actor.UserID, now.Format(time.RFC3339Nano), input.OperationKey, hash).Scan(&statementID)
	if err != nil {
		return CardStatementPreview{}, err
	}
	if difference != 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_card_statement_adjustments(workspace_id,card_id,statement_id,amount_minor,effective_on,adjustment_type,category_id,classification,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, workspace, id, statementID, difference, input.StatementOn, input.AdjustmentType, category, input.Classification, input.Reason, actor.UserID, now.Format(time.RFC3339Nano))
		if err != nil {
			return CardStatementPreview{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_cards SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
		return CardStatementPreview{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.card.statement_confirmed", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_card", TargetKey: id, Action: "finance.card.statement_confirm", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return CardStatementPreview{}, err
	}
	return result, tx.Commit()
}

func (s *Service) ListCardStatements(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) ([]CardStatement, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = s.cardReadPlan(ctx, tx, actor, workspace); err != nil {
		return nil, err
	}
	if err = s.cardPurchaseReadAccess(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	if err = s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.id,s.calculated_balance_minor,s.issuer_balance_minor,s.difference_minor,s.available_credit_minor,s.minimum_payment_minor,c.currency,s.statement_on,s.annual_rate,s.due_on,s.reference,s.adjustment_type,COALESCE(s.category_id,0),s.classification,s.reason,s.created_at FROM finance_card_statements s JOIN finance_cards c ON c.workspace_id=s.workspace_id AND c.id=s.card_id WHERE s.workspace_id=$1 AND s.card_id=$2 ORDER BY s.statement_on,s.id`, workspace, id)
	if err != nil {
		return nil, err
	}
	out := []CardStatement{}
	for rows.Next() {
		var item CardStatement
		var minimum sql.NullInt64
		if err = rows.Scan(&item.ID, &item.CalculatedBalance, &item.IssuerBalance, &item.Difference, &item.AvailableCredit, &minimum, &item.Currency, &item.StatementOn, &item.AnnualRate, &item.DueOn, &item.Reference, &item.AdjustmentType, &item.CategoryID, &item.Classification, &item.Reason, &item.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		if minimum.Valid {
			item.MinimumPayment = &minimum.Int64
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

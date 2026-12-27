package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
	sqlite3 "modernc.org/sqlite/lib"
)

type CardPurchaseCreditInput struct {
	Amount, Locale, EffectiveOn, Reference, Reason, OperationKey, ExpectedCreditableMinor string
	ExpectedCardRevision                                                                  int64
}

type CardPurchaseCreditPreview struct {
	AmountMinor                                                                                         int64
	CreditableBeforeMinor, CreditableAfterMinor, CardBeforeMinor, CardAfterMinor, ExpenseReductionMinor int64
	Currency, EffectiveOn, Reference, Reason, Status                                                    string
}

type CardPurchaseCredit struct {
	ID, CardID, PurchaseID, PayableID, SupplierID int64
	AmountMinor, CreditableAfterMinor             int64
	Currency, EffectiveOn, Reference, Reason      string
	Status, CreatedAt                             string
}

const cardPurchaseCreditFields = `id,card_id,purchase_id,payable_id,supplier_id,amount_minor,currency,effective_on,reference,reason,status,created_at`

func scanCardPurchaseCredit(row interface{ Scan(...any) error }) (CardPurchaseCredit, error) {
	var credit CardPurchaseCredit
	err := row.Scan(&credit.ID, &credit.CardID, &credit.PurchaseID, &credit.PayableID, &credit.SupplierID, &credit.AmountMinor, &credit.Currency, &credit.EffectiveOn, &credit.Reference, &credit.Reason, &credit.Status, &credit.CreatedAt)
	return credit, err
}

func (s *Service) PreviewCardPurchaseCredit(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, payableID, purchaseID int64, input CardPurchaseCreditInput) (CardPurchaseCreditPreview, error) {
	preview, _, err := s.cardPurchaseCredit(ctx, actor, workspace, payableID, purchaseID, input, false)
	return preview, err
}

func (s *Service) CreditCardPurchase(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, payableID, purchaseID int64, input CardPurchaseCreditInput) (CardPurchaseCredit, error) {
	for attempt := 0; ; attempt++ {
		_, credit, err := s.cardPurchaseCredit(ctx, actor, workspace, payableID, purchaseID, input, true)
		if err == nil {
			return credit, nil
		}
		var state interface{ SQLState() string }
		var sqliteErr interface{ Code() int }
		retrySQL := errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "23505" || state.SQLState() == "40P01")
		retrySQLite := errors.As(err, &sqliteErr) && (sqliteErr.Code()&0xff == sqlite3.SQLITE_BUSY || sqliteErr.Code()&0xff == sqlite3.SQLITE_LOCKED)
		if attempt == 2 || (!retrySQL && !retrySQLite) {
			return CardPurchaseCredit{}, err
		}
		select {
		case <-ctx.Done():
			return CardPurchaseCredit{}, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 10 * time.Millisecond):
		}
	}
}

func (s *Service) cardPurchaseCredit(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, payableID, purchaseID int64, input CardPurchaseCreditInput, commit bool) (CardPurchaseCreditPreview, CardPurchaseCredit, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	expected, err := strconv.ParseInt(input.ExpectedCreditableMinor, 10, 64)
	if payableID <= 0 || purchaseID <= 0 || input.ExpectedCardRevision < 1 || err != nil || expected < 0 || input.Reference == "" || !validText(input.Reference, 200) || !validText(input.Reason, 1000) || !validReceivableDate(input.EffectiveOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrInvalidInput
	}
	input.ExpectedCreditableMinor = strconv.FormatInt(expected, 10)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	var supplierID int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING supplier_id`, workspace, payableID).Scan(&supplierID)
	if errors.Is(err, sql.ErrNoRows) {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, identity.ErrNotFound
	}
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, payableID); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	var cardID, purchaseAmount int64
	var currency, purchaseDate string
	var corrected, payableCanceled bool
	err = tx.QueryRowContext(ctx, `SELECT p.card_id,p.amount_minor,p.currency,p.effective_on,EXISTS(SELECT 1 FROM finance_card_payable_purchases c WHERE c.workspace_id=p.workspace_id AND c.correction_of=p.id),pr.canceled FROM finance_card_payable_purchases p JOIN finance_payables pr ON pr.workspace_id=p.workspace_id AND pr.id=p.payable_id WHERE p.workspace_id=$1 AND p.payable_id=$2 AND p.id=$3 AND p.correction_of IS NULL`, workspace, payableID, purchaseID).Scan(&cardID, &purchaseAmount, &currency, &purchaseDate, &corrected, &payableCanceled)
	if errors.Is(err, sql.ErrNoRows) {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, identity.ErrNotFound
	}
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	var locked int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_cards SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, cardID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, identity.ErrNotFound
	}
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	card, err := s.CardForPurchaseInTx(ctx, tx, actor, workspace, cardID)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if err = s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, cardID); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	inventory, err := s.creditInventoryAccess(ctx, tx, actor, workspace, payableID)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, currency, input.Locale)
	if err != nil || amount <= 0 {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	hash := payableHash(struct {
		Kind                  string
		PayableID, PurchaseID int64
		Input                 CardPurchaseCreditInput
	}{"card_purchase_credit", payableID, purchaseID, input})
	if commit {
		var oldHash, snapshot string
		var creator identity.UserID
		err = tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by FROM finance_card_payable_credits WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldHash, &snapshot, &creator)
		if err == nil {
			if oldHash != hash || creator != actor.UserID {
				return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrConflict
			}
			var credit CardPurchaseCredit
			if err = json.Unmarshal([]byte(snapshot), &credit); err != nil {
				return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
			}
			return CardPurchaseCreditPreview{}, credit, tx.Commit()
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
		}
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if card.Currency != currency || card.Revision != input.ExpectedCardRevision || corrected || payableCanceled {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrConflict
	}
	var prior int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_card_payable_credits WHERE workspace_id=$1 AND purchase_id=$2`, workspace, purchaseID).Scan(&prior); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if prior < 0 || prior > purchaseAmount {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrConflict
	}
	creditableBefore := purchaseAmount - prior
	if input.ExpectedCreditableMinor != strconv.FormatInt(creditableBefore, 10) || amount > creditableBefore {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrConflict
	}
	if input.EffectiveOn < purchaseDate || input.EffectiveOn < card.OpeningOn || input.EffectiveOn > today || (input.EffectiveOn < today && input.Reason == "") {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrInvalidInput
	}
	if err = cardStatementBoundary(ctx, tx, workspace, cardID, input.EffectiveOn); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	var duplicate bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_payable_credits WHERE workspace_id=$1 AND supplier_id=$2 AND reference=$3)
		OR EXISTS(SELECT 1 FROM finance_payable_credits WHERE workspace_id=$1 AND supplier_id=$2 AND reference=$3 AND correction_of IS NULL)`, workspace, supplierID, input.Reference).Scan(&duplicate); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if duplicate {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, ErrConflict
	}
	currentLiability, err := cardLiabilityAsOf(ctx, tx, workspace, cardID, card.OpeningAmountMinor, card.OpeningOn, today)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	capacity, err := cardCreditCapacity(ctx, tx, workspace, cardID, card.OpeningAmountMinor, card.OpeningOn, input.EffectiveOn, today)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	status := "applied"
	if inventory || amount > capacity {
		status = "pending_review"
	}
	creditableAfter := creditableBefore - amount
	cardAfter := currentLiability
	expenseReduction := int64(0)
	if status == "applied" {
		cardAfter = currentLiability - amount
		expenseReduction = amount
	}
	preview := CardPurchaseCreditPreview{
		AmountMinor:           amount,
		Currency:              currency,
		EffectiveOn:           input.EffectiveOn,
		Reference:             input.Reference,
		Reason:                input.Reason,
		Status:                status,
		CreditableBeforeMinor: creditableBefore,
		CreditableAfterMinor:  creditableAfter,
		CardBeforeMinor:       currentLiability,
		CardAfterMinor:        cardAfter,
		ExpenseReductionMinor: expenseReduction,
	}
	if !commit {
		return preview, CardPurchaseCredit{}, nil
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var creditID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_card_payable_credits(workspace_id,card_id,purchase_id,payable_id,supplier_id,reference,amount_minor,currency,effective_on,status,reason,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'{}') RETURNING id`, workspace, cardID, purchaseID, payableID, supplierID, input.Reference, amount, currency, input.EffectiveOn, status, input.Reason, actor.UserID, created, input.OperationKey, hash).Scan(&creditID)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if status == "applied" {
		if err = validateCardPurchaseTimeline(ctx, tx, workspace, cardID); err != nil {
			return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
		}
	}
	credit := CardPurchaseCredit{
		ID:                   creditID,
		CardID:               cardID,
		PurchaseID:           purchaseID,
		PayableID:            payableID,
		SupplierID:           supplierID,
		AmountMinor:          amount,
		CreditableAfterMinor: creditableAfter,
		Currency:             currency,
		EffectiveOn:          input.EffectiveOn,
		Reference:            input.Reference,
		Reason:               input.Reason,
		Status:               status,
		CreatedAt:            created,
	}
	body, err := json.Marshal(credit)
	if err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_card_payable_credits SET result_json=$1 WHERE workspace_id=$2 AND id=$3`, string(body), workspace, creditID); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_cards SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, cardID); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.card_purchase.credit_recorded", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_card_purchase_credit", TargetKey: creditID, Action: "finance.card_purchase.credit", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return CardPurchaseCreditPreview{}, CardPurchaseCredit{}, err
	}
	return preview, credit, tx.Commit()
}

func cardLiabilityAsOf(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, cardID, opening int64, openingOn, asOf string) (int64, error) {
	total := big.NewInt(0)
	if openingOn <= asOf {
		total.SetInt64(opening)
	}
	rows, err := tx.QueryContext(ctx, `SELECT amount FROM (SELECT amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3) events`, workspace, cardID, asOf)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var amount int64
		if err = rows.Scan(&amount); err != nil {
			return 0, err
		}
		total.Add(total, big.NewInt(amount))
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if !total.IsInt64() || total.Sign() < 0 {
		return 0, ErrConflict
	}
	return total.Int64(), nil
}

func cardCreditCapacity(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, cardID, opening int64, openingOn, effectiveOn, today string) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT effective_on,amount FROM (SELECT effective_on,amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT effective_on,-amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' AND effective_on<=$3 UNION ALL SELECT effective_on,-amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT effective_on,amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3) events ORDER BY effective_on`, workspace, cardID, today)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	total := big.NewInt(0)
	if openingOn <= today {
		total.SetInt64(opening)
	}
	dayTotal := new(big.Int)
	var day string
	var minimum int64
	hasMinimum := false
	validate := func() error {
		if !total.IsInt64() || total.Sign() < 0 {
			return ErrConflict
		}
		return nil
	}
	record := func() error {
		if err = validate(); err != nil {
			return err
		}
		value := total.Int64()
		if !hasMinimum || value < minimum {
			minimum, hasMinimum = value, true
		}
		return nil
	}
	flush := func() error {
		if day == "" {
			return nil
		}
		total.Add(total, dayTotal)
		dayTotal.SetInt64(0)
		return validate()
	}
	for rows.Next() {
		var date string
		var amount int64
		if err = rows.Scan(&date, &amount); err != nil {
			return 0, err
		}
		if day == "" {
			if date > effectiveOn {
				if err = record(); err != nil {
					return 0, err
				}
			}
		} else if date != day {
			previous := day
			if err = flush(); err != nil {
				return 0, err
			}
			if previous >= effectiveOn || date > effectiveOn {
				if err = record(); err != nil {
					return 0, err
				}
			}
		}
		day = date
		dayTotal.Add(dayTotal, big.NewInt(amount))
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if day != "" {
		if err = flush(); err != nil {
			return 0, err
		}
		if day >= effectiveOn {
			if err = record(); err != nil {
				return 0, err
			}
		}
	}
	if err = record(); err != nil {
		return 0, err
	}
	return minimum, nil
}

func (s *Service) CardPurchaseCredits(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, payableID int64) ([]CardPurchaseCredit, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return nil, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM finance_payables WHERE workspace_id=$1 AND id=$2`, workspace, payableID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, identity.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, payableID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+cardPurchaseCreditFields+` FROM finance_card_payable_credits WHERE workspace_id=$1 AND payable_id=$2 ORDER BY id`, workspace, payableID)
	if err != nil {
		return nil, err
	}
	credits := []CardPurchaseCredit{}
	for rows.Next() {
		credit, scanErr := scanCardPurchaseCredit(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		credits = append(credits, credit)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return credits, tx.Commit()
}

func (s *Service) ListCardPurchaseCredits(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) ([]CardPurchaseCredit, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return nil, err
	}
	if err = s.cardPurchaseReadAccess(ctx, tx, actor, workspace, cardID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+cardPurchaseCreditFields+` FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 ORDER BY id`, workspace, cardID)
	if err != nil {
		return nil, err
	}
	credits := []CardPurchaseCredit{}
	for rows.Next() {
		credit, scanErr := scanCardPurchaseCredit(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		credits = append(credits, credit)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	for _, credit := range credits {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, credit.PayableID); err != nil {
			return nil, err
		}
	}
	return credits, tx.Commit()
}

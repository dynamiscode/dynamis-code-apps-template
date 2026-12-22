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

type CardPaymentInput struct {
	AccountID                                                                                                          int64
	Amount, Locale, EffectiveOn, Reference, Reason, OperationKey, ExpectedAccountBalanceMinor, ExpectedAccountRevision string
	Revision                                                                                                           int64
}

type CardPaymentPreview struct {
	Currency, EffectiveOn, AccountBeforeMinor, AccountRevision           string
	Amount, AccountBefore, AccountAfter, CardBefore, CardAfter, Revision int64
}

type CardPayment struct {
	ID, AccountID, AmountMinor, MovementID              int64
	Currency, EffectiveOn, Reference, Reason, CreatedAt string
}

func (s *Service) cardPaymentRelatedAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) error {
	var missing bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_payments p WHERE p.workspace_id=$1 AND p.card_id=$2 AND NOT EXISTS(SELECT 1 FROM finance_account_movements m WHERE m.workspace_id=p.workspace_id AND m.account_id=p.account_id AND m.source_type='card_payment' AND m.source_id=CAST(p.id AS TEXT) AND m.amount_minor=-p.amount_minor AND m.effective_on=p.effective_on AND m.created_by=p.created_by AND m.created_at=p.created_at AND m.operation_key=p.operation_key))`, workspace, cardID).Scan(&missing); err != nil {
		return err
	}
	if missing {
		return identity.ErrForbidden
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT account_id FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2`, workspace, cardID)
	if err != nil {
		return err
	}
	var accounts []int64
	for rows.Next() {
		var account int64
		if err := rows.Scan(&account); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, account)
	}
	err = rows.Err()
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:read")
	if err != nil {
		return err
	}
	for _, account := range accounts {
		var creator identity.UserID
		if err := tx.QueryRowContext(ctx, `SELECT created_by FROM finance_accounts WHERE workspace_id=$1 AND id=$2`, workspace, account).Scan(&creator); err != nil {
			return err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			return identity.ErrForbidden
		}
		if err := s.requireKnownSources(ctx, tx, actor, workspace, account); err != nil {
			return err
		}
		if err := requireAccountStripeEvidence(ctx, tx, workspace, account); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListCardPayments(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) ([]CardPayment, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := s.cardReadPlan(ctx, tx, actor, workspace); err != nil {
		return nil, err
	}
	if err := s.cardPurchaseReadAccess(ctx, tx, actor, workspace, cardID); err != nil {
		return nil, err
	}
	if err := s.cardPaymentRelatedAccess(ctx, tx, actor, workspace, cardID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.account_id,p.amount_minor,p.currency,p.effective_on,p.reference,p.reason,p.created_at,COALESCE(m.id,0) FROM finance_card_payments p LEFT JOIN finance_account_movements m ON m.workspace_id=p.workspace_id AND m.account_id=p.account_id AND m.source_type='card_payment' AND m.source_id=CAST(p.id AS TEXT) WHERE p.workspace_id=$1 AND p.card_id=$2 ORDER BY p.effective_on,p.id`, workspace, cardID)
	if err != nil {
		return nil, err
	}
	payments := []CardPayment{}
	for rows.Next() {
		var p CardPayment
		if err := rows.Scan(&p.ID, &p.AccountID, &p.AmountMinor, &p.Currency, &p.EffectiveOn, &p.Reference, &p.Reason, &p.CreatedAt, &p.MovementID); err != nil {
			rows.Close()
			return nil, err
		}
		payments = append(payments, p)
	}
	err = rows.Err()
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	return payments, tx.Commit()
}

func (s *Service) PreviewCardPayment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cardID int64, input CardPaymentInput) (CardPaymentPreview, error) {
	ctx = withReadFeatureAccess(ctx)
	return s.cardPayment(ctx, actor, workspace, cardID, input, false)
}

func (s *Service) PayCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cardID int64, input CardPaymentInput) (CardPaymentPreview, error) {
	for attempt := 0; ; attempt++ {
		preview, err := s.cardPayment(ctx, actor, workspace, cardID, input, true)
		var state interface{ SQLState() string }
		var sqliteError interface{ Code() int }
		retrySQL := errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "23505" || state.SQLState() == "40P01")
		retrySQLite := errors.As(err, &sqliteError) && (sqliteError.Code()&0xff == sqlite3.SQLITE_BUSY || sqliteError.Code()&0xff == sqlite3.SQLITE_LOCKED)
		if attempt == 2 || (!retrySQL && !retrySQLite) {
			return preview, err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return CardPaymentPreview{}, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) cardPayment(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cardID int64, input CardPaymentInput, commit bool) (CardPaymentPreview, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if cardID <= 0 || input.AccountID <= 0 || input.Revision <= 0 || !validReceivableDate(input.EffectiveOn) || input.Reference == "" || !validText(input.Reference, 200) || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return CardPaymentPreview{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CardPaymentPreview{}, err
	}
	defer tx.Rollback()
	if _, err := s.cardReadPlan(ctx, tx, actor, workspace); err != nil {
		return CardPaymentPreview{}, err
	}
	var currency, opening string
	var archived bool
	var ignored, accountRevision int64
	query := `SELECT currency,opening_on,archived,revision FROM finance_accounts WHERE workspace_id=$1 AND id=$2`
	if commit {
		query = `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,opening_on,archived,revision`
	}
	err = tx.QueryRowContext(ctx, query, workspace, input.AccountID).Scan(&currency, &opening, &archived, &accountRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return CardPaymentPreview{}, identity.ErrNotFound
	}
	if err != nil {
		return CardPaymentPreview{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:read")
	if err != nil {
		return CardPaymentPreview{}, err
	}
	var accountCreator identity.UserID
	if err := tx.QueryRowContext(ctx, `SELECT created_by FROM finance_accounts WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID).Scan(&accountCreator); err != nil {
		return CardPaymentPreview{}, err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: accountCreator}) {
		return CardPaymentPreview{}, identity.ErrForbidden
	}
	updatePlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:update")
	if err != nil || !updatePlan.Allows(identity.ResourceAttributes{CreatedBy: accountCreator}) {
		return CardPaymentPreview{}, identity.ErrForbidden
	}
	if err := s.requireKnownSources(ctx, tx, actor, workspace, input.AccountID); err != nil {
		return CardPaymentPreview{}, err
	}
	if err := requireAccountStripeEvidence(ctx, tx, workspace, input.AccountID); err != nil {
		return CardPaymentPreview{}, err
	}
	if commit {
		if err := tx.QueryRowContext(ctx, `UPDATE finance_cards SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, cardID).Scan(&ignored); errors.Is(err, sql.ErrNoRows) {
			return CardPaymentPreview{}, identity.ErrNotFound
		} else if err != nil {
			return CardPaymentPreview{}, err
		}
	}
	card, _, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardFields+` FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, cardID))
	if err != nil {
		return CardPaymentPreview{}, err
	}
	if err := s.cardPurchaseReadAccess(ctx, tx, actor, workspace, cardID); err != nil {
		return CardPaymentPreview{}, err
	}
	var cardCreator identity.UserID
	if err := tx.QueryRowContext(ctx, `SELECT created_by FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, cardID).Scan(&cardCreator); err != nil {
		return CardPaymentPreview{}, err
	}
	if !updatePlan.Allows(identity.ResourceAttributes{CreatedBy: cardCreator}) {
		return CardPaymentPreview{}, identity.ErrForbidden
	}
	if err := s.setCardLiability(ctx, tx, actor, workspace, &card); err != nil {
		return CardPaymentPreview{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, card.Currency, input.Locale)
	if err != nil || amount <= 0 {
		return CardPaymentPreview{}, ErrInvalidInput
	}
	var expectedBalance int64
	if input.ExpectedAccountBalanceMinor != "" {
		expectedBalance, err = strconv.ParseInt(input.ExpectedAccountBalanceMinor, 10, 64)
		if err != nil || expectedBalance < 0 {
			return CardPaymentPreview{}, ErrInvalidInput
		}
		input.ExpectedAccountBalanceMinor = strconv.FormatInt(expectedBalance, 10)
	} else if commit {
		return CardPaymentPreview{}, ErrInvalidInput
	}
	var expectedRevision int64
	if input.ExpectedAccountRevision != "" {
		expectedRevision, err = strconv.ParseInt(input.ExpectedAccountRevision, 10, 64)
		if err != nil || expectedRevision < 1 {
			return CardPaymentPreview{}, ErrInvalidInput
		}
		input.ExpectedAccountRevision = strconv.FormatInt(expectedRevision, 10)
	} else if commit {
		return CardPaymentPreview{}, ErrInvalidInput
	}
	hash := cardHash(struct {
		CardID, AccountID, Amount, Revision                                                  int64
		EffectiveOn, Reference, Reason, ExpectedAccountBalanceMinor, ExpectedAccountRevision string
	}{cardID, input.AccountID, amount, input.Revision, input.EffectiveOn, input.Reference, input.Reason, input.ExpectedAccountBalanceMinor, input.ExpectedAccountRevision})
	var oldHash, snapshot string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by FROM finance_card_payments WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldHash, &snapshot, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return CardPaymentPreview{}, ErrConflict
		}
		var preview CardPaymentPreview
		if err := json.Unmarshal([]byte(snapshot), &preview); err != nil {
			return CardPaymentPreview{}, err
		}
		return preview, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CardPaymentPreview{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return CardPaymentPreview{}, err
	}
	if archived || currency != card.Currency || card.Revision != input.Revision || (input.ExpectedAccountRevision != "" && accountRevision != expectedRevision) {
		return CardPaymentPreview{}, ErrConflict
	}
	if input.EffectiveOn < opening || input.EffectiveOn < card.OpeningOn || input.EffectiveOn > today || (input.EffectiveOn < today && input.Reason == "") {
		return CardPaymentPreview{}, ErrInvalidInput
	}
	var closed, used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_statements WHERE workspace_id=$1 AND card_id=$2 AND statement_on >= $3), EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$4)`, workspace, cardID, input.EffectiveOn, input.OperationKey).Scan(&closed, &used); err != nil {
		return CardPaymentPreview{}, err
	}
	if closed || used {
		return CardPaymentPreview{}, ErrConflict
	}
	accountBefore, err := cardPaymentTimeline(ctx, tx, `SELECT effective_on,amount_minor FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2 ORDER BY effective_on,id`, workspace, input.AccountID, 0, input.EffectiveOn, amount)
	if err != nil {
		return CardPaymentPreview{}, err
	}
	cardBefore, err := cardPaymentTimeline(ctx, tx, `SELECT effective_on,amount FROM (SELECT effective_on,amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT effective_on,-amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' UNION ALL SELECT effective_on,-amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT effective_on,amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2) events ORDER BY effective_on`, workspace, cardID, card.OpeningAmountMinor, input.EffectiveOn, amount)
	if err != nil {
		return CardPaymentPreview{}, err
	}
	if input.ExpectedAccountBalanceMinor != "" && accountBefore != expectedBalance {
		return CardPaymentPreview{}, ErrConflict
	}
	preview := CardPaymentPreview{Currency: card.Currency, EffectiveOn: input.EffectiveOn, Amount: amount, AccountBefore: accountBefore, AccountBeforeMinor: strconv.FormatInt(accountBefore, 10), AccountRevision: strconv.FormatInt(accountRevision, 10), AccountAfter: accountBefore - amount, CardBefore: cardBefore, CardAfter: cardBefore - amount, Revision: card.Revision}
	if !commit {
		return preview, tx.Commit()
	}
	body, err := json.Marshal(preview)
	if err != nil {
		return CardPaymentPreview{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var paymentID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_card_payments(workspace_id,card_id,account_id,amount_minor,currency,effective_on,reference,reason,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, workspace, cardID, input.AccountID, amount, card.Currency, input.EffectiveOn, input.Reference, input.Reason, actor.UserID, created, input.OperationKey, hash, string(body)).Scan(&paymentID)
	if err != nil {
		return CardPaymentPreview{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'card_payment',$5,$6,$7,$8)`, workspace, input.AccountID, -amount, input.EffectiveOn, strconv.FormatInt(paymentID, 10), actor.UserID, created, input.OperationKey)
	if err != nil {
		return CardPaymentPreview{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
		return CardPaymentPreview{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE finance_cards SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, cardID); err != nil {
		return CardPaymentPreview{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.card.paid", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_card", TargetKey: cardID, Action: "finance.card.pay", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return CardPaymentPreview{}, err
	}
	return preview, tx.Commit()
}

// cardPaymentTimeline verifies the full timeline, including later entries affected by a backdated payment.
func cardPaymentTimeline(ctx context.Context, tx *sql.Tx, query string, workspace identity.WorkspaceID, id, opening int64, effective string, amount int64) (int64, error) {
	rows, err := tx.QueryContext(ctx, query, workspace, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	total := big.NewInt(opening)
	dayTotal := new(big.Int)
	debit := big.NewInt(amount)
	var day string
	var before int64
	applied := false
	flush := func() error {
		total.Add(total, dayTotal)
		dayTotal.SetInt64(0)
		if !applied && day >= effective {
			if !total.IsInt64() || total.Sign() < 0 {
				return ErrConflict
			}
			before = total.Int64()
			total.Sub(total, debit)
			applied = true
		}
		if !total.IsInt64() || total.Sign() < 0 {
			return ErrConflict
		}
		return nil
	}
	for rows.Next() {
		var date string
		var delta int64
		if err := rows.Scan(&date, &delta); err != nil {
			return 0, err
		}
		if day != "" && date != day {
			if err := flush(); err != nil {
				return 0, err
			}
		}
		if !applied && date > effective {
			if !total.IsInt64() || total.Sign() < 0 {
				return 0, ErrConflict
			}
			before = total.Int64()
			total.Sub(total, debit)
			applied = true
			if total.Sign() < 0 {
				return 0, ErrConflict
			}
		}
		day = date
		dayTotal.Add(dayTotal, big.NewInt(delta))
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if day != "" {
		if err := flush(); err != nil {
			return 0, err
		}
	}
	if !applied {
		if !total.IsInt64() || total.Sign() < 0 {
			return 0, ErrConflict
		}
		before = total.Int64()
		total.Sub(total, debit)
		if total.Sign() < 0 {
			return 0, ErrConflict
		}
	}
	return before, nil
}

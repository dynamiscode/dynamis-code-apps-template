package finance

import (
	"context"
	"database/sql"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type CardPayablePurchaseInput struct {
	PayableID, CardID                                                                                int64
	Amount, Currency, Locale, EffectiveOn, Reference, Reason, OperationKey, ExpectedOutstandingMinor string
	ExpectedCardRevision                                                                             int64
}

type CardPayablePurchaseCorrection struct {
	EffectiveOn, Reason, OperationKey, ExpectedOutstandingMinor string
	ExpectedCardRevision                                        int64
}

type CardPayablePurchase struct {
	ID, CardID, PayableID, AmountMinor                  int64
	CreditableMinor                                     int64
	Currency, EffectiveOn, Reference, Reason, CreatedAt string
	CorrectionOn, CorrectionReason                      string
	Corrected, HasCredits                               bool
}

func (s *Service) PurchasePayableWithCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CardPayablePurchaseInput) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) {
		input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
		input.Reference = strings.TrimSpace(input.Reference)
		input.Reason = strings.TrimSpace(input.Reason)
		input.OperationKey = strings.TrimSpace(input.OperationKey)
		amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
		expected, e := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64)
		if err != nil || amount <= 0 || e != nil || expected < 0 || input.PayableID <= 0 || input.CardID <= 0 || input.ExpectedCardRevision < 1 || !validReceivableDate(input.EffectiveOn) || input.Reference == "" || !validText(input.Reference, 200) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.Reason, 1000) {
			return Payable{}, ErrInvalidInput
		}
		input.Amount = strconv.FormatInt(amount, 10)
		input.Locale = ""
		input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
		hash := payableHash(struct {
			Kind  string
			Input CardPayablePurchaseInput
		}{"card_purchase", input})
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return Payable{}, err
		}
		defer tx.Rollback()
		if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
			return Payable{}, err
		}
		var locked int64
		if err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, input.PayableID).Scan(&locked); errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		} else if err != nil {
			return Payable{}, err
		}
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, input.PayableID); err != nil {
			return Payable{}, err
		}
		if err = tx.QueryRowContext(ctx, `UPDATE finance_cards SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, input.CardID).Scan(&locked); errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		} else if err != nil {
			return Payable{}, err
		}
		card, err := s.CardForPurchaseInTx(ctx, tx, actor, workspace, input.CardID)
		if err != nil {
			return Payable{}, err
		}
		old, found, err := payableOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
		if err != nil {
			return Payable{}, err
		}
		if found {
			return old, tx.Commit()
		}
		today, err := workspaceToday(ctx, tx, workspace)
		if err != nil {
			return Payable{}, err
		}
		p, err := payableRead(ctx, tx, workspace, input.PayableID, today)
		if err != nil {
			return p, err
		}
		if p.Status == "canceled" || p.Currency != input.Currency || card.Currency != p.Currency || card.Revision != input.ExpectedCardRevision || p.OutstandingMinor != expected || amount > expected {
			return Payable{}, ErrConflict
		}
		if input.EffectiveOn < p.EffectiveOn || input.EffectiveOn < card.OpeningOn || input.EffectiveOn > today || (input.EffectiveOn < today && input.Reason == "") {
			return Payable{}, ErrInvalidInput
		}
		if err = cardStatementBoundary(ctx, tx, workspace, input.CardID, input.EffectiveOn); err != nil {
			return Payable{}, err
		}
		var duplicate, unresolved bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_payable_purchases WHERE workspace_id=$1 AND reference=$2 AND correction_of IS NULL), EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$3 AND revision>1 AND correction_on IS NULL)`, workspace, input.Reference, p.ID).Scan(&duplicate, &unresolved); err != nil {
			return Payable{}, err
		}
		if duplicate || unresolved {
			return Payable{}, ErrConflict
		}
		now := time.Now().UTC()
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_card_payable_purchases(workspace_id,card_id,payable_id,amount_minor,currency,effective_on,reference,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, workspace, input.CardID, p.ID, amount, p.Currency, input.EffectiveOn, input.Reference, input.Reason, actor.UserID, now.Format(time.RFC3339Nano))
		if err != nil {
			return Payable{}, err
		}
		if err = validatePayableTimeline(ctx, tx, workspace, p.ID); err != nil {
			return Payable{}, err
		}
		if err = validateCardPurchaseTimeline(ctx, tx, workspace, input.CardID); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, p.ID); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_cards SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.CardID); err != nil {
			return Payable{}, err
		}
		p, err = payableRead(ctx, tx, workspace, p.ID, today)
		if err != nil {
			return p, err
		}
		if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
			return p, err
		}
		if err = payableAudit(ctx, s, tx, actor, workspace, p.ID, "card_purchase", now); err != nil {
			return p, err
		}
		return p, tx.Commit()
	})
}

func (s *Service) CorrectCardPayablePurchase(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, purchaseID int64, input CardPayablePurchaseCorrection) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) {
		input.Reason = strings.TrimSpace(input.Reason)
		input.OperationKey = strings.TrimSpace(input.OperationKey)
		expected, err := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64)
		if err != nil || expected < 0 || purchaseID <= 0 || input.ExpectedCardRevision < 1 || !validReceivableDate(input.EffectiveOn) || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
			return Payable{}, ErrInvalidInput
		}
		input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
		hash := payableHash(struct {
			Kind  string
			ID    int64
			Input CardPayablePurchaseCorrection
		}{"card_purchase_correction", purchaseID, input})
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return Payable{}, err
		}
		defer tx.Rollback()
		if err = s.payableAccess(ctx, tx, actor, workspace, "payables:update"); err != nil {
			return Payable{}, err
		}
		if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
			return Payable{}, err
		}
		var pID, cardID, amount int64
		var currency, date, ref string
		var corrected, hasCredits bool
		err = tx.QueryRowContext(ctx, `SELECT p.payable_id,p.card_id,p.amount_minor,p.currency,p.effective_on,p.reference,EXISTS(SELECT 1 FROM finance_card_payable_purchases c WHERE c.workspace_id=p.workspace_id AND c.correction_of=p.id),EXISTS(SELECT 1 FROM finance_card_payable_credits c WHERE c.workspace_id=p.workspace_id AND c.purchase_id=p.id) FROM finance_card_payable_purchases p WHERE p.workspace_id=$1 AND p.id=$2 AND p.correction_of IS NULL`, workspace, purchaseID).Scan(&pID, &cardID, &amount, &currency, &date, &ref, &corrected, &hasCredits)
		if errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		}
		if err != nil {
			return Payable{}, err
		}
		var locked int64
		if err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, pID).Scan(&locked); err != nil {
			return Payable{}, err
		}
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, pID); err != nil {
			return Payable{}, err
		}
		if err = tx.QueryRowContext(ctx, `UPDATE finance_cards SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, cardID).Scan(&locked); err != nil {
			return Payable{}, err
		}
		card, err := s.CardForPurchaseInTx(ctx, tx, actor, workspace, cardID)
		if err != nil {
			return Payable{}, err
		}
		old, found, err := payableOperation(ctx, tx, actor, workspace, input.OperationKey, hash)
		if err != nil {
			return Payable{}, err
		}
		if found {
			return old, tx.Commit()
		}
		today, err := workspaceToday(ctx, tx, workspace)
		if err != nil {
			return Payable{}, err
		}
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_payable_credits WHERE workspace_id=$1 AND purchase_id=$2)`, workspace, purchaseID).Scan(&hasCredits); err != nil {
			return Payable{}, err
		}
		p, err := payableRead(ctx, tx, workspace, pID, today)
		if err != nil {
			return p, err
		}
		if corrected || hasCredits || p.Status == "canceled" || p.OutstandingMinor != expected || card.Revision != input.ExpectedCardRevision {
			return Payable{}, ErrConflict
		}
		if input.EffectiveOn < date || input.EffectiveOn > today {
			return Payable{}, ErrInvalidInput
		}
		if err = cardStatementBoundary(ctx, tx, workspace, cardID, input.EffectiveOn); err != nil {
			return Payable{}, err
		}
		var unresolved bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND revision>1 AND correction_on IS NULL)`, workspace, pID).Scan(&unresolved); err != nil {
			return Payable{}, err
		}
		if unresolved {
			return Payable{}, ErrConflict
		}
		now := time.Now().UTC()
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_card_payable_purchases(workspace_id,card_id,payable_id,amount_minor,currency,effective_on,reference,correction_of,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, workspace, cardID, pID, amount, currency, input.EffectiveOn, ref, purchaseID, input.Reason, actor.UserID, now.Format(time.RFC3339Nano))
		if err != nil {
			return Payable{}, err
		}
		if err = validatePayableTimeline(ctx, tx, workspace, pID); err != nil {
			return Payable{}, err
		}
		if err = validateCardPurchaseTimeline(ctx, tx, workspace, cardID); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, pID); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_cards SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, cardID); err != nil {
			return Payable{}, err
		}
		p, err = payableRead(ctx, tx, workspace, pID, today)
		if err != nil {
			return p, err
		}
		if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
			return p, err
		}
		if err = payableAudit(ctx, s, tx, actor, workspace, pID, "card_purchase_corrected", now); err != nil {
			return p, err
		}
		return p, tx.Commit()
	})
}

func validateCardPurchaseTimeline(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, cardID int64) error {
	var opening int64
	if err := tx.QueryRowContext(ctx, `SELECT opening_amount_minor FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, cardID).Scan(&opening); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT effective_on,amount FROM (SELECT effective_on,amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT effective_on,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT effective_on,-amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' UNION ALL SELECT effective_on,-amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT effective_on,amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2) events ORDER BY effective_on`, workspace, cardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	total := big.NewInt(opening)
	var date string
	var day int64
	sum := new(big.Int)
	for rows.Next() {
		var d string
		if err := rows.Scan(&d, &day); err != nil {
			return err
		}
		if date != "" && d != date {
			total.Add(total, sum)
			if total.Sign() < 0 || !total.IsInt64() {
				return ErrConflict
			}
			sum.SetInt64(0)
		}
		date = d
		sum.Add(sum, big.NewInt(day))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	total.Add(total, sum)
	if total.Sign() < 0 || !total.IsInt64() {
		return ErrConflict
	}
	return nil
}

func (s *Service) ListCardPayablePurchases(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) ([]CardPayablePurchase, error) {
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
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.card_id,p.payable_id,p.amount_minor,p.currency,p.effective_on,p.reference,p.reason,p.created_at,c.id IS NOT NULL,COALESCE(c.effective_on,''),COALESCE(c.reason,''),p.amount_minor-COALESCE((SELECT SUM(x.amount_minor) FROM finance_card_payable_credits x WHERE x.workspace_id=p.workspace_id AND x.purchase_id=p.id),0),EXISTS(SELECT 1 FROM finance_card_payable_credits x WHERE x.workspace_id=p.workspace_id AND x.purchase_id=p.id) FROM finance_card_payable_purchases p LEFT JOIN finance_card_payable_purchases c ON c.workspace_id=p.workspace_id AND c.correction_of=p.id WHERE p.workspace_id=$1 AND p.card_id=$2 AND p.correction_of IS NULL ORDER BY p.id`, workspace, cardID)
	if err != nil {
		return nil, err
	}
	out := []CardPayablePurchase{}
	for rows.Next() {
		var p CardPayablePurchase
		if err = rows.Scan(&p.ID, &p.CardID, &p.PayableID, &p.AmountMinor, &p.Currency, &p.EffectiveOn, &p.Reference, &p.Reason, &p.CreatedAt, &p.Corrected, &p.CorrectionOn, &p.CorrectionReason, &p.CreditableMinor, &p.HasCredits); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	for _, p := range out {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, p.PayableID); err != nil {
			return nil, err
		}
	}
	return out, tx.Commit()
}

func (s *Service) setCardLiability(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, card *Card) error {
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return err
	}
	card.LiabilityAsOf = today
	if err = s.cardLiabilityRelatedAccess(ctx, tx, actor, workspace, card.ID); err != nil {
		return err
	}
	total := big.NewInt(0)
	if card.OpeningOn <= today {
		total.SetInt64(card.OpeningAmountMinor)
	}
	rows, err := tx.QueryContext(ctx, `SELECT amount FROM (SELECT amount_minor AS amount FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' AND effective_on<=$3 UNION ALL SELECT -amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3 UNION ALL SELECT amount_minor FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND effective_on<=$3) events`, workspace, card.ID, today)
	if err != nil {
		return err
	}
	for rows.Next() {
		var amount int64
		if err = rows.Scan(&amount); err != nil {
			rows.Close()
			return err
		}
		total.Add(total, big.NewInt(amount))
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if !total.IsInt64() || total.Sign() < 0 {
		return ErrConflict
	}
	card.CurrentLiabilityMinor = total.Int64()
	return nil
}

func (s *Service) cardLiabilityRelatedAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) error {
	if err := s.cardPayableLiabilityAccess(ctx, tx, actor, workspace, cardID); err != nil {
		return err
	}
	return s.cardPaymentRelatedAccess(ctx, tx, actor, workspace, cardID)
}

func (s *Service) cardPayableLiabilityAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) error {
	var classified bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2 AND category_id IS NOT NULL)`, workspace, cardID).Scan(&classified); err != nil {
		return err
	}
	if classified {
		if err := s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT payable_id FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2`, workspace, cardID)
	if err != nil {
		return err
	}
	var payables []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		payables = append(payables, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if len(payables) > 0 {
		if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
			return err
		}
		for _, id := range payables {
			if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) cardPurchaseReadAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, cardID int64) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:read")
	if err != nil {
		return err
	}
	var creator identity.UserID
	if err = tx.QueryRowContext(ctx, `SELECT created_by FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, cardID).Scan(&creator); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	} else if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) cardPurchaseRelatedAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, payableID int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT card_id FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2`, workspace, payableID)
	if err != nil {
		return err
	}
	var cards []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		cards = append(cards, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, id := range cards {
		if err = s.cardPurchaseReadAccess(ctx, tx, actor, workspace, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListPayableCardPurchases(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, payableID int64) ([]CardPayablePurchase, error) {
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
	if err = tx.QueryRowContext(ctx, `SELECT id FROM finance_payables WHERE workspace_id=$1 AND id=$2`, workspace, payableID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return nil, identity.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, payableID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.card_id,p.payable_id,p.amount_minor,p.currency,p.effective_on,p.reference,p.reason,p.created_at,c.id IS NOT NULL,COALESCE(c.effective_on,''),COALESCE(c.reason,''),p.amount_minor-COALESCE((SELECT SUM(x.amount_minor) FROM finance_card_payable_credits x WHERE x.workspace_id=p.workspace_id AND x.purchase_id=p.id),0),EXISTS(SELECT 1 FROM finance_card_payable_credits x WHERE x.workspace_id=p.workspace_id AND x.purchase_id=p.id) FROM finance_card_payable_purchases p LEFT JOIN finance_card_payable_purchases c ON c.workspace_id=p.workspace_id AND c.correction_of=p.id WHERE p.workspace_id=$1 AND p.payable_id=$2 AND p.correction_of IS NULL ORDER BY p.id`, workspace, payableID)
	if err != nil {
		return nil, err
	}
	out := []CardPayablePurchase{}
	for rows.Next() {
		var p CardPayablePurchase
		if err = rows.Scan(&p.ID, &p.CardID, &p.PayableID, &p.AmountMinor, &p.Currency, &p.EffectiveOn, &p.Reference, &p.Reason, &p.CreatedAt, &p.Corrected, &p.CorrectionOn, &p.CorrectionReason, &p.CreditableMinor, &p.HasCredits); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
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

package finance

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type PayableCreditInput struct {
	Reference, Amount, Currency, Locale, EffectiveOn, Reason, OperationKey, ExpectedOutstandingMinor string
	Attested                                                                                         bool
	ExpectedRevision                                                                                 int64
}

type PayableCreditCorrection struct {
	EffectiveOn, Reason, OperationKey, ExpectedOutstandingMinor string
	ExpectedRevision                                            int64
}

type PayableCredit struct {
	ID               int64  `json:"id"`
	Reference        string `json:"reference"`
	AmountMinor      int64  `json:"amountMinor,string"`
	Currency         string `json:"currency"`
	EffectiveOn      string `json:"effectiveOn"`
	Status           string `json:"status"`
	CreatedAt        string `json:"createdAt"`
	Corrected        bool   `json:"corrected"`
	CorrectionOn     string `json:"correctionOn,omitempty"`
	CorrectionReason string `json:"correctionReason,omitempty"`
}

func (s *Service) PayableCredits(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) ([]PayableCredit, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.payableAccess(ctx, tx, actor, workspace, "payables:read"); err != nil {
		return nil, err
	}
	if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.id,c.reference,c.amount_minor,c.currency,c.effective_on,c.status,c.created_at,x.id IS NOT NULL,COALESCE(x.effective_on,''),COALESCE(x.reason,'') FROM finance_payable_credits c LEFT JOIN finance_payable_credits x ON x.workspace_id=c.workspace_id AND x.correction_of=c.id WHERE c.workspace_id=$1 AND c.payable_id=$2 AND c.correction_of IS NULL ORDER BY c.id`, workspace, id)
	if err != nil {
		return nil, err
	}
	out := []PayableCredit{}
	for rows.Next() {
		var c PayableCredit
		if err = rows.Scan(&c.ID, &c.Reference, &c.AmountMinor, &c.Currency, &c.EffectiveOn, &c.Status, &c.CreatedAt, &c.Corrected, &c.CorrectionOn, &c.CorrectionReason); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

func (s *Service) creditInventoryAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64) (bool, error) {
	linked, err := inventoryPurchasePayable(ctx, tx, workspace, id)
	if err != nil || !linked {
		return linked, err
	}
	for _, permission := range []identity.Permission{"inventory:read", "catalog_entries:read"} {
		if err = s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *Service) CreditPayable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input PayableCreditInput) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) {
		input.Reference = strings.TrimSpace(input.Reference)
		input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
		input.Reason = strings.TrimSpace(input.Reason)
		input.OperationKey = strings.TrimSpace(input.OperationKey)
		amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
		expected, ex := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64)
		if err != nil || amount <= 0 || ex != nil || expected < 0 || id <= 0 || input.ExpectedRevision < 1 || !input.Attested || input.Reference == "" || !validText(input.Reference, 200) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.Reason, 1000) || !validReceivableDate(input.EffectiveOn) {
			return Payable{}, ErrInvalidInput
		}
		input.Amount = strconv.FormatInt(amount, 10)
		input.Locale = ""
		input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
		hash := payableHash(struct {
			Kind  string
			ID    int64
			Input PayableCreditInput
		}{"credit", id, input})
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return Payable{}, err
		}
		defer tx.Rollback()
		if err = s.payableAccess(ctx, tx, actor, workspace, "payables:create"); err != nil {
			return Payable{}, err
		}
		var supplier int64
		err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING supplier_id`, workspace, id).Scan(&supplier)
		if errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		}
		if err != nil {
			return Payable{}, err
		}
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
			return Payable{}, err
		}
		inventory, err := s.creditInventoryAccess(ctx, tx, actor, workspace, id)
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
		p, err := payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		if p.Revision != input.ExpectedRevision || p.OutstandingMinor != expected || p.Currency != input.Currency || p.Status == "canceled" {
			return Payable{}, ErrConflict
		}
		if input.EffectiveOn < p.EffectiveOn || input.EffectiveOn > today || (input.EffectiveOn < today && input.Reason == "") {
			return Payable{}, ErrInvalidInput
		}
		var unresolved, duplicate bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND revision>1 AND correction_on IS NULL),EXISTS(SELECT 1 FROM finance_payable_credits WHERE workspace_id=$1 AND supplier_id=$3 AND reference=$4 AND correction_of IS NULL)
			OR EXISTS(SELECT 1 FROM finance_card_payable_credits WHERE workspace_id=$1 AND supplier_id=$3 AND reference=$4)`, workspace, id, supplier, input.Reference).Scan(&unresolved, &duplicate); err != nil {
			return Payable{}, err
		}
		if unresolved || duplicate {
			return Payable{}, ErrConflict
		}
		if err = validatePayableTimeline(ctx, tx, workspace, id); err != nil {
			return Payable{}, err
		}
		status := "applied"
		if inventory || amount > p.OutstandingMinor {
			status = "pending_review"
		}
		now := time.Now().UTC()
		var creditID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO finance_payable_credits(workspace_id,payable_id,supplier_id,reference,amount_minor,currency,effective_on,status,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, id, supplier, input.Reference, amount, input.Currency, input.EffectiveOn, status, input.Reason, actor.UserID, now.Format(time.RFC3339Nano)).Scan(&creditID)
		if err != nil {
			return Payable{}, err
		}
		if status == "applied" {
			if err = validatePayableTimeline(ctx, tx, workspace, id); errors.Is(err, ErrConflict) {
				if _, err = tx.ExecContext(ctx, `UPDATE finance_payable_credits SET status='pending_review' WHERE workspace_id=$1 AND id=$2`, workspace, creditID); err != nil {
					return Payable{}, err
				}
			} else if err != nil {
				return Payable{}, err
			}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
			return Payable{}, err
		}
		p, err = payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
			return p, err
		}
		if err = payableAudit(ctx, s, tx, actor, workspace, id, "credit_recorded", now); err != nil {
			return p, err
		}
		return p, tx.Commit()
	})
}

func (s *Service) CorrectPayableCredit(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id, creditID int64, input PayableCreditCorrection) (Payable, error) {
	return payableRetry(ctx, func() (Payable, error) {
		input.Reason = strings.TrimSpace(input.Reason)
		input.OperationKey = strings.TrimSpace(input.OperationKey)
		expected, err := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64)
		if err != nil || expected < 0 || id <= 0 || creditID <= 0 || input.ExpectedRevision < 1 || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validReceivableDate(input.EffectiveOn) {
			return Payable{}, ErrInvalidInput
		}
		input.ExpectedOutstandingMinor = strconv.FormatInt(expected, 10)
		hash := payableHash(struct {
			Kind         string
			ID, CreditID int64
			Input        PayableCreditCorrection
		}{"credit_correction", id, creditID, input})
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
		var ignored int64
		err = tx.QueryRowContext(ctx, `UPDATE finance_payables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, id).Scan(&ignored)
		if errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		}
		if err != nil {
			return Payable{}, err
		}
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); err != nil {
			return Payable{}, err
		}
		if _, err = s.creditInventoryAccess(ctx, tx, actor, workspace, id); err != nil {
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
		p, err := payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		if p.Revision != input.ExpectedRevision || p.OutstandingMinor != expected {
			return Payable{}, ErrConflict
		}
		var unresolved bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND revision>1 AND correction_on IS NULL)`, workspace, id).Scan(&unresolved); err != nil {
			return Payable{}, err
		}
		if unresolved {
			return Payable{}, ErrConflict
		}
		var supplier, amount int64
		var reference, currency, date, status string
		var corrected bool
		err = tx.QueryRowContext(ctx, `SELECT supplier_id,reference,amount_minor,currency,effective_on,status,EXISTS(SELECT 1 FROM finance_payable_credits x WHERE x.workspace_id=c.workspace_id AND x.correction_of=c.id) FROM finance_payable_credits c WHERE c.workspace_id=$1 AND c.payable_id=$2 AND c.id=$3 AND c.correction_of IS NULL`, workspace, id, creditID).Scan(&supplier, &reference, &amount, &currency, &date, &status, &corrected)
		if errors.Is(err, sql.ErrNoRows) {
			return Payable{}, identity.ErrNotFound
		}
		if err != nil {
			return Payable{}, err
		}
		if corrected || input.EffectiveOn < date || input.EffectiveOn > today {
			return Payable{}, ErrConflict
		}
		now := time.Now().UTC()
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_payable_credits(workspace_id,payable_id,supplier_id,reference,amount_minor,currency,effective_on,status,correction_of,reason,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, workspace, id, supplier, reference, amount, currency, input.EffectiveOn, status, creditID, input.Reason, actor.UserID, now.Format(time.RFC3339Nano))
		if err != nil {
			return Payable{}, err
		}
		if err = validatePayableTimeline(ctx, tx, workspace, id); err != nil {
			return Payable{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_payables SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
			return Payable{}, err
		}
		p, err = payableRead(ctx, tx, workspace, id, today)
		if err != nil {
			return p, err
		}
		if err = payableSaveOperation(ctx, tx, actor, workspace, input.OperationKey, hash, p); err != nil {
			return p, err
		}
		if err = payableAudit(ctx, s, tx, actor, workspace, id, "credit_corrected", now); err != nil {
			return p, err
		}
		return p, tx.Commit()
	})
}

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

type ProviderRefundInput struct {
	CollectionID                                                           int64
	AccountID                                                              AccountID
	ExpectedRevision                                                       int64
	Amount, Currency, Locale, EffectiveOn, Reference, Reason, OperationKey string
}

type ProviderRefund struct {
	ID           int64           `json:"id,string"`
	CollectionID int64           `json:"collectionId,string"`
	AccountID    *AccountID      `json:"accountId,string,omitempty"`
	MovementID   *MovementID     `json:"movementId,string,omitempty"`
	AmountMinor  int64           `json:"amountMinor,string"`
	Currency     string          `json:"currency"`
	EffectiveOn  string          `json:"effectiveOn"`
	Reference    string          `json:"reference"`
	Reason       string          `json:"reason"`
	CreatedBy    identity.UserID `json:"createdBy"`
	CreatedAt    string          `json:"createdAt"`
}

const providerRefundFields = `id,collection_id,account_id,movement_id,amount_minor,currency,effective_on,reference,reason,created_by,created_at`

func scanProviderRefund(row interface{ Scan(...any) error }) (ProviderRefund, error) {
	var r ProviderRefund
	var account, movement sql.NullInt64
	err := row.Scan(&r.ID, &r.CollectionID, &account, &movement, &r.AmountMinor, &r.Currency, &r.EffectiveOn, &r.Reference, &r.Reason, &r.CreatedBy, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, identity.ErrNotFound
	}
	if account.Valid {
		id := AccountID(account.Int64)
		r.AccountID = &id
	}
	if movement.Valid {
		id := MovementID(movement.Int64)
		r.MovementID = &id
	}
	return r, err
}

func requireReceivableAccountStripeEvidence(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, rid ReceivableID) error {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT d.account_id FROM finance_receipt_allocations a JOIN finance_direct_movements d ON d.workspace_id=a.workspace_id AND d.id=a.direct_id WHERE a.workspace_id=$1 AND a.receivable_id=$2 UNION SELECT s.account_id FROM finance_provider_collections c JOIN finance_provider_settlements s ON s.workspace_id=c.workspace_id AND s.id=c.settlement_id WHERE c.workspace_id=$1 AND c.receivable_id=$2 UNION SELECT f.account_id FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2 AND f.account_id IS NOT NULL`, workspace, rid)
	if err != nil {
		return err
	}
	var accounts []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range accounts {
		if err := requireAccountStripeEvidence(ctx, tx, workspace, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListProviderRefunds(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, collectionID int64) ([]ProviderRefund, error) {
	ctx = withReadFeatureAccess(ctx)
	if collectionID <= 0 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.providerAccess(ctx, tx, actor, workspace, false); err != nil {
		return nil, err
	}
	c, err := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, collectionID))
	if err != nil {
		return nil, err
	}
	if _, err = s.providerReceivable(ctx, tx, actor, workspace, c.ReceivableID); err != nil {
		return nil, err
	}
	if err = requireStripeCollectionEvidence(ctx, tx, workspace, c.ReceivableID); err != nil {
		return nil, err
	}
	if err = requireReceivableAccountStripeEvidence(ctx, tx, workspace, c.ReceivableID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+providerRefundFields+` FROM finance_provider_refunds WHERE workspace_id=$1 AND collection_id=$2 ORDER BY effective_on,id`, workspace, collectionID)
	if err != nil {
		return nil, err
	}
	var refunds []ProviderRefund
	for rows.Next() {
		r, e := scanProviderRefund(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		refunds = append(refunds, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil {
		return nil, identity.ErrForbidden
	}
	for _, r := range refunds {
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: r.CreatedBy}) {
			return nil, identity.ErrForbidden
		}
		if r.AccountID != nil {
			if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(*r.AccountID)); err != nil {
				return nil, err
			}
			if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(*r.AccountID)); err != nil {
				return nil, err
			}
		}
	}
	return refunds, tx.Commit()
}

func (s *Service) RecordProviderRefund(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ProviderRefundInput) (ProviderRefund, error) {
	return retryProvider(ctx, func() (ProviderRefund, error) { return s.recordProviderRefund(ctx, actor, workspace, input) })
}

func (s *Service) recordProviderRefund(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ProviderRefundInput) (ProviderRefund, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if input.CollectionID <= 0 || !validReceivableDate(input.EffectiveOn) || input.Reference == "" || !validText(input.Reference, 200) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.Reason, 1000) {
		return ProviderRefund{}, ErrInvalidInput
	}
	amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	if err != nil || amount <= 0 {
		return ProviderRefund{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	hash, err := receiptHash(input)
	if err != nil {
		return ProviderRefund{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ProviderRefund{}, err
	}
	defer tx.Rollback()
	if err = s.receivableCorrectionAccess(ctx, tx, actor, workspace); err != nil {
		return ProviderRefund{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:create")
	if err != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
		return ProviderRefund{}, identity.ErrForbidden
	}
	var accountCurrency, opening string
	var archived bool
	var revision int64
	if input.AccountID != 0 {
		err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,opening_on,archived,revision`, workspace, input.AccountID).Scan(&accountCurrency, &opening, &archived, &revision)
		if errors.Is(err, sql.ErrNoRows) {
			return ProviderRefund{}, identity.ErrNotFound
		}
		if err != nil {
			return ProviderRefund{}, err
		}
		if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
			return ProviderRefund{}, err
		}
		if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
			return ProviderRefund{}, err
		}
	}
	var rid ReceivableID
	err = tx.QueryRowContext(ctx, `SELECT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, input.CollectionID).Scan(&rid)
	if errors.Is(err, sql.ErrNoRows) {
		return ProviderRefund{}, identity.ErrNotFound
	}
	if err != nil {
		return ProviderRefund{}, err
	}
	var locked int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, rid).Scan(&locked)
	if err != nil {
		return ProviderRefund{}, err
	}
	if _, err = s.providerReceivable(ctx, tx, actor, workspace, rid); err != nil {
		return ProviderRefund{}, err
	}
	if err = requireStripeCollectionEvidence(ctx, tx, workspace, rid); err != nil {
		return ProviderRefund{}, err
	}
	if err = requireReceivableAccountStripeEvidence(ctx, tx, workspace, rid); err != nil {
		return ProviderRefund{}, err
	}
	c, err := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, input.CollectionID))
	if err != nil {
		return ProviderRefund{}, err
	}
	var oldID int64
	var oldHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT id,request_hash,created_by FROM finance_provider_refunds WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldID, &oldHash, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return ProviderRefund{}, ErrConflict
		}
		r, e := scanProviderRefund(tx.QueryRowContext(ctx, `SELECT `+providerRefundFields+` FROM finance_provider_refunds WHERE workspace_id=$1 AND id=$2`, workspace, oldID))
		if e != nil {
			return r, e
		}
		return r, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ProviderRefund{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return ProviderRefund{}, err
	}
	if input.Currency != c.Currency || input.EffectiveOn < c.CollectedOn || input.EffectiveOn > today || input.EffectiveOn < today && input.Reason == "" {
		return ProviderRefund{}, ErrInvalidInput
	}
	if c.SettlementID == nil {
		if input.AccountID != 0 || input.ExpectedRevision != 0 {
			return ProviderRefund{}, ErrInvalidInput
		}
	} else {
		if input.AccountID <= 0 || input.ExpectedRevision <= 0 || archived || accountCurrency != c.Currency || input.EffectiveOn < opening {
			return ProviderRefund{}, ErrInvalidInput
		}
		if revision != input.ExpectedRevision {
			return ProviderRefund{}, ErrConflict
		}
		settlement, e := loadProviderSettlement(ctx, tx, workspace, *c.SettlementID)
		if e != nil {
			return ProviderRefund{}, e
		}
		if input.EffectiveOn < settlement.SettledOn {
			return ProviderRefund{}, ErrConflict
		}
		if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(settlement.AccountID)); err != nil {
			return ProviderRefund{}, err
		}
		if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(settlement.AccountID)); err != nil {
			return ProviderRefund{}, err
		}
	}
	var used int64
	var duplicate bool
	err = tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT SUM(amount_minor) FROM finance_provider_refunds WHERE workspace_id=$1 AND collection_id=$2),0),EXISTS(SELECT 1 FROM finance_provider_refunds WHERE workspace_id=$1 AND reference=$3)`, workspace, c.ID, input.Reference).Scan(&used, &duplicate)
	if err != nil {
		return ProviderRefund{}, err
	}
	if duplicate || used > c.AmountMinor || amount > c.AmountMinor-used {
		return ProviderRefund{}, ErrConflict
	}
	var unresolved bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1 AND correction_on IS NULL)`, workspace, rid).Scan(&unresolved)
	if err != nil {
		return ProviderRefund{}, err
	}
	if unresolved {
		return ProviderRefund{}, ErrConflict
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var id int64
	var account any
	if input.AccountID != 0 {
		account = input.AccountID
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_provider_refunds(workspace_id,collection_id,account_id,amount_minor,currency,effective_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, workspace, c.ID, account, amount, c.Currency, input.EffectiveOn, input.Reference, input.Reason, input.OperationKey, hash, actor.UserID, created).Scan(&id)
	if err != nil {
		return ProviderRefund{}, err
	}
	if input.AccountID != 0 {
		var movement int64
		err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'provider_refund',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, -amount, input.EffectiveOn, strconv.FormatInt(id, 10), actor.UserID, created, "provider-refund:"+input.OperationKey).Scan(&movement)
		if err != nil {
			return ProviderRefund{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_provider_refunds SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movement, workspace, id); err != nil {
			return ProviderRefund{}, err
		}
		var negative bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(amount_minor) OVER (ORDER BY effective_on,id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS running FROM finance_account_movements WHERE workspace_id=$1 AND account_id=$2) balances WHERE running<0)`, workspace, input.AccountID).Scan(&negative)
		if err != nil {
			return ProviderRefund{}, err
		}
		if negative {
			return ProviderRefund{}, ErrConflict
		}
		if _, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID); err != nil {
			return ProviderRefund{}, err
		}
	}
	var invalid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT effective_on,SUM(amount) OVER (ORDER BY effective_on ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS applied FROM (SELECT effective_on,SUM(amount) AS amount FROM (SELECT effective_on,amount_minor AS amount FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT collected_on,amount_minor FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT f.effective_on,-f.amount_minor FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2) a GROUP BY effective_on) b) t WHERE applied<0 OR applied>COALESCE((SELECT CASE WHEN rev.canceled OR rev.issue_on>t.effective_on THEN 0 ELSE rev.amount_minor END FROM finance_receivable_revisions rev WHERE rev.workspace_id=$1 AND rev.receivable_id=$2 AND (rev.revision=1 OR rev.correction_on<=t.effective_on) ORDER BY rev.revision DESC LIMIT 1),0))`, workspace, rid).Scan(&invalid)
	if err != nil {
		return ProviderRefund{}, err
	}
	if invalid {
		return ProviderRefund{}, ErrConflict
	}
	if err = s.syncReceivableReminderTx(ctx, tx, workspace, rid); err != nil {
		return ProviderRefund{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.provider_refund.recorded", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_provider_refund", TargetKey: id, Action: "finance.provider_refund.record", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return ProviderRefund{}, err
	}
	r, err := scanProviderRefund(tx.QueryRowContext(ctx, `SELECT `+providerRefundFields+` FROM finance_provider_refunds WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return r, err
	}
	return r, tx.Commit()
}

package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type ProviderCollectionInput struct {
	ReceivableID                                                                                                                                       ReceivableID
	Amount, Currency, Locale, CollectedOn, Provider, ProviderAccount, ProviderEnvironment, ProviderObjectType, ProviderReference, Reason, OperationKey string
	ExpectedStripeEventID                                                                                                                              string `json:"-"`
	ExpectedOutstandingMinor                                                                                                                           string `json:"-"`
}
type ProviderCollection struct {
	ID                     int64           `json:"id,string"`
	ReceivableID           ReceivableID    `json:"receivableId"`
	ClientName             string          `json:"-"`
	AmountMinor            int64           `json:"amountMinor,string"`
	Currency               string          `json:"currency"`
	CollectedOn            string          `json:"collectedOn"`
	Provider               string          `json:"provider"`
	ProviderAccount        string          `json:"providerAccount"`
	ProviderEnvironment    string          `json:"providerEnvironment"`
	ProviderObjectType     string          `json:"providerObjectType"`
	ProviderReference      string          `json:"providerReference"`
	Reason                 string          `json:"reason"`
	SettlementID           *int64          `json:"settlementId,string,omitempty"`
	CreatedBy              identity.UserID `json:"createdBy"`
	CreatedAt              string          `json:"createdAt"`
	ReconciliationRequired bool            `json:"reconciliationRequired"`
}
type ProviderSettlementLineInput struct {
	Kind, Amount, Category, Classification, Reference string
	CategoryID                                        transactions.CategoryID
}
type ProviderSettlementLine struct {
	Kind           string                  `json:"kind"`
	AmountMinor    int64                   `json:"amountMinor,string"`
	Category       string                  `json:"category"`
	CategoryID     transactions.CategoryID `json:"categoryId"`
	Classification string                  `json:"classification"`
	Reference      string                  `json:"reference"`
}
type ProviderSettlementInput struct {
	AccountID                                                                                               AccountID
	CollectionIDs                                                                                           []int64
	Lines                                                                                                   []ProviderSettlementLineInput
	ExpectedRevision                                                                                        int64
	SettledOn, Fee, Adjustment, AdjustmentReason, Amount, Currency, Locale, Reference, Reason, OperationKey string
}
type ProviderSettlement struct {
	ID                     int64                    `json:"id,string"`
	AccountID              AccountID                `json:"accountId"`
	MovementID             MovementID               `json:"movementId"`
	GrossMinor             int64                    `json:"grossMinor,string"`
	FeeMinor               int64                    `json:"feeMinor,string"`
	AdjustmentMinor        int64                    `json:"adjustmentMinor,string"`
	NetMinor               int64                    `json:"netMinor,string"`
	Currency               string                   `json:"currency"`
	SettledOn              string                   `json:"settledOn"`
	Reference              string                   `json:"reference"`
	Reason                 string                   `json:"reason"`
	AdjustmentReason       string                   `json:"adjustmentReason"`
	CollectionIDs          []int64                  `json:"collectionIds"`
	Lines                  []ProviderSettlementLine `json:"lines"`
	CreatedBy              identity.UserID          `json:"createdBy"`
	CreatedAt              string                   `json:"createdAt"`
	ReconciliationRequired bool                     `json:"reconciliationRequired"`
}

const providerCollectionFields = `id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,settlement_id,created_by,created_at`

func scanProviderCollection(row interface{ Scan(...any) error }, extra ...any) (ProviderCollection, error) {
	var c ProviderCollection
	var settlement sql.NullInt64
	err := row.Scan(append([]any{&c.ID, &c.ReceivableID, &c.AmountMinor, &c.Currency, &c.CollectedOn, &c.Provider, &c.ProviderAccount, &c.ProviderEnvironment, &c.ProviderObjectType, &c.ProviderReference, &c.Reason, &settlement, &c.CreatedBy, &c.CreatedAt}, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return c, identity.ErrNotFound
	}
	if settlement.Valid {
		c.SettlementID = &settlement.Int64
	}
	return c, err
}
func (s *Service) providerAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, write bool) error {
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return err
	}
	if write {
		return s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:update")
	}
	return nil
}
func (s *Service) providerReceivable(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) (Receivable, error) {
	r, err := s.receiptReceivable(ctx, tx, actor, workspace, id)
	if err != nil {
		return r, err
	}
	if err = s.receiptHistoryAccess(ctx, tx, actor, workspace, id); err != nil {
		return r, err
	}
	if err = s.receivableAccountSources(ctx, tx, actor, workspace, id); err != nil {
		return r, err
	}
	return r, nil
}

const stripeCollectionEvidenceHeld = `c.provider='stripe' AND (
	NOT EXISTS (
		SELECT 1 FROM finance_stripe_events e
		WHERE e.workspace_id=c.workspace_id AND e.stripe_account_id=c.provider_account
		AND e.environment=c.provider_environment AND e.event_id=c.stripe_evidence_event_id
		AND e.object_type=c.provider_object_type AND e.object_id=c.provider_reference
		AND e.event_type='payment_intent.succeeded' AND e.received_amount_minor=c.amount_minor
		AND UPPER(e.received_currency)=c.currency AND e.received_status='succeeded'
	) AND (c.stripe_evidence_event_id IS NOT NULL OR NOT EXISTS (
		SELECT 1 FROM finance_stripe_collection_attestations a
		WHERE a.workspace_id=c.workspace_id AND a.collection_id=c.id AND a.amount_minor=c.amount_minor
	))
	OR EXISTS (
		SELECT 1 FROM finance_stripe_events e
		WHERE e.workspace_id=c.workspace_id AND e.stripe_account_id=c.provider_account
		AND e.environment=c.provider_environment AND e.object_type=c.provider_object_type
		AND e.object_id=c.provider_reference AND (
			(e.received_amount_minor IS NOT NULL AND e.received_amount_minor<>c.amount_minor)
			OR (e.received_currency IS NOT NULL AND UPPER(e.received_currency)<>c.currency)
			OR (e.received_status IS NOT NULL AND e.received_status<>'succeeded')
			OR (e.id>COALESCE(
				(SELECT MAX(a.evidence_event_row_id) FROM finance_stripe_collection_attestations a
				 WHERE a.workspace_id=c.workspace_id AND a.collection_id=c.id AND a.amount_minor=c.amount_minor),
				(SELECT f.id FROM finance_stripe_events f WHERE f.workspace_id=c.workspace_id
				 AND f.stripe_account_id=c.provider_account AND f.environment=c.provider_environment
				 AND f.event_id=c.stripe_evidence_event_id),0)
				AND (e.received_amount_minor IS NULL OR e.received_currency IS NULL OR e.received_status IS NULL))
		)
	)
)`

func requireStripeCollectionEvidence(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id ReceivableID) error {
	var held bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM finance_provider_collections c
		WHERE c.workspace_id=$1 AND c.receivable_id=$2 AND `+stripeCollectionEvidenceHeld+`)`, workspace, id).Scan(&held)
	if err != nil {
		return err
	}
	if held {
		return ErrConflict
	}
	return nil
}

func retryProvider[T any](ctx context.Context, f func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		v, err := f()
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return v, err
		}
		if err = ctx.Err(); err != nil {
			var zero T
			return zero, err
		}
	}
}
func (s *Service) IdentifyProviderCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ProviderCollectionInput) (ProviderCollection, error) {
	return retryProvider(ctx, func() (ProviderCollection, error) {
		return s.identifyProviderCollection(ctx, actor, workspace, input, 0)
	})
}

func (s *StripeService) MatchReview(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, reviewID int64, input ProviderCollectionInput) (ProviderCollection, error) {
	return retryProvider(ctx, func() (ProviderCollection, error) {
		return s.matchReview(ctx, actor, workspace, reviewID, input)
	})
}

func (s *StripeService) matchReview(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, reviewID int64, input ProviderCollectionInput) (ProviderCollection, error) {
	if reviewID <= 0 || input.ExpectedStripeEventID == "" || !validText(input.ExpectedStripeEventID, 200) {
		return ProviderCollection{}, ErrInvalidInput
	}
	if expected, err := strconv.ParseInt(input.ExpectedOutstandingMinor, 10, 64); err != nil || expected < 0 {
		return ProviderCollection{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ProviderCollection{}, err
	}
	defer tx.Rollback()
	if err = s.finance.providerAccess(ctx, tx, actor, workspace, true); err != nil {
		return ProviderCollection{}, err
	}
	if err = s.reviewRelatedAccess(ctx, tx, actor, workspace, reviewID); err != nil {
		return ProviderCollection{}, stripeReviewError(err)
	}
	err = tx.QueryRowContext(ctx, `SELECT stripe_account_id,environment,object_type,object_id FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND id=$2`, workspace, reviewID).Scan(&input.ProviderAccount, &input.ProviderEnvironment, &input.ProviderObjectType, &input.ProviderReference)
	if errors.Is(err, sql.ErrNoRows) {
		return ProviderCollection{}, identity.ErrNotFound
	}
	if err != nil {
		return ProviderCollection{}, err
	}
	if err = tx.Commit(); err != nil {
		return ProviderCollection{}, err
	}
	input.Provider = "stripe"
	return s.finance.identifyProviderCollection(ctx, actor, workspace, input, reviewID)
}

func (s *Service) identifyProviderCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ProviderCollectionInput, reviewID int64) (ProviderCollection, error) {
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	input.ProviderReference = strings.TrimSpace(input.ProviderReference)
	input.ProviderAccount = strings.TrimSpace(input.ProviderAccount)
	input.ProviderEnvironment = strings.TrimSpace(input.ProviderEnvironment)
	input.ProviderObjectType = strings.TrimSpace(input.ProviderObjectType)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.Reason = strings.TrimSpace(input.Reason)
	if input.ReceivableID <= 0 || !validReceivableDate(input.CollectedOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) || input.ProviderReference == "" || !validText(input.ProviderReference, 200) || !validText(input.ProviderAccount, 200) || !validText(input.ProviderObjectType, 100) || !validText(input.Reason, 1000) || (input.Provider != "manual" && input.Provider != "stripe") {
		return ProviderCollection{}, ErrInvalidInput
	}
	if input.Provider == "manual" && (input.ProviderAccount != "" || input.ProviderEnvironment != "" || input.ProviderObjectType != "") || input.Provider == "stripe" && (input.ProviderAccount == "" || (input.ProviderEnvironment != "test" && input.ProviderEnvironment != "live") || input.ProviderObjectType != "payment_intent") {
		return ProviderCollection{}, ErrInvalidInput
	}
	amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	if err != nil || amount <= 0 {
		return ProviderCollection{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(amount, 10)
	input.Locale = ""
	hash, err := receiptHash(input)
	if err != nil {
		return ProviderCollection{}, err
	}
	if reviewID != 0 {
		hash, err = receiptHash(struct {
			Input       ProviderCollectionInput
			ReviewID    int64
			EventID     string
			Outstanding string
		}{input, reviewID, input.ExpectedStripeEventID, input.ExpectedOutstandingMinor})
		if err != nil {
			return ProviderCollection{}, err
		}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ProviderCollection{}, err
	}
	defer tx.Rollback()
	if err = s.providerAccess(ctx, tx, actor, workspace, true); err != nil {
		return ProviderCollection{}, err
	}
	var locked int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, input.ReceivableID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return ProviderCollection{}, identity.ErrNotFound
	}
	if err != nil {
		return ProviderCollection{}, err
	}
	r, err := s.providerReceivable(ctx, tx, actor, workspace, input.ReceivableID)
	if err != nil {
		return ProviderCollection{}, err
	}
	var existingHash string
	var existingCreator identity.UserID
	var existingID int64
	err = tx.QueryRowContext(ctx, `SELECT id,request_hash,created_by FROM finance_provider_collections WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingID, &existingHash, &existingCreator)
	if err == nil {
		if hash != existingHash || existingCreator != actor.UserID {
			return ProviderCollection{}, ErrConflict
		}
		c, e := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, existingID))
		if e != nil {
			return c, e
		}
		e = requireStripeCollectionEvidence(ctx, tx, workspace, c.ReceivableID)
		if e != nil && !errors.Is(e, ErrConflict) {
			return c, e
		}
		c.ReconciliationRequired = errors.Is(e, ErrConflict)
		return c, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ProviderCollection{}, err
	}
	if reviewID != 0 {
		now := stripeNow()
		result, e := tx.ExecContext(ctx, `UPDATE finance_stripe_object_reviews SET reconciliation_status='reviewed',review_note=$1,reviewed_by=$2,reviewed_at=$3,updated_at=$3 WHERE workspace_id=$4 AND id=$5 AND stripe_account_id=$6 AND environment=$7 AND object_type=$8 AND object_id=$9 AND latest_event_id=$10`, input.Reason, actor.UserID, now, workspace, reviewID, input.ProviderAccount, input.ProviderEnvironment, input.ProviderObjectType, input.ProviderReference, input.ExpectedStripeEventID)
		if e != nil {
			return ProviderCollection{}, e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return ProviderCollection{}, e
		}
		if n != 1 {
			return ProviderCollection{}, ErrConflict
		}
		if e = (&StripeService{finance: s}).reviewRelatedAccess(ctx, tx, actor, workspace, reviewID); e != nil {
			return ProviderCollection{}, stripeReviewError(e)
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO finance_stripe_review_history (workspace_id,review_id,reconciliation_status,note,reviewed_by,reviewed_at) VALUES ($1,$2,'reviewed',$3,$4,$5)`, workspace, reviewID, input.Reason, actor.UserID, now); e != nil {
			return ProviderCollection{}, e
		}
	}
	if err = requireStripeCollectionEvidence(ctx, tx, workspace, input.ReceivableID); err != nil {
		return ProviderCollection{}, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return ProviderCollection{}, err
	}
	if r.Status == "canceled" || r.Currency != input.Currency || input.CollectedOn < r.IssueOn || input.CollectedOn > today || input.CollectedOn < today && input.Reason == "" {
		return ProviderCollection{}, ErrInvalidInput
	}
	var unresolved bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_receivable_revisions WHERE workspace_id=$1 AND receivable_id=$2 AND revision>1 AND correction_on IS NULL)`, workspace, input.ReceivableID).Scan(&unresolved)
	if err != nil {
		return ProviderCollection{}, err
	}
	if unresolved {
		return ProviderCollection{}, ErrConflict
	}
	var evidenceEvent sql.NullString
	if input.Provider == "stripe" {
		err = tx.QueryRowContext(ctx, `SELECT e.event_id FROM finance_stripe_object_reviews r
			JOIN finance_stripe_events e ON e.workspace_id=r.workspace_id AND e.stripe_account_id=r.stripe_account_id AND e.environment=r.environment AND e.event_id=r.latest_event_id
			WHERE r.workspace_id=$1 AND r.stripe_account_id=$2 AND r.environment=$3 AND r.object_type=$4 AND r.object_id=$5
			AND r.reconciliation_status='reviewed' AND r.provider_status='succeeded'
			AND e.object_type=r.object_type AND e.object_id=r.object_id AND e.event_type='payment_intent.succeeded'
			AND e.received_amount_minor=$6 AND UPPER(e.received_currency)=$7 AND e.received_status='succeeded'`,
			workspace, input.ProviderAccount, input.ProviderEnvironment, input.ProviderObjectType, input.ProviderReference, amount, input.Currency).Scan(&evidenceEvent)
		if errors.Is(err, sql.ErrNoRows) {
			return ProviderCollection{}, ErrConflict
		}
		if err != nil {
			return ProviderCollection{}, err
		}
		var ambiguous bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_stripe_events
			WHERE workspace_id=$1 AND stripe_account_id=$2 AND environment=$3 AND object_type=$4 AND object_id=$5
			AND (received_amount_minor IS NULL OR received_amount_minor<>$6 OR received_currency IS NULL OR UPPER(received_currency)<>$7 OR received_status IS NULL OR received_status<>'succeeded'))`,
			workspace, input.ProviderAccount, input.ProviderEnvironment, input.ProviderObjectType, input.ProviderReference, amount, input.Currency).Scan(&ambiguous)
		if err != nil {
			return ProviderCollection{}, err
		}
		if ambiguous {
			return ProviderCollection{}, ErrConflict
		}
	}
	var duplicate bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_provider_collections WHERE workspace_id=$1 AND provider=$2 AND provider_account=$3 AND provider_environment=$4 AND provider_object_type=$5 AND provider_reference=$6)`, workspace, input.Provider, input.ProviderAccount, input.ProviderEnvironment, input.ProviderObjectType, input.ProviderReference).Scan(&duplicate)
	if err != nil {
		return ProviderCollection{}, err
	}
	if duplicate {
		return ProviderCollection{}, ErrConflict
	}
	outstanding, err := receiptOutstandingInTx(ctx, tx, workspace, input.ReceivableID, r.AmountMinor, today)
	if err != nil {
		return ProviderCollection{}, err
	}
	if amount > outstanding || reviewID != 0 && strconv.FormatInt(outstanding, 10) != input.ExpectedOutstandingMinor {
		return ProviderCollection{}, ErrConflict
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at,stripe_evidence_event_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) RETURNING id`, workspace, input.ReceivableID, amount, input.Currency, input.CollectedOn, input.Provider, input.ProviderAccount, input.ProviderEnvironment, input.ProviderObjectType, input.ProviderReference, input.Reason, input.OperationKey, hash, actor.UserID, created, evidenceEvent).Scan(&id)
	if err != nil {
		return ProviderCollection{}, err
	}
	if err = requireStripeCollectionEvidence(ctx, tx, workspace, input.ReceivableID); err != nil {
		return ProviderCollection{}, err
	}
	var invalid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT effective_on,SUM(amount) OVER (ORDER BY effective_on ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS applied FROM (SELECT effective_on,SUM(amount) AS amount FROM (SELECT effective_on,amount_minor AS amount FROM finance_receipt_allocations WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT collected_on,amount_minor FROM finance_provider_collections WHERE workspace_id=$1 AND receivable_id=$2 UNION ALL SELECT f.effective_on,-f.amount_minor FROM finance_provider_refunds f JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id WHERE c.workspace_id=$1 AND c.receivable_id=$2) a GROUP BY effective_on) b) t WHERE applied<0 OR applied>COALESCE((SELECT CASE WHEN rev.canceled OR rev.issue_on>t.effective_on THEN 0 ELSE rev.amount_minor END FROM finance_receivable_revisions rev WHERE rev.workspace_id=$1 AND rev.receivable_id=$2 AND (rev.revision=1 OR rev.correction_on<=t.effective_on) ORDER BY rev.revision DESC LIMIT 1),0))`, workspace, input.ReceivableID).Scan(&invalid)
	if err != nil {
		return ProviderCollection{}, err
	}
	if invalid {
		return ProviderCollection{}, ErrConflict
	}
	if err = s.syncReceivableReminderTx(ctx, tx, workspace, input.ReceivableID); err != nil {
		return ProviderCollection{}, err
	}
	metadata, err := json.Marshal(map[string]string{"reason": input.Reason})
	if err != nil {
		return ProviderCollection{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.provider_collection.identified", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_provider_collection", TargetKey: id, Action: "finance.provider_collection.identify", Outcome: "success", Metadata: string(metadata), CreatedAt: now}); err != nil {
		return ProviderCollection{}, err
	}
	c, err := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return c, err
	}
	return c, tx.Commit()
}
func (s *Service) ListProviderCollections(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID) ([]ProviderCollection, error) {
	ctx = withReadFeatureAccess(ctx)
	return s.ListProviderCollectionsPage(ctx, actor, workspace, id, 0)
}
func (s *Service) ListProviderCollectionsPage(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id ReceivableID, afterID int64) ([]ProviderCollection, error) {
	ctx = withReadFeatureAccess(ctx)
	if id < 0 || afterID < 0 {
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
	if id != 0 {
		if _, err = s.providerReceivable(ctx, tx, actor, workspace, id); err != nil {
			return nil, err
		}
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, err
	}
	args := append(scope, id, afterID)
	rows, err := tx.QueryContext(ctx, `SELECT c.id,c.receivable_id,c.amount_minor,c.currency,c.collected_on,c.provider,c.provider_account,c.provider_environment,c.provider_object_type,c.provider_reference,c.reason,c.settlement_id,c.created_by,c.created_at,(SELECT cl.display_name FROM clients cl WHERE cl.workspace_id=r.workspace_id AND cl.id=r.client_id) FROM finance_provider_collections c JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id WHERE c.workspace_id=$1 AND `+receivableVisible+` AND (($7=0 AND c.settlement_id IS NULL) OR ($7<>0 AND c.receivable_id=$7)) AND c.id>$8 ORDER BY c.id LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	result := []ProviderCollection{}
	for rows.Next() {
		var clientName string
		c, e := scanProviderCollection(rows, &clientName)
		c.ClientName = clientName
		if e != nil {
			rows.Close()
			return nil, e
		}
		result = append(result, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range result {
		if _, err = s.providerReceivable(ctx, tx, actor, workspace, result[i].ReceivableID); err != nil {
			return nil, err
		}
		err = requireStripeCollectionEvidence(ctx, tx, workspace, result[i].ReceivableID)
		if err != nil && !errors.Is(err, ErrConflict) {
			return nil, err
		}
		result[i].ReconciliationRequired = errors.Is(err, ErrConflict)
	}
	return result, tx.Commit()
}

func (s *Service) GetProviderCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) (ProviderCollection, error) {
	ctx = withReadFeatureAccess(ctx)
	if id <= 0 {
		return ProviderCollection{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ProviderCollection{}, err
	}
	defer tx.Rollback()
	if err = s.providerAccess(ctx, tx, actor, workspace, false); err != nil {
		return ProviderCollection{}, err
	}
	c, err := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return ProviderCollection{}, err
	}
	if _, err = s.providerReceivable(ctx, tx, actor, workspace, c.ReceivableID); err != nil {
		return ProviderCollection{}, err
	}
	err = requireStripeCollectionEvidence(ctx, tx, workspace, c.ReceivableID)
	if err != nil && !errors.Is(err, ErrConflict) {
		return ProviderCollection{}, err
	}
	c.ReconciliationRequired = errors.Is(err, ErrConflict)
	return c, tx.Commit()
}
func (s *Service) GetProviderCollectionsByIDs(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, ids []int64) ([]ProviderCollection, error) {
	ctx = withReadFeatureAccess(ctx)
	if len(ids) == 0 || len(ids) > 500 {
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
	seen := make(map[int64]bool, len(ids))
	result := make([]ProviderCollection, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return nil, ErrInvalidInput
		}
		seen[id] = true
		c, e := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id))
		if e != nil {
			return nil, e
		}
		if _, e = s.providerReceivable(ctx, tx, actor, workspace, c.ReceivableID); e != nil {
			return nil, e
		}
		if c.SettlementID != nil {
			return nil, ErrConflict
		}
		e = requireStripeCollectionEvidence(ctx, tx, workspace, c.ReceivableID)
		if e != nil && !errors.Is(e, ErrConflict) {
			return nil, e
		}
		c.ReconciliationRequired = errors.Is(e, ErrConflict)
		result = append(result, c)
	}
	return result, tx.Commit()
}
func (s *Service) SettleProviderCollections(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ProviderSettlementInput) (ProviderSettlement, error) {
	return retryProvider(ctx, func() (ProviderSettlement, error) { return s.settleProviderCollections(ctx, actor, workspace, input) })
}
func (s *Service) settleProviderCollections(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ProviderSettlementInput) (ProviderSettlement, error) {
	input.Reference = strings.TrimSpace(input.Reference)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	input.AdjustmentReason = strings.TrimSpace(input.AdjustmentReason)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.Reason = strings.TrimSpace(input.Reason)
	if input.AccountID <= 0 || input.ExpectedRevision <= 0 || len(input.CollectionIDs) == 0 || len(input.CollectionIDs) > 500 || !validReceivableDate(input.SettledOn) || input.Reference == "" || !validText(input.Reference, 200) || input.OperationKey == "" || !validText(input.OperationKey, 200) || !validText(input.AdjustmentReason, 1000) || !validText(input.Reason, 1000) {
		return ProviderSettlement{}, ErrInvalidInput
	}
	input.CollectionIDs = append([]int64(nil), input.CollectionIDs...)
	sort.Slice(input.CollectionIDs, func(i, j int) bool { return input.CollectionIDs[i] < input.CollectionIDs[j] })
	for i, id := range input.CollectionIDs {
		if id <= 0 || i > 0 && input.CollectionIDs[i-1] == id {
			return ProviderSettlement{}, ErrInvalidInput
		}
	}
	if input.Fee != "" && input.Fee != "0" || input.Adjustment != "" && input.Adjustment != "0" || input.AdjustmentReason != "" || len(input.Lines) > 500 {
		return ProviderSettlement{}, ErrInvalidInput
	}
	lines := make([]ProviderSettlementLine, 0, len(input.Lines))
	var fee, adjustment int64
	for _, line := range input.Lines {
		line.Kind = strings.TrimSpace(line.Kind)
		line.Category = strings.TrimSpace(line.Category)
		line.Classification = strings.TrimSpace(line.Classification)
		line.Reference = strings.TrimSpace(line.Reference)
		if (line.Kind != "fee" && line.Kind != "adjustment") || line.Reference == "" || !validText(line.Category, 200) || !validText(line.Reference, 1000) || line.Kind == "fee" && (line.CategoryID <= 0 || line.Classification != "fixed" && line.Classification != "variable") || line.Kind == "adjustment" && (line.Category == "" || line.CategoryID != 0 || line.Classification != "") {
			return ProviderSettlement{}, ErrInvalidInput
		}
		value := strings.TrimSpace(line.Amount)
		negative := strings.HasPrefix(value, "-")
		value = strings.TrimPrefix(value, "-")
		amount, e := transactions.ParseAmount(value, input.Currency, input.Locale)
		if e != nil || amount <= 0 || negative && line.Kind == "fee" {
			return ProviderSettlement{}, ErrInvalidInput
		}
		if negative {
			amount = -amount
		}
		if line.Kind == "fee" {
			fee, e = positionAdd(fee, amount)
		} else {
			adjustment, e = positionAdd(adjustment, amount)
		}
		if e != nil {
			return ProviderSettlement{}, ErrInvalidInput
		}
		lines = append(lines, ProviderSettlementLine{Kind: line.Kind, AmountMinor: amount, Category: line.Category, CategoryID: line.CategoryID, Classification: line.Classification, Reference: line.Reference})
	}
	net, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	if err != nil || net <= 0 {
		return ProviderSettlement{}, ErrInvalidInput
	}
	input.Amount = strconv.FormatInt(net, 10)
	input.Locale = ""
	input.Fee = ""
	input.Adjustment = ""
	input.Lines = append([]ProviderSettlementLineInput(nil), input.Lines...)
	for i := range input.Lines {
		input.Lines[i].Kind = lines[i].Kind
		input.Lines[i].Amount = strconv.FormatInt(lines[i].AmountMinor, 10)
		input.Lines[i].Category = lines[i].Category
		input.Lines[i].Classification = lines[i].Classification
		input.Lines[i].Reference = lines[i].Reference
	}
	hash, err := receiptHash(input)
	if err != nil {
		return ProviderSettlement{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ProviderSettlement{}, err
	}
	defer tx.Rollback()
	if err = s.providerAccess(ctx, tx, actor, workspace, true); err != nil {
		return ProviderSettlement{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:create")
	if err != nil || !plan.Allows(identity.ResourceAttributes{CreatedBy: actor.UserID}) {
		return ProviderSettlement{}, identity.ErrForbidden
	}
	for _, line := range lines {
		if line.Kind == "fee" {
			if err = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
				return ProviderSettlement{}, err
			}
		}
	}
	hasAdjustment := false
	for _, line := range lines {
		if line.Kind == "adjustment" {
			hasAdjustment = true
		}
	}
	if hasAdjustment {
		var role identity.Role
		err = tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) || err == nil && role != identity.Owner && role != identity.Admin {
			return ProviderSettlement{}, identity.ErrForbidden
		}
		if err != nil {
			return ProviderSettlement{}, err
		}
	}
	var accountCurrency, openingOn string
	var archived bool
	var accountRevision int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_accounts SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING currency,opening_on,archived,revision`, workspace, input.AccountID).Scan(&accountCurrency, &openingOn, &archived, &accountRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return ProviderSettlement{}, identity.ErrNotFound
	}
	if err != nil {
		return ProviderSettlement{}, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(input.AccountID)); err != nil {
		return ProviderSettlement{}, err
	}
	var oldID int64
	var oldHash string
	var oldCreator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT id,request_hash,created_by FROM finance_provider_settlements WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldID, &oldHash, &oldCreator)
	if err == nil {
		if oldHash != hash || oldCreator != actor.UserID {
			return ProviderSettlement{}, ErrConflict
		}
		result, e := loadProviderSettlement(ctx, tx, workspace, oldID)
		if e != nil {
			return result, e
		}
		for _, id := range result.CollectionIDs {
			var rid ReceivableID
			if e = tx.QueryRowContext(ctx, `SELECT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&rid); e != nil {
				return ProviderSettlement{}, e
			}
			if _, e = s.providerReceivable(ctx, tx, actor, workspace, rid); e != nil {
				return ProviderSettlement{}, e
			}
			e = requireStripeCollectionEvidence(ctx, tx, workspace, rid)
			if e != nil && !errors.Is(e, ErrConflict) {
				return ProviderSettlement{}, e
			}
			result.ReconciliationRequired = result.ReconciliationRequired || errors.Is(e, ErrConflict)
		}
		return result, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ProviderSettlement{}, err
	}
	if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(input.AccountID)); err != nil {
		return ProviderSettlement{}, err
	}
	categoryIDs := make([]int64, 0, len(lines))
	for _, line := range lines {
		if line.Kind == "fee" {
			categoryIDs = append(categoryIDs, int64(line.CategoryID))
		}
	}
	sort.Slice(categoryIDs, func(i, j int) bool { return categoryIDs[i] < categoryIDs[j] })
	for i, id := range categoryIDs {
		if i > 0 && categoryIDs[i-1] == id {
			continue
		}
		var category int64
		err = tx.QueryRowContext(ctx, `UPDATE transactions_expense_categories SET name=name WHERE workspace_id=$1 AND id=$2 AND archived=FALSE RETURNING id`, workspace, id).Scan(&category)
		if errors.Is(err, sql.ErrNoRows) {
			return ProviderSettlement{}, ErrInvalidInput
		}
		if err != nil {
			return ProviderSettlement{}, err
		}
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return ProviderSettlement{}, err
	}
	if accountRevision != input.ExpectedRevision {
		return ProviderSettlement{}, ErrConflict
	}
	if archived || accountCurrency != input.Currency || input.SettledOn < openingOn || input.SettledOn > today || input.SettledOn < today && input.Reason == "" {
		return ProviderSettlement{}, ErrInvalidInput
	}
	var exists bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finance_provider_settlements WHERE workspace_id=$1 AND reference=$2)`, workspace, input.Reference).Scan(&exists)
	if err != nil {
		return ProviderSettlement{}, err
	}
	if exists {
		return ProviderSettlement{}, ErrConflict
	}
	// The account lock precedes receivable locks, matching receipt writes.
	receivableIDs := make([]int64, 0, len(input.CollectionIDs))
	for _, id := range input.CollectionIDs {
		var rid int64
		err = tx.QueryRowContext(ctx, `SELECT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&rid)
		if errors.Is(err, sql.ErrNoRows) {
			return ProviderSettlement{}, identity.ErrNotFound
		}
		if err != nil {
			return ProviderSettlement{}, err
		}
		receivableIDs = append(receivableIDs, rid)
	}
	sort.Slice(receivableIDs, func(i, j int) bool { return receivableIDs[i] < receivableIDs[j] })
	for i, rid := range receivableIDs {
		if i > 0 && receivableIDs[i-1] == rid {
			continue
		}
		var locked int64
		err = tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, rid).Scan(&locked)
		if errors.Is(err, sql.ErrNoRows) {
			return ProviderSettlement{}, identity.ErrNotFound
		}
		if err != nil {
			return ProviderSettlement{}, err
		}
		if _, err = s.providerReceivable(ctx, tx, actor, workspace, ReceivableID(rid)); err != nil {
			return ProviderSettlement{}, err
		}
		if err = requireStripeCollectionEvidence(ctx, tx, workspace, ReceivableID(rid)); err != nil {
			return ProviderSettlement{}, err
		}
	}
	var gross int64
	for _, id := range input.CollectionIDs {
		c, e := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id))
		if e != nil {
			return ProviderSettlement{}, e
		}
		if c.SettlementID != nil || c.Currency != input.Currency || c.CollectedOn > input.SettledOn {
			return ProviderSettlement{}, ErrConflict
		}
		var refunded int64
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM finance_provider_refunds WHERE workspace_id=$1 AND collection_id=$2`, workspace, c.ID).Scan(&refunded)
		if e != nil {
			return ProviderSettlement{}, e
		}
		if refunded >= c.AmountMinor {
			return ProviderSettlement{}, ErrConflict
		}
		var latestRefund sql.NullString
		e = tx.QueryRowContext(ctx, `SELECT MAX(effective_on) FROM finance_provider_refunds WHERE workspace_id=$1 AND collection_id=$2`, workspace, c.ID).Scan(&latestRefund)
		if e != nil {
			return ProviderSettlement{}, e
		}
		if latestRefund.Valid && latestRefund.String > input.SettledOn {
			return ProviderSettlement{}, ErrConflict
		}
		gross, e = positionAdd(gross, c.AmountMinor-refunded)
		if e != nil {
			return ProviderSettlement{}, ErrInvalidInput
		}
	}
	computed, err := positionAdd(gross, -fee)
	if err == nil {
		computed, err = positionAdd(computed, adjustment)
	}
	if err != nil || computed != net {
		return ProviderSettlement{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var settlementID, movementID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_provider_settlements(workspace_id,account_id,gross_minor,fee_minor,adjustment_minor,adjustment_reason,net_minor,currency,settled_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`, workspace, input.AccountID, gross, fee, adjustment, input.AdjustmentReason, net, input.Currency, input.SettledOn, input.Reference, input.Reason, input.OperationKey, hash, actor.UserID, created).Scan(&settlementID)
	if err != nil {
		return ProviderSettlement{}, err
	}
	for _, line := range lines {
		var category any
		if line.CategoryID > 0 {
			category = line.CategoryID
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_provider_settlement_lines(workspace_id,settlement_id,kind,amount_minor,category,category_id,classification,reference) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, workspace, settlementID, line.Kind, line.AmountMinor, line.Category, category, line.Classification, line.Reference)
		if err != nil {
			return ProviderSettlement{}, err
		}
	}
	for _, id := range input.CollectionIDs {
		result, e := tx.ExecContext(ctx, `UPDATE finance_provider_collections SET settlement_id=$1 WHERE workspace_id=$2 AND id=$3 AND settlement_id IS NULL`, settlementID, workspace, id)
		if e != nil {
			return ProviderSettlement{}, e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return ProviderSettlement{}, e
		}
		if n != 1 {
			return ProviderSettlement{}, ErrConflict
		}
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_account_movements(workspace_id,account_id,amount_minor,effective_on,source_type,source_id,created_by,created_at,operation_key) VALUES($1,$2,$3,$4,'provider_settlement',$5,$6,$7,$8) RETURNING id`, workspace, input.AccountID, net, input.SettledOn, strconv.FormatInt(settlementID, 10), actor.UserID, created, "provider-settlement:"+input.OperationKey).Scan(&movementID)
	if err != nil {
		return ProviderSettlement{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE finance_provider_settlements SET movement_id=$1 WHERE workspace_id=$2 AND id=$3`, movementID, workspace, settlementID)
	if err != nil {
		return ProviderSettlement{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE finance_accounts SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, input.AccountID)
	if err != nil {
		return ProviderSettlement{}, err
	}
	metadata, err := json.Marshal(map[string]string{"reason": input.Reason})
	if err != nil {
		return ProviderSettlement{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.provider_settlement.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_provider_settlement", TargetKey: settlementID, Action: "finance.provider_settlement.create", Outcome: "success", Metadata: string(metadata), CreatedAt: now}); err != nil {
		return ProviderSettlement{}, err
	}
	result, err := loadProviderSettlement(ctx, tx, workspace, settlementID)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}
func (s *Service) GetProviderSettlement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) (ProviderSettlement, []ProviderCollection, error) {
	ctx = withReadFeatureAccess(ctx)
	if id <= 0 {
		return ProviderSettlement{}, nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ProviderSettlement{}, nil, err
	}
	defer tx.Rollback()
	if err = s.providerAccess(ctx, tx, actor, workspace, false); err != nil {
		return ProviderSettlement{}, nil, err
	}
	result, err := loadProviderSettlement(ctx, tx, workspace, id)
	if err != nil {
		return ProviderSettlement{}, nil, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(result.AccountID)); err != nil {
		return ProviderSettlement{}, nil, err
	}
	for _, line := range result.Lines {
		if line.Kind == "fee" {
			if err = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); err != nil {
				return ProviderSettlement{}, nil, err
			}
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND settlement_id=$2 ORDER BY id`, workspace, id)
	if err != nil {
		return ProviderSettlement{}, nil, err
	}
	collections := []ProviderCollection{}
	for rows.Next() {
		c, e := scanProviderCollection(rows)
		if e != nil {
			rows.Close()
			return ProviderSettlement{}, nil, e
		}
		collections = append(collections, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return ProviderSettlement{}, nil, err
	}
	for i := range collections {
		if _, err = s.providerReceivable(ctx, tx, actor, workspace, collections[i].ReceivableID); err != nil {
			return ProviderSettlement{}, nil, err
		}
		err = requireStripeCollectionEvidence(ctx, tx, workspace, collections[i].ReceivableID)
		if err != nil && !errors.Is(err, ErrConflict) {
			return ProviderSettlement{}, nil, err
		}
		collections[i].ReconciliationRequired = errors.Is(err, ErrConflict)
		result.ReconciliationRequired = result.ReconciliationRequired || collections[i].ReconciliationRequired
	}
	if err = tx.Commit(); err != nil {
		return ProviderSettlement{}, nil, err
	}
	return result, collections, nil
}
func loadProviderSettlement(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id int64) (ProviderSettlement, error) {
	var s ProviderSettlement
	err := tx.QueryRowContext(ctx, `SELECT id,account_id,movement_id,gross_minor,fee_minor,adjustment_minor,net_minor,currency,settled_on,reference,reason,adjustment_reason,created_by,created_at FROM finance_provider_settlements WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&s.ID, &s.AccountID, &s.MovementID, &s.GrossMinor, &s.FeeMinor, &s.AdjustmentMinor, &s.NetMinor, &s.Currency, &s.SettledOn, &s.Reference, &s.Reason, &s.AdjustmentReason, &s.CreatedBy, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return s, identity.ErrNotFound
	}
	if err != nil {
		return s, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM finance_provider_collections WHERE workspace_id=$1 AND settlement_id=$2 ORDER BY id`, workspace, id)
	if err != nil {
		return s, err
	}
	s.CollectionIDs = []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return s, err
		}
		s.CollectionIDs = append(s.CollectionIDs, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT kind,amount_minor,category,COALESCE(category_id,0),classification,reference FROM finance_provider_settlement_lines WHERE workspace_id=$1 AND settlement_id=$2 ORDER BY id`, workspace, id)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	s.Lines = []ProviderSettlementLine{}
	for rows.Next() {
		var line ProviderSettlementLine
		if err = rows.Scan(&line.Kind, &line.AmountMinor, &line.Category, &line.CategoryID, &line.Classification, &line.Reference); err != nil {
			return s, err
		}
		s.Lines = append(s.Lines, line)
	}
	return s, rows.Err()
}

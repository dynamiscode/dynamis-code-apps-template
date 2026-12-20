package finance

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

var ErrStripeInvalid = errors.New("invalid Stripe intake request")

type StripeService struct {
	db      *sql.DB
	finance *Service
	keys    *secretbox.Keyring
	reader  stripeReader
}
type StripeConnectInput struct {
	APIKey        string `json:"apiKey"`
	WebhookSecret string `json:"webhookSecret"`
	Environment   string `json:"environment"`
}
type StripeConnection struct {
	AccountID     string `json:"accountId"`
	Environment   string `json:"environment"`
	EndpointToken string `json:"endpointToken,omitempty"`
	Active        bool   `json:"active"`
}
type StripeReview struct {
	ID                     int64         `json:"id"`
	StripeAccountID        string        `json:"stripeAccountId"`
	Environment            string        `json:"environment"`
	EventCreated           string        `json:"eventCreated"`
	ObjectType             string        `json:"objectType"`
	ObjectID               string        `json:"objectId"`
	AmountMinor            *int64        `json:"amountMinor"`
	Currency               string        `json:"currency"`
	PaymentIntentID        string        `json:"paymentIntentId"`
	ChargeID               string        `json:"chargeId"`
	ProviderStatus         string        `json:"providerStatus"`
	ReconciliationStatus   string        `json:"reconciliationStatus"`
	OriginalEventID        string        `json:"originalEventId"`
	LatestEventID          string        `json:"latestEventId"`
	ReviewNote             string        `json:"reviewNote"`
	AlreadyLinked          bool          `json:"alreadyLinked"`
	ReconciliationRequired bool          `json:"reconciliationRequired"`
	LinkedReceivableID     *ReceivableID `json:"linkedReceivableId"`
}

func NewStripeService(db *sql.DB, auth *identity.Service, keys *secretbox.Keyring) *StripeService {
	return &StripeService{db: db, finance: NewService(db, auth), keys: keys, reader: newStripeHTTPReader()}
}

func (s *StripeService) authorizeConfig(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	if err := s.finance.authorize(ctx, tx, actor, workspace, identity.WebhooksManage); err != nil {
		return err
	}
	var role identity.Role
	if err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrForbidden
		}
		return err
	}
	if role != identity.Owner && role != identity.Admin {
		return identity.ErrForbidden
	}
	return nil
}
func stripeHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func stripeNow() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func (s *StripeService) audit(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, eventType, targetType string, targetKey int64, metadata string) error {
	return s.finance.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: eventType, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: targetType, TargetKey: targetKey, Action: eventType, Outcome: "success", Metadata: metadata, CreatedAt: time.Now().UTC()})
}

func (s *StripeService) Connect(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input StripeConnectInput) (StripeConnection, error) {
	if (input.Environment != "test" && input.Environment != "live") || !strings.HasPrefix(input.APIKey, "rk_"+input.Environment+"_") || !strings.HasPrefix(input.WebhookSecret, "whsec_") || !validText(input.APIKey, 512) || !validText(input.WebhookSecret, 512) {
		return StripeConnection{}, ErrStripeInvalid
	}
	api, apiVersion, err := s.keys.Seal(input.APIKey)
	if err != nil {
		return StripeConnection{}, err
	}
	secret, secretVersion, err := s.keys.Seal(input.WebhookSecret)
	if err != nil {
		return StripeConnection{}, err
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return StripeConnection{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := stripeNow()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return StripeConnection{}, err
	}
	if err = s.authorizeConfig(ctx, tx, actor, workspace); err != nil {
		tx.Rollback()
		return StripeConnection{}, err
	}
	var active int
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_connections WHERE workspace_id=$1 AND active=TRUE`, workspace).Scan(&active)
	if err != nil {
		tx.Rollback()
		return StripeConnection{}, err
	}
	if active != 0 {
		tx.Rollback()
		return StripeConnection{}, ErrConflict
	}
	var pending int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_stripe_connections (workspace_id,stripe_account_id,environment,active,endpoint_token_hash,encrypted_api_key,api_key_version,encrypted_webhook_secret,webhook_secret_key_version,created_at,updated_at) VALUES ($1,'',$2,FALSE,$3,$4,$5,$6,$7,$8,$8) RETURNING id`, workspace, input.Environment, stripeHash(token), api, apiVersion, secret, secretVersion, now).Scan(&pending)
	if err != nil {
		tx.Rollback()
		return StripeConnection{}, err
	}
	if err = tx.Commit(); err != nil {
		return StripeConnection{}, err
	}
	defer s.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM finance_stripe_connections WHERE id=$1 AND active=FALSE AND stripe_account_id=''`, pending)
	account, err := s.reader.Account(ctx, input.APIKey)
	if err != nil {
		return StripeConnection{}, err
	}
	if !strings.HasPrefix(account.ID, "acct_") || account.Object != "account" {
		return StripeConnection{}, ErrStripeInvalid
	}
	tx, err = s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return StripeConnection{}, err
	}
	defer tx.Rollback()
	if err = s.authorizeConfig(ctx, tx, actor, workspace); err != nil {
		return StripeConnection{}, err
	}
	var foreign int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_stripe_connections WHERE stripe_account_id=$1 AND workspace_id<>$2`, account.ID, workspace).Scan(&foreign); err != nil {
		return StripeConnection{}, err
	}
	if foreign != 0 {
		return StripeConnection{}, ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE finance_stripe_connections SET stripe_account_id=$1,active=TRUE,updated_at=$2 WHERE id=$3 AND workspace_id=$4 AND active=FALSE AND encrypted_api_key IS NOT NULL`, account.ID, stripeNow(), pending, workspace)
	if err != nil {
		return StripeConnection{}, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return StripeConnection{}, err
	}
	if n != 1 {
		return StripeConnection{}, ErrConflict
	}
	if err = s.audit(ctx, tx, actor, workspace, "finance.stripe.connected", "finance_stripe_connection", pending, "{}"); err != nil {
		return StripeConnection{}, err
	}
	if err = tx.Commit(); err != nil {
		return StripeConnection{}, err
	}
	return StripeConnection{AccountID: account.ID, Environment: input.Environment, EndpointToken: token, Active: true}, nil
}
func (s *StripeService) Disconnect(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.authorizeConfig(ctx, tx, actor, workspace); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE finance_stripe_connections SET active=FALSE, encrypted_api_key=NULL, api_key_version=NULL, encrypted_webhook_secret=NULL, webhook_secret_key_version=NULL, updated_at=$1 WHERE workspace_id=$2 AND (active=TRUE OR stripe_account_id='')`, stripeNow(), workspace)
	if err != nil {
		return err
	}
	if err = s.audit(ctx, tx, actor, workspace, "finance.stripe.disconnected", "workspace", int64(workspace), "{}"); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *StripeService) Connection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (StripeConnection, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return StripeConnection{}, err
	}
	defer tx.Rollback()
	if err = s.authorizeConfig(ctx, tx, actor, workspace); err != nil {
		return StripeConnection{}, err
	}
	var c StripeConnection
	err = tx.QueryRowContext(ctx, `SELECT stripe_account_id,environment,active FROM finance_stripe_connections WHERE workspace_id=$1 AND active=TRUE`, workspace).Scan(&c.AccountID, &c.Environment, &c.Active)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return StripeConnection{}, err
	}
	if err = tx.Commit(); err != nil {
		return StripeConnection{}, err
	}
	return c, nil
}
func (s *StripeService) Reviews(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, page int) ([]StripeReview, error) {
	if page < 1 || page > 10000 {
		return nil, ErrStripeInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.finance.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	items := []StripeReview{}
	var lastID int64
	visible := 0
	for len(items) < 51 {
		rows, err := tx.QueryContext(ctx, `SELECT r.id,r.stripe_account_id,r.environment,e.event_created,r.object_type,r.object_id,CASE WHEN r.object_type='payment_intent' THEN e.received_amount_minor ELSE r.amount_minor END,COALESCE(r.currency,''),COALESCE(r.payment_intent_id,''),COALESCE(r.charge_id,''),r.provider_status,r.reconciliation_status,r.original_event_id,r.latest_event_id,r.review_note FROM finance_stripe_object_reviews r JOIN finance_stripe_events e ON e.workspace_id=r.workspace_id AND e.stripe_account_id=r.stripe_account_id AND e.environment=r.environment AND e.event_id=r.latest_event_id WHERE r.workspace_id=$1 AND ($2=0 OR r.id<$2) ORDER BY r.id DESC LIMIT 100`, workspace, lastID)
		if err != nil {
			return nil, err
		}
		batch := []StripeReview{}
		for rows.Next() {
			var r StripeReview
			if err = rows.Scan(&r.ID, &r.StripeAccountID, &r.Environment, &r.EventCreated, &r.ObjectType, &r.ObjectID, &r.AmountMinor, &r.Currency, &r.PaymentIntentID, &r.ChargeID, &r.ProviderStatus, &r.ReconciliationStatus, &r.OriginalEventID, &r.LatestEventID, &r.ReviewNote); err != nil {
				rows.Close()
				return nil, err
			}
			batch = append(batch, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		for _, r := range batch {
			lastID = r.ID
			err = s.reviewRelatedAccess(ctx, tx, actor, workspace, r.ID)
			if errors.Is(err, identity.ErrNotFound) || errors.Is(err, errStripeUnresolved) {
				continue
			}
			if err != nil {
				return nil, err
			}
			r.LinkedReceivableID, r.ReconciliationRequired, err = s.reviewCollectionState(ctx, tx, workspace, r.ID)
			if err != nil {
				return nil, err
			}
			r.AlreadyLinked = r.LinkedReceivableID != nil
			if r.AlreadyLinked && !r.ReconciliationRequired && r.ReconciliationStatus == "reviewed" {
				continue
			}
			visible++
			if visible > (page-1)*50 {
				items = append(items, r)
				if len(items) == 51 {
					break
				}
			}
		}
		if len(batch) < 100 {
			break
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return items, nil
}
func (s *StripeService) Reconcile(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, reviewID int64, status, note string) error {
	_, err := retryProvider(ctx, func() (struct{}, error) {
		return struct{}{}, s.reconcile(ctx, actor, workspace, reviewID, status, note)
	})
	return err
}

func (s *StripeService) reconcile(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, reviewID int64, status, note string) error {
	if reviewID <= 0 || (status != "reviewed" && status != "unmatched" && status != "unknown") || !validText(note, 1000) {
		return ErrStripeInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.finance.providerAccess(ctx, tx, actor, workspace, true); err != nil {
		return err
	}
	var locked int64
	err = tx.QueryRowContext(ctx, `UPDATE finance_stripe_object_reviews SET updated_at=updated_at WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, reviewID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err = s.reviewRelatedAccess(ctx, tx, actor, workspace, reviewID); err != nil {
		return stripeReviewError(err)
	}
	reviewedAt := stripeNow()
	result, err := tx.ExecContext(ctx, `UPDATE finance_stripe_object_reviews SET reconciliation_status=$1,review_note=$2,reviewed_by=$3,reviewed_at=$4,updated_at=$4 WHERE id=$5 AND workspace_id=$6`, status, note, actor.UserID, reviewedAt, reviewID, workspace)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_review_history (workspace_id,review_id,reconciliation_status,note,reviewed_by,reviewed_at) VALUES ($1,$2,$3,$4,$5,$6)`, workspace, reviewID, status, note, actor.UserID, reviewedAt); err != nil {
		return err
	}
	metadata, err := json.Marshal(struct {
		Status   string `json:"status"`
		NoteHash string `json:"noteSha256"`
	}{status, stripeHash(note)})
	if err != nil {
		return err
	}
	if err = s.audit(ctx, tx, actor, workspace, "finance.stripe.reviewed", "finance_stripe_review", reviewID, string(metadata)); err != nil {
		return err
	}
	return tx.Commit()
}

type stripeConnectionSecret struct {
	id, revision                       int64
	workspace                          identity.WorkspaceID
	account, environment, api, webhook string
	apiVersion, webhookVersion         int
}

func (s *StripeService) Ingest(ctx context.Context, endpointToken, signature string, body []byte) error {
	if endpointToken == "" || len(body) > 1<<20 {
		return ErrStripeInvalid
	}
	var c stripeConnectionSecret
	err := s.db.QueryRowContext(ctx, `SELECT id,workspace_id,stripe_account_id,environment,encrypted_api_key,api_key_version,encrypted_webhook_secret,webhook_secret_key_version,revision FROM finance_stripe_connections WHERE endpoint_token_hash=$1 AND active=TRUE`, stripeHash(endpointToken)).Scan(&c.id, &c.workspace, &c.account, &c.environment, &c.api, &c.apiVersion, &c.webhook, &c.webhookVersion, &c.revision)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrStripeInvalid
	}
	if err != nil {
		return err
	}
	secret, err := s.keys.Open(c.webhookVersion, c.webhook)
	if err != nil {
		return err
	}
	event, err := VerifyStripeSnapshot(body, signature, secret, time.Now())
	if err != nil {
		return ErrStripeInvalid
	}
	var envelope struct {
		ID       string  `json:"id"`
		Livemode *bool   `json:"livemode"`
		Account  *string `json:"account"`
	}
	if json.Unmarshal(body, &envelope) != nil || envelope.ID == "" || envelope.Livemode == nil || (envelope.Account != nil && (*envelope.Account == "" || *envelope.Account != c.account)) || event.Livemode != (c.environment == "live") {
		return ErrStripeInvalid
	}
	// Admission is checked again after provider reads and before committing.
	admission, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	for _, feature := range []string{"transactions", "finance"} {
		ok, featureErr := s.finance.auth.FeatureAvailableInTx(ctx, admission, c.workspace, feature)
		if featureErr != nil {
			admission.Rollback()
			return featureErr
		}
		if !ok {
			admission.Rollback()
			return identity.ErrForbidden
		}
	}
	var active bool
	err = admission.QueryRowContext(ctx, `SELECT active FROM finance_stripe_connections WHERE id=$1 AND workspace_id=$2`, c.id, c.workspace).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		admission.Rollback()
		return ErrStripeInvalid
	}
	if err != nil {
		admission.Rollback()
		return err
	}
	if err = admission.Commit(); err != nil {
		return err
	}
	key, err := s.keys.Open(c.apiVersion, c.api)
	if err != nil {
		return err
	}
	confirmed, err := s.reader.Event(ctx, key, event.EventID)
	if err != nil {
		return errStripeUnavailable
	}
	if !sameStripeSnapshot(event, confirmed) {
		return ErrStripeInvalid
	}
	objectType, objectID := event.ObjectType, event.ObjectID
	reviewPaymentIntent, reviewCharge := event.PaymentIntent, event.Charge
	receivedCurrency, receivedStatus := event.Currency, event.Status
	incompletePayment := event.RequiresReview && event.EventType == "payment_intent.succeeded" && event.ObjectType == "payment_intent" && strings.HasPrefix(event.ObjectID, "pi_")
	dispute := (event.EventType == "charge.dispute.created" || event.EventType == "charge.dispute.closed") && event.ObjectType == "dispute" && strings.HasPrefix(event.ObjectID, "dp_") && event.Status != "" && event.Amount != nil && event.Currency != ""
	// Unrecognized or incomplete snapshots must not replace known object evidence.
	if (event.RequiresReview && !dispute && !incompletePayment) || (event.ObjectType == "refund" && !strings.HasPrefix(event.ObjectID, "re_")) {
		event.ObjectType = "event"
		event.ObjectID = event.EventID
		event.Status = "unknown"
		event.Amount = nil
		event.Currency = ""
		event.PaymentIntent = ""
		event.Charge = ""
	} else if dispute || incompletePayment {
		event.Status = "unknown"
	}
	if objectType == "payment_intent" && event.RequiresReview {
		receivedStatus = ""
	}
	refundUnknown := false
	if event.ObjectType == "refund" {
		current, e := s.reader.Refund(ctx, key, event.ObjectID)
		if e != nil || current.ID != event.ObjectID || current.Object != "refund" || current.Amount <= 0 || current.Currency == "" || (current.Status != "pending" && current.Status != "requires_action" && current.Status != "succeeded" && current.Status != "failed" && current.Status != "canceled") {
			refundUnknown = true
			event.Status = "unknown"
			event.Amount = nil
			event.Currency = ""
			event.PaymentIntent = ""
			event.Charge = ""
		} else {
			event.Status = current.Status
			event.Amount = &current.Amount
			event.Currency = current.Currency
			event.PaymentIntent = current.PaymentIntent
			event.Charge = current.Charge
		}
	}
	if event.ObjectType == "" {
		event.ObjectType = "event"
	}
	if event.ObjectID == "" {
		event.ObjectID = event.EventID
	}
	if event.Status == "" {
		event.Status = "unknown"
	}
	_, err = retryProvider(ctx, func() (struct{}, error) {
		return struct{}{}, s.persistStripeEvent(ctx, c, event, objectType, objectID, receivedCurrency, receivedStatus, reviewPaymentIntent, reviewCharge, refundUnknown || incompletePayment)
	})
	return err
}

func (s *StripeService) persistStripeEvent(ctx context.Context, c stripeConnectionSecret, event StripeSnapshot, objectType, objectID, receivedCurrency, receivedStatus, reviewPaymentIntent, reviewCharge string, preserveReviewEvidence bool) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, feature := range []string{"transactions", "finance"} {
		ok, e := s.finance.auth.FeatureAvailableInTx(ctx, tx, c.workspace, feature)
		if e != nil {
			return e
		}
		if !ok {
			return identity.ErrForbidden
		}
	}
	// This write locks the active connection until commit, so disconnect cannot race intake.
	result, err := tx.ExecContext(ctx, `UPDATE finance_stripe_connections SET updated_at=$1, revision=revision+1 WHERE id=$2 AND workspace_id=$3 AND active=TRUE AND revision=$4`, stripeNow(), c.id, c.workspace, c.revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	if objectType == "payment_intent" {
		rows, e := tx.QueryContext(ctx, `SELECT DISTINCT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND provider='stripe' AND provider_account=$2 AND provider_environment=$3 AND provider_object_type=$4 AND provider_reference=$5 ORDER BY receivable_id`, c.workspace, c.account, c.environment, objectType, objectID)
		if e != nil {
			return e
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, id := range ids {
			if _, e = tx.ExecContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2`, c.workspace, id); e != nil {
				return e
			}
		}
	}
	now := stripeNow()
	created := time.Unix(event.Created, 0).UTC().Format(time.RFC3339)
	result, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_events (workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status,review_payment_intent_id,review_charge_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),NULLIF($14,'')) ON CONFLICT (stripe_account_id,environment,event_id) DO NOTHING`, c.workspace, c.account, c.environment, event.EventID, event.EventType, objectType, objectID, created, now, event.AmountReceived, receivedCurrency, receivedStatus, reviewPaymentIntent, reviewCharge)
	if err != nil {
		return err
	}
	n, err = result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return tx.Commit()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id,stripe_account_id,environment,object_type,object_id,amount_minor,currency,payment_intent_id,charge_id,provider_status,reconciliation_status,original_event_id,latest_event_id,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'unknown',$11,$11,$12,$12) ON CONFLICT (workspace_id,stripe_account_id,environment,object_type,object_id) DO UPDATE SET amount_minor=CASE WHEN $13 THEN finance_stripe_object_reviews.amount_minor ELSE excluded.amount_minor END,currency=CASE WHEN $13 THEN finance_stripe_object_reviews.currency ELSE excluded.currency END,payment_intent_id=CASE WHEN $13 THEN finance_stripe_object_reviews.payment_intent_id ELSE excluded.payment_intent_id END,charge_id=CASE WHEN $13 THEN finance_stripe_object_reviews.charge_id ELSE excluded.charge_id END,provider_status=excluded.provider_status,reconciliation_status='unknown',latest_event_id=excluded.latest_event_id,reviewed_by=NULL,reviewed_at=NULL,review_note='',updated_at=excluded.updated_at`, c.workspace, c.account, c.environment, event.ObjectType, event.ObjectID, event.Amount, event.Currency, event.PaymentIntent, event.Charge, event.Status, event.EventID, now, preserveReviewEvidence)
	if err != nil {
		return err
	}
	return tx.Commit()
}

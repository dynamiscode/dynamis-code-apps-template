package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type StripeReviewLinkEvidence struct {
	Account, Environment, ObjectType, ObjectID, EventID, PaymentIntentID, EvidenceReference, Reason, OperationKey string
	Attested                                                                                                      bool
}

func (s *StripeService) AttestReviewLink(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input StripeReviewLinkEvidence) error {
	_, err := retryProvider(ctx, func() (struct{}, error) {
		return struct{}{}, s.attestReviewLink(ctx, actor, workspace, input)
	})
	return err
}

func (s *StripeService) attestReviewLink(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input StripeReviewLinkEvidence) error {
	input.Account = strings.TrimSpace(input.Account)
	input.Environment = strings.TrimSpace(input.Environment)
	input.ObjectType = strings.TrimSpace(input.ObjectType)
	input.ObjectID = strings.TrimSpace(input.ObjectID)
	input.EventID = strings.TrimSpace(input.EventID)
	input.PaymentIntentID = strings.TrimSpace(input.PaymentIntentID)
	input.EvidenceReference = strings.TrimSpace(input.EvidenceReference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if !input.Attested || input.Account == "" || (input.Environment != "test" && input.Environment != "live") || input.ObjectType == "" || input.ObjectID == "" || input.EventID == "" || !strings.HasPrefix(input.PaymentIntentID, "pi_") || len(input.PaymentIntentID) <= 3 || input.EvidenceReference == "" || input.Reason == "" || input.OperationKey == "" || !validText(input.Account, 200) || !validText(input.ObjectType, 100) || !validText(input.ObjectID, 200) || !validText(input.EventID, 200) || !validText(input.PaymentIntentID, 200) || !validText(input.EvidenceReference, 1000) || !validText(input.Reason, 1000) || !validText(input.OperationKey, 200) {
		return ErrInvalidInput
	}
	hash, err := receiptHash(input)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role identity.Role
	err = tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) || err == nil && role != identity.Owner && role != identity.Admin {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err = s.finance.providerAccess(ctx, tx, actor, workspace, true); err != nil {
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
			return identity.ErrNotFound
		}
		return err
	}
	if input.ObjectType == "payment_intent" && input.ObjectID != input.PaymentIntentID {
		return identity.ErrNotFound
	}
	var reviewID int64
	err = tx.QueryRowContext(ctx, `SELECT r.id FROM finance_stripe_events e JOIN finance_stripe_object_reviews r ON r.workspace_id=e.workspace_id AND r.stripe_account_id=e.stripe_account_id AND r.environment=e.environment AND ((r.object_type=e.object_type AND r.object_id=e.object_id) OR (r.object_type='event' AND r.object_id=e.event_id)) WHERE e.workspace_id=$1 AND e.stripe_account_id=$2 AND e.environment=$3 AND e.object_type=$4 AND e.object_id=$5 AND e.event_id=$6 AND (e.review_payment_intent_id IS NULL OR e.review_payment_intent_id='' OR e.review_payment_intent_id=$7) ORDER BY CASE WHEN r.object_type='event' AND r.object_id=e.event_id THEN 0 ELSE 1 END, r.id LIMIT 1`, workspace, input.Account, input.Environment, input.ObjectType, input.ObjectID, input.EventID, input.PaymentIntentID).Scan(&reviewID)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	var conflicting bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_stripe_object_reviews r WHERE r.workspace_id=$1 AND r.id=$2 AND ((r.payment_intent_id IS NOT NULL AND r.payment_intent_id<>'' AND r.payment_intent_id<>$3) OR EXISTS (SELECT 1 FROM finance_stripe_events e WHERE e.workspace_id=r.workspace_id AND e.stripe_account_id=r.stripe_account_id AND e.environment=r.environment AND ((r.object_type=e.object_type AND r.object_id=e.object_id) OR (r.object_type='event' AND r.object_id=e.event_id)) AND e.review_payment_intent_id IS NOT NULL AND e.review_payment_intent_id<>'' AND e.review_payment_intent_id<>$3)))`, workspace, reviewID, input.PaymentIntentID).Scan(&conflicting)
	if err != nil {
		return err
	}
	if conflicting {
		return identity.ErrNotFound
	}
	var collectionID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM finance_provider_collections WHERE workspace_id=$1 AND provider='stripe' AND provider_account=$2 AND provider_environment=$3 AND provider_object_type='payment_intent' AND provider_reference=$4 ORDER BY id LIMIT 1`, workspace, input.Account, input.Environment, input.PaymentIntentID).Scan(&collectionID)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT c.receivable_id FROM finance_provider_collections c WHERE c.workspace_id=$1 AND c.provider='stripe' AND c.provider_account=$2 AND c.provider_environment=$3 AND c.provider_object_type='payment_intent' AND (c.provider_reference=$4 OR c.provider_reference IN (SELECT e.review_payment_intent_id FROM finance_stripe_events e JOIN finance_stripe_object_reviews r ON r.workspace_id=e.workspace_id AND r.stripe_account_id=e.stripe_account_id AND r.environment=e.environment AND ((r.object_type=e.object_type AND r.object_id=e.object_id) OR (r.object_type='event' AND r.object_id=e.event_id)) WHERE r.workspace_id=$1 AND r.id=$5) OR c.provider_reference IN (SELECT a.payment_intent_id FROM finance_stripe_review_attestations a WHERE a.workspace_id=$1 AND a.review_id=$5) OR c.provider_reference IN (SELECT r.payment_intent_id FROM finance_stripe_object_reviews r WHERE r.workspace_id=$1 AND r.id=$5)) ORDER BY c.receivable_id`, workspace, input.Account, input.Environment, input.PaymentIntentID, reviewID)
	if err != nil {
		return err
	}
	var ids []ReceivableID
	for rows.Next() {
		var id ReceivableID
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = s.finance.providerReceivable(ctx, tx, actor, workspace, id); err != nil {
			if errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
				return identity.ErrNotFound
			}
			return err
		}
	}
	var existingHash string
	var existingActor identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,reviewed_by FROM finance_stripe_review_attestations WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingHash, &existingActor)
	if err == nil {
		if existingHash != hash || existingActor != actor.UserID {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var existingID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM finance_stripe_review_attestations WHERE workspace_id=$1 AND stripe_account_id=$2 AND environment=$3 AND event_id=$4`, workspace, input.Account, input.Environment, input.EventID).Scan(&existingID)
	if err == nil {
		return ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_stripe_review_attestations (workspace_id,review_id,stripe_account_id,environment,object_type,object_id,event_id,payment_intent_id,collection_id,evidence_reference,reason,operation_key,request_hash,reviewed_by,reviewed_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`, workspace, reviewID, input.Account, input.Environment, input.ObjectType, input.ObjectID, input.EventID, input.PaymentIntentID, collectionID, input.EvidenceReference, input.Reason, input.OperationKey, hash, actor.UserID, stripeNow()).Scan(&id)
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(struct {
		EvidenceHash string `json:"evidenceSha256"`
		ReasonHash   string `json:"reasonSha256"`
	}{stripeHash(input.EvidenceReference), stripeHash(input.Reason)})
	if err != nil {
		return err
	}
	if err = s.audit(ctx, tx, actor, workspace, "finance.stripe.review_link_attested", "finance_stripe_review_attestation", id, string(metadata)); err != nil {
		return err
	}
	return tx.Commit()
}

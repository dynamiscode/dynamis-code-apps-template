package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var errStripeUnresolved = errors.New("unresolved Stripe review provenance")

func stripeReviewError(err error) error {
	if errors.Is(err, errStripeUnresolved) {
		return identity.ErrNotFound
	}
	return err
}

// reviewRelatedAccess requires immutable, account-scoped provenance before exposing related records.
func (s *StripeService) reviewRelatedAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, reviewID int64) error {
	var account, environment, objectType, objectID, paymentIntent, charge, latestEvent string
	err := tx.QueryRowContext(ctx, `SELECT stripe_account_id,environment,object_type,object_id,COALESCE(payment_intent_id,''),COALESCE(charge_id,''),latest_event_id FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND id=$2`, workspace, reviewID).Scan(&account, &environment, &objectType, &objectID, &paymentIntent, &charge, &latestEvent)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	switch objectType {
	case "payment_intent":
		if !strings.HasPrefix(objectID, "pi_") {
			return errStripeUnresolved
		}
		paymentIntent = objectID
	case "refund", "dispute", "event":
		if !strings.HasPrefix(paymentIntent, "pi_") {
			err = tx.QueryRowContext(ctx, `SELECT a.payment_intent_id FROM finance_stripe_review_attestations a JOIN finance_stripe_events e ON e.workspace_id=a.workspace_id AND e.stripe_account_id=a.stripe_account_id AND e.environment=a.environment AND e.event_id=a.event_id AND e.object_type=a.object_type AND e.object_id=a.object_id JOIN finance_provider_collections c ON c.workspace_id=a.workspace_id AND c.id=a.collection_id AND c.provider='stripe' AND c.provider_account=a.stripe_account_id AND c.provider_environment=a.environment AND c.provider_object_type='payment_intent' AND c.provider_reference=a.payment_intent_id WHERE a.workspace_id=$1 AND a.review_id=$2 AND a.stripe_account_id=$3 AND a.environment=$4 AND a.event_id=$5`, workspace, reviewID, account, environment, latestEvent).Scan(&paymentIntent)
			if errors.Is(err, sql.ErrNoRows) {
				return errStripeUnresolved
			}
			if err != nil {
				return err
			}
		}
		if !strings.HasPrefix(paymentIntent, "pi_") {
			return errStripeUnresolved
		}
		var count int
		var ambiguous bool
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(MAX(CASE WHEN e.review_payment_intent_id IS NOT NULL AND e.review_payment_intent_id<>'' THEN CASE WHEN e.review_payment_intent_id<>$6 OR ($4<>'event' AND e.review_charge_id IS NOT NULL AND COALESCE(e.review_charge_id,'')<>$7) THEN 1 ELSE 0 END WHEN NOT EXISTS (SELECT 1 FROM finance_stripe_review_attestations a WHERE a.workspace_id=e.workspace_id AND a.review_id=$8 AND a.stripe_account_id=e.stripe_account_id AND a.environment=e.environment AND a.event_id=e.event_id AND a.object_type=e.object_type AND a.object_id=e.object_id AND a.payment_intent_id=$6 AND EXISTS (SELECT 1 FROM finance_provider_collections c WHERE c.workspace_id=a.workspace_id AND c.id=a.collection_id AND c.provider='stripe' AND c.provider_account=a.stripe_account_id AND c.provider_environment=a.environment AND c.provider_object_type='payment_intent' AND c.provider_reference=a.payment_intent_id)) THEN 1 ELSE 0 END),0)<>0 FROM finance_stripe_events e WHERE e.workspace_id=$1 AND e.stripe_account_id=$2 AND e.environment=$3 AND ((e.object_type=$4 AND e.object_id=$5) OR ($4='event' AND e.event_id=$5))`, workspace, account, environment, objectType, objectID, paymentIntent, charge, reviewID).Scan(&count, &ambiguous)
		if err != nil {
			return err
		}
		if count == 0 || ambiguous {
			return errStripeUnresolved
		}
	default:
		return errStripeUnresolved
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND provider='stripe' AND provider_account=$2 AND provider_environment=$3 AND provider_object_type='payment_intent' AND provider_reference=$4 ORDER BY receivable_id`, workspace, account, environment, paymentIntent)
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
	if objectType != "payment_intent" && len(ids) == 0 {
		return errStripeUnresolved
	}
	for _, id := range ids {
		if _, err = s.finance.providerReceivable(ctx, tx, actor, workspace, id); err != nil {
			if errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
				return identity.ErrNotFound
			}
			return err
		}
	}
	return nil
}

func (s *StripeService) UnresolvedReviews(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	unresolved, err := s.unresolvedReviewsInTx(ctx, tx, actor, workspace)
	if err != nil {
		return false, err
	}
	return unresolved, tx.Commit()
}

func (s *StripeService) unresolvedReviewsInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	var role identity.Role
	err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) || err == nil && role != identity.Owner && role != identity.Admin {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = s.finance.providerAccess(ctx, tx, actor, workspace, true); err != nil {
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	var orphan bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM finance_stripe_events e WHERE e.workspace_id=$1 AND NOT EXISTS (SELECT 1 FROM finance_stripe_object_reviews r WHERE r.workspace_id=e.workspace_id AND r.stripe_account_id=e.stripe_account_id AND r.environment=e.environment AND ((r.object_type=e.object_type AND r.object_id=e.object_id) OR (r.object_type='event' AND r.object_id=e.event_id))))`, workspace).Scan(&orphan)
	if err != nil || orphan {
		return orphan, err
	}
	var lastID int64
	for {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND id>$2 ORDER BY id LIMIT 100`, workspace, lastID)
		if err != nil {
			return false, err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return false, err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return false, err
		}
		for _, id := range ids {
			lastID = id
			err = s.reviewRelatedAccess(ctx, tx, actor, workspace, id)
			if errors.Is(err, errStripeUnresolved) {
				return true, nil
			}
			if err != nil && !errors.Is(err, identity.ErrNotFound) {
				return false, err
			}
		}
		if len(ids) < 100 {
			return false, nil
		}
	}
}

func (s *StripeService) reviewCollectionState(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reviewID int64) (*ReceivableID, bool, error) {
	var receivable ReceivableID
	err := tx.QueryRowContext(ctx, `SELECT c.receivable_id FROM finance_stripe_object_reviews r JOIN finance_provider_collections c ON c.workspace_id=r.workspace_id AND c.provider='stripe' AND c.provider_account=r.stripe_account_id AND c.provider_environment=r.environment AND c.provider_object_type=r.object_type AND c.provider_reference=r.object_id WHERE r.workspace_id=$1 AND r.id=$2`, workspace, reviewID).Scan(&receivable)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	err = requireStripeCollectionEvidence(ctx, tx, workspace, receivable)
	if errors.Is(err, ErrConflict) {
		return &receivable, true, nil
	}
	return &receivable, false, err
}

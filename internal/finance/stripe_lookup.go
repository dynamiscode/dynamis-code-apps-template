package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// LookupStripeReview reads one provider object without changing financial records.
func (s *StripeService) LookupStripeReview(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, account, environment, objectType, objectID string) (StripeReview, error) {
	if account == "" || (environment != "test" && environment != "live") || objectType == "" || objectID == "" {
		return StripeReview{}, ErrStripeInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return StripeReview{}, err
	}
	defer tx.Rollback()
	if err := s.finance.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return StripeReview{}, err
	}
	var review StripeReview
	err = tx.QueryRowContext(ctx, `SELECT r.id,r.stripe_account_id,r.environment,e.event_created,r.object_type,r.object_id,CASE WHEN r.object_type='payment_intent' THEN e.received_amount_minor ELSE r.amount_minor END,COALESCE(r.currency,''),COALESCE(r.payment_intent_id,''),COALESCE(r.charge_id,''),r.provider_status,r.reconciliation_status,r.original_event_id,r.latest_event_id,r.review_note FROM finance_stripe_object_reviews r JOIN finance_stripe_events e ON e.workspace_id=r.workspace_id AND e.stripe_account_id=r.stripe_account_id AND e.environment=r.environment AND e.event_id=r.latest_event_id WHERE r.workspace_id=$1 AND r.stripe_account_id=$2 AND r.environment=$3 AND r.object_type=$4 AND r.object_id=$5`, workspace, account, environment, objectType, objectID).Scan(&review.ID, &review.StripeAccountID, &review.Environment, &review.EventCreated, &review.ObjectType, &review.ObjectID, &review.AmountMinor, &review.Currency, &review.PaymentIntentID, &review.ChargeID, &review.ProviderStatus, &review.ReconciliationStatus, &review.OriginalEventID, &review.LatestEventID, &review.ReviewNote)
	if errors.Is(err, sql.ErrNoRows) {
		return StripeReview{}, identity.ErrNotFound
	}
	if err != nil {
		return StripeReview{}, err
	}
	if err = s.reviewRelatedAccess(ctx, tx, actor, workspace, review.ID); err != nil {
		return StripeReview{}, stripeReviewError(err)
	}
	review.LinkedReceivableID, review.ReconciliationRequired, err = s.reviewCollectionState(ctx, tx, workspace, review.ID)
	if err != nil {
		return StripeReview{}, err
	}
	review.AlreadyLinked = review.LinkedReceivableID != nil
	if err := tx.Commit(); err != nil {
		return StripeReview{}, err
	}
	return review, nil
}

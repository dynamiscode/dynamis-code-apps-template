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
	err = tx.QueryRowContext(ctx, `SELECT id,object_type,object_id,amount_minor,COALESCE(currency,''),COALESCE(payment_intent_id,''),COALESCE(charge_id,''),provider_status,reconciliation_status,original_event_id,latest_event_id,review_note FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND stripe_account_id=$2 AND environment=$3 AND object_type=$4 AND object_id=$5`, workspace, account, environment, objectType, objectID).Scan(&review.ID, &review.ObjectType, &review.ObjectID, &review.AmountMinor, &review.Currency, &review.PaymentIntentID, &review.ChargeID, &review.ProviderStatus, &review.ReconciliationStatus, &review.OriginalEventID, &review.LatestEventID, &review.ReviewNote)
	if errors.Is(err, sql.ErrNoRows) {
		return StripeReview{}, identity.ErrNotFound
	}
	if err != nil {
		return StripeReview{}, err
	}
	if err := tx.Commit(); err != nil {
		return StripeReview{}, err
	}
	return review, nil
}

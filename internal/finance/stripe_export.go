package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// stripeExportEventScope binds each event to the most specific review in the same account.
// Normalized or mismatched events require an exact, collection-backed attestation.
const stripeExportEventScope = ` FROM finance_stripe_events e
	LEFT JOIN finance_stripe_object_reviews r ON r.workspace_id=e.workspace_id AND r.stripe_account_id=e.stripe_account_id AND r.environment=e.environment AND r.object_type=e.object_type AND r.object_id=e.object_id
	LEFT JOIN finance_stripe_object_reviews n ON n.workspace_id=e.workspace_id AND n.stripe_account_id=e.stripe_account_id AND n.environment=e.environment AND n.object_type='event' AND n.object_id=e.event_id
	WHERE e.workspace_id=$1 AND COALESCE(n.id,r.id)=$2 AND e.object_type IS NOT NULL AND e.object_id IS NOT NULL AND e.object_id<>'' AND (
		(n.id IS NULL AND ((e.event_type='payment_intent.succeeded' AND e.object_type='payment_intent') OR (e.event_type IN ('refund.created','refund.updated','refund.failed') AND e.object_type='refund') OR (e.event_type IN ('charge.dispute.created','charge.dispute.closed') AND e.object_type='dispute')))
		OR EXISTS (SELECT 1 FROM finance_stripe_review_attestations a
			JOIN finance_stripe_object_reviews ar ON ar.workspace_id=a.workspace_id AND ar.id=a.review_id AND (ar.payment_intent_id IS NULL OR ar.payment_intent_id=a.payment_intent_id) AND (ar.object_type<>'payment_intent' OR ar.object_id=a.payment_intent_id)
			JOIN finance_provider_collections c ON c.workspace_id=a.workspace_id AND c.id=a.collection_id AND c.provider='stripe' AND c.provider_account=a.stripe_account_id AND c.provider_environment=a.environment AND c.provider_object_type='payment_intent' AND c.provider_reference=a.payment_intent_id
			WHERE a.workspace_id=e.workspace_id AND a.review_id=COALESCE(n.id,r.id) AND a.stripe_account_id=e.stripe_account_id AND a.environment=e.environment AND a.event_id=e.event_id AND a.object_type=e.object_type AND a.object_id=e.object_id))`

// ExportSection exports only non-secret event evidence and review records.
func (s *StripeService) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if err := s.finance.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); errors.Is(err, identity.ErrForbidden) {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	if err := s.finance.authorize(ctx, tx, actor, workspace, "members:read"); err != nil {
		return nil, 0, err
	}
	if err := s.finance.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return nil, 0, err
	}
	events, reviews, history, attestations := []map[string]any{}, []map[string]any{}, []map[string]any{}, []map[string]any{}
	count := 0
	var reviewCursor int64
	for {
		var reviewID int64
		var account, environment, objectType, objectID, providerStatus, reconciliationStatus, original, latest, note, created, updated string
		var currency, paymentIntent, charge, reviewedAt sql.NullString
		var amount, reviewedBy sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT id, stripe_account_id, environment, object_type, object_id, amount_minor, currency, payment_intent_id, charge_id, provider_status, reconciliation_status, original_event_id, latest_event_id, reviewed_by, reviewed_at, review_note, created_at, updated_at FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND id>$2 ORDER BY id LIMIT 1`, workspace, reviewCursor).Scan(&reviewID, &account, &environment, &objectType, &objectID, &amount, &currency, &paymentIntent, &charge, &providerStatus, &reconciliationStatus, &original, &latest, &reviewedBy, &reviewedAt, &note, &created, &updated)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		reviewCursor = reviewID
		err = s.reviewRelatedAccess(ctx, tx, actor, workspace, reviewID)
		if errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden) || errors.Is(err, errStripeUnresolved) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		var originalExists, latestExists bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1`+stripeExportEventScope+` AND e.event_id=$3), EXISTS (SELECT 1`+stripeExportEventScope+` AND e.event_id=$4)`, workspace, reviewID, original, latest).Scan(&originalExists, &latestExists)
		if err != nil {
			return nil, 0, err
		}
		if !originalExists || !latestExists {
			continue
		}
		var reviewer any
		if reviewedBy.Valid {
			reviewer = identity.UserID(reviewedBy.Int64)
		}
		reviews = append(reviews, map[string]any{"accountId": account, "environment": environment, "objectType": objectType, "objectId": objectID, "amountMinor": nullableStripeInt(amount), "currency": currency.String, "paymentIntentId": paymentIntent.String, "chargeId": charge.String, "providerStatus": providerStatus, "reconciliationStatus": reconciliationStatus, "originalEventId": original, "latestEventId": latest, "reviewedBy": reviewer, "reviewedAt": reviewedAt.String, "reviewNote": note, "createdAt": created, "updatedAt": updated})
		count++
		if count >= limit {
			return nil, limit, nil
		}
		var eventCursor int64
		for {
			var id int64
			var eventID, eventType, eventObjectType, eventObjectID, eventCreated, receivedAt string
			var receivedAmount sql.NullInt64
			var receivedCurrency, receivedStatus sql.NullString
			err = tx.QueryRowContext(ctx, `SELECT e.id,e.event_id,e.event_type,e.object_type,e.object_id,e.event_created,e.received_at,e.received_amount_minor,e.received_currency,e.received_status`+stripeExportEventScope+` AND e.id>$3 ORDER BY e.id LIMIT 1`, workspace, reviewID, eventCursor).Scan(&id, &eventID, &eventType, &eventObjectType, &eventObjectID, &eventCreated, &receivedAt, &receivedAmount, &receivedCurrency, &receivedStatus)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return nil, 0, err
			}
			eventCursor = id
			events = append(events, map[string]any{"accountId": account, "environment": environment, "eventId": eventID, "eventType": eventType, "objectType": eventObjectType, "objectId": eventObjectID, "created": eventCreated, "receivedAt": receivedAt, "receivedAmountMinor": nullableStripeInt(receivedAmount), "receivedCurrency": receivedCurrency.String, "receivedStatus": receivedStatus.String})
			count++
			if count >= limit {
				return nil, limit, nil
			}
		}
		var historyCursor int64
		for {
			var id, historyReviewer int64
			var status, historyNote, historyTime string
			err = tx.QueryRowContext(ctx, `SELECT id,reconciliation_status,note,reviewed_by,reviewed_at FROM finance_stripe_review_history WHERE workspace_id=$1 AND review_id=$2 AND id>$3 ORDER BY id LIMIT 1`, workspace, reviewID, historyCursor).Scan(&id, &status, &historyNote, &historyReviewer, &historyTime)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return nil, 0, err
			}
			historyCursor = id
			history = append(history, map[string]any{"id": id, "accountId": account, "environment": environment, "objectType": objectType, "objectId": objectID, "reconciliationStatus": status, "note": historyNote, "reviewedBy": identity.UserID(historyReviewer), "reviewedAt": historyTime})
			count++
			if count >= limit {
				return nil, limit, nil
			}
		}
		var attestationCursor int64
		for {
			var id, collectionID, attestedBy int64
			var attestedObjectType, attestedObjectID, eventID, attestedPI, reference, reason, attestedAt string
			err = tx.QueryRowContext(ctx, `SELECT a.id,a.object_type,a.object_id,a.event_id,a.payment_intent_id,a.collection_id,a.evidence_reference,a.reason,a.reviewed_by,a.reviewed_at
				FROM finance_stripe_review_attestations a
				JOIN finance_stripe_events e ON e.workspace_id=a.workspace_id AND e.stripe_account_id=a.stripe_account_id AND e.environment=a.environment AND e.event_id=a.event_id AND e.object_type=a.object_type AND e.object_id=a.object_id
				JOIN finance_stripe_object_reviews r ON r.workspace_id=a.workspace_id AND r.id=a.review_id AND r.stripe_account_id=a.stripe_account_id AND r.environment=a.environment AND ((r.object_type=e.object_type AND r.object_id=e.object_id) OR (r.object_type='event' AND r.object_id=e.event_id)) AND (r.payment_intent_id IS NULL OR r.payment_intent_id=a.payment_intent_id) AND (r.object_type<>'payment_intent' OR r.object_id=a.payment_intent_id)
				JOIN finance_provider_collections c ON c.workspace_id=a.workspace_id AND c.id=a.collection_id AND c.provider='stripe' AND c.provider_account=a.stripe_account_id AND c.provider_environment=a.environment AND c.provider_object_type='payment_intent' AND c.provider_reference=a.payment_intent_id
				WHERE a.workspace_id=$1 AND a.review_id=$2 AND a.id>$3 ORDER BY a.id LIMIT 1`, workspace, reviewID, attestationCursor).Scan(&id, &attestedObjectType, &attestedObjectID, &eventID, &attestedPI, &collectionID, &reference, &reason, &attestedBy, &attestedAt)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return nil, 0, err
			}
			attestationCursor = id
			var eventExists bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1`+stripeExportEventScope+` AND e.event_id=$3)`, workspace, reviewID, eventID).Scan(&eventExists); err != nil {
				return nil, 0, err
			}
			if !eventExists {
				continue
			}
			attestations = append(attestations, map[string]any{"id": id, "accountId": account, "environment": environment, "objectType": attestedObjectType, "objectId": attestedObjectID, "eventId": eventID, "paymentIntentId": attestedPI, "collectionId": collectionID, "evidenceReference": reference, "reason": reason, "reviewedBy": identity.UserID(attestedBy), "reviewedAt": attestedAt})
			count++
			if count >= limit {
				return nil, limit, nil
			}
		}
	}
	unresolved, err := s.unresolvedReviewsInTx(ctx, tx, actor, workspace)
	if err != nil {
		return nil, 0, err
	}
	section := map[string]any{"stripeEvents": events, "stripeReviews": reviews, "stripeReviewHistory": history, "stripeReviewAttestations": attestations}
	if unresolved {
		section["stripeUnresolvedRecords"] = true
	}
	return section, count, nil
}

func nullableStripeInt(value sql.NullInt64) any {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

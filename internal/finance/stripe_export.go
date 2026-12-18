package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type stripeExportEvent struct {
	AccountID   string         `json:"accountId"`
	Environment string         `json:"environment"`
	EventID     string         `json:"eventId"`
	EventType   string         `json:"eventType"`
	ObjectType  sql.NullString `json:"-"`
	ObjectID    sql.NullString `json:"-"`
	Created     string         `json:"created"`
	ReceivedAt  string         `json:"receivedAt"`
}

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
	rows, err := tx.QueryContext(ctx, `SELECT stripe_account_id, environment, event_id, event_type, object_type, object_id, event_created, received_at FROM finance_stripe_events WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	events := []map[string]any{}
	for rows.Next() {
		var e stripeExportEvent
		if err := rows.Scan(&e.AccountID, &e.Environment, &e.EventID, &e.EventType, &e.ObjectType, &e.ObjectID, &e.Created, &e.ReceivedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		events = append(events, map[string]any{"accountId": e.AccountID, "environment": e.Environment, "eventId": e.EventID, "eventType": e.EventType, "objectType": e.ObjectType.String, "objectId": e.ObjectID.String, "created": e.Created, "receivedAt": e.ReceivedAt})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(events) >= limit {
		return nil, len(events), nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT stripe_account_id, environment, object_type, object_id, amount_minor, currency, payment_intent_id, charge_id, provider_status, reconciliation_status, original_event_id, latest_event_id, reviewed_by, reviewed_at, review_note, created_at, updated_at FROM finance_stripe_object_reviews WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit-len(events))
	if err != nil {
		return nil, 0, err
	}
	reviews := []map[string]any{}
	for rows.Next() {
		var account, environment, objectType, objectID, providerStatus, reconciliationStatus, original, latest, note, created, updated string
		var currency, paymentIntent, charge, reviewedAt sql.NullString
		var amount, reviewedBy sql.NullInt64
		if err := rows.Scan(&account, &environment, &objectType, &objectID, &amount, &currency, &paymentIntent, &charge, &providerStatus, &reconciliationStatus, &original, &latest, &reviewedBy, &reviewedAt, &note, &created, &updated); err != nil {
			rows.Close()
			return nil, 0, err
		}
		var reviewer any
		if reviewedBy.Valid {
			reviewer = identity.UserID(reviewedBy.Int64)
		}
		reviews = append(reviews, map[string]any{"accountId": account, "environment": environment, "objectType": objectType, "objectId": objectID, "amountMinor": nullableStripeInt(amount), "currency": currency.String, "paymentIntentId": paymentIntent.String, "chargeId": charge.String, "providerStatus": providerStatus, "reconciliationStatus": reconciliationStatus, "originalEventId": original, "latestEventId": latest, "reviewedBy": reviewer, "reviewedAt": reviewedAt.String, "reviewNote": note, "createdAt": created, "updatedAt": updated})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count := len(events) + len(reviews)
	if count >= limit {
		return nil, count, nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT h.id, r.stripe_account_id, r.environment, r.object_type, r.object_id, h.reconciliation_status, h.note, h.reviewed_by, h.reviewed_at FROM finance_stripe_review_history h JOIN finance_stripe_object_reviews r ON r.workspace_id = h.workspace_id AND r.id = h.review_id WHERE h.workspace_id = $1 ORDER BY h.id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	history := []map[string]any{}
	for rows.Next() {
		var historyID, reviewedBy int64
		var account, environment, objectType, objectID, status, note, reviewedAt string
		if err := rows.Scan(&historyID, &account, &environment, &objectType, &objectID, &status, &note, &reviewedBy, &reviewedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		history = append(history, map[string]any{"id": historyID, "accountId": account, "environment": environment, "objectType": objectType, "objectId": objectID, "reconciliationStatus": status, "note": note, "reviewedBy": identity.UserID(reviewedBy), "reviewedAt": reviewedAt})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(history)
	if count >= limit {
		return nil, count, nil
	}
	return map[string]any{"stripeEvents": events, "stripeReviews": reviews, "stripeReviewHistory": history}, count, nil
}

func nullableStripeInt(value sql.NullInt64) any {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

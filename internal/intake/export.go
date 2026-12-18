package intake

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type exportedOfferingRequest struct {
	EngagementID string  `json:"engagementId"`
	ClientID     string  `json:"clientId"`
	EntryID      string  `json:"entryId"`
	PriceID      string  `json:"priceId"`
	Name         string  `json:"name"`
	Mode         string  `json:"mode"`
	Amount       *string `json:"amount"`
	Currency     string  `json:"currency"`
	Variant      string  `json:"variant"`
	Eligibility  string  `json:"eligibility"`
	RecordedAt   string  `json:"recordedAt"`
}

func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	for _, permission := range []identity.Permission{"clients:read", "engagements:read", "catalog_entries:read", "prices:read", "currencies:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return nil, 0, identity.ErrForbidden
		}
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT engagement_id, client_id, entry_id, price_id, offering_name, price_mode, price_amount, price_currency, price_variant, price_eligibility, recorded_at FROM intake_offering_requests WHERE workspace_id = ? ORDER BY engagement_id LIMIT ?`), workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	values := []exportedOfferingRequest{}
	for rows.Next() {
		var value exportedOfferingRequest
		var engagement, client, entry, price int64
		if err := rows.Scan(&engagement, &client, &entry, &price, &value.Name, &value.Mode, &value.Amount, &value.Currency, &value.Variant, &value.Eligibility, &value.RecordedAt); err != nil {
			return nil, 0, err
		}
		value.EngagementID = id.EncodeKey(id.TypeEngagement, engagement)
		value.ClientID = id.EncodeKey(id.TypeClient, client)
		value.EntryID = id.EncodeKey(id.TypeCatalogEntry, entry)
		value.PriceID = id.EncodeKey(id.TypeCatalogPrice, price)
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count := len(values)
	if count >= limit {
		return nil, count, nil
	}
	rows, err = tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT entry_id, price_id FROM intake_offerings WHERE workspace_id = ? ORDER BY entry_id, price_id LIMIT ?`), workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	published := []map[string]string{}
	for rows.Next() {
		var entry, price int64
		if err := rows.Scan(&entry, &price); err != nil {
			return nil, 0, err
		}
		published = append(published, map[string]string{"entryId": id.EncodeKey(id.TypeCatalogEntry, entry), "priceId": id.EncodeKey(id.TypeCatalogPrice, price)})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"intakeOfferingRequests": values, "intakePublishedOfferings": published}, count + len(published), nil
}

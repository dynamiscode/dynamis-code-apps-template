package intake

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/currency"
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
	plans := make(map[identity.Permission]identity.ResourceAccessPlan)
	for _, permission := range []identity.Permission{"clients:read", "engagements:read", "catalog_entries:read", "prices:read", "currencies:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if errors.Is(err, identity.ErrForbidden) {
			plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, permission)
		}
		if errors.Is(err, identity.ErrForbidden) && actor.WorkspaceID == workspace {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		plans[permission] = plan
	}
	if limit <= 0 {
		return nil, 0, nil
	}
	catalogPrimary := plans["catalog_entries:read"].Allows(identity.ResourceAttributes{}) && plans["prices:read"].Allows(identity.ResourceAttributes{})
	catalogAccess := catalogPrimary && plans["currencies:read"].Allows(identity.ResourceAttributes{})
	result := map[string]any{}
	count := 0
	if plan, ok := plans["engagements:read"]; ok {
		var predicates []string
		var args []any
		for _, grant := range plan.Grants {
			var parts []string
			valid := true
			for _, condition := range grant {
				if condition != identity.RoleConditionAssignedToCurrentMember {
					valid = false
					break
				}
				parts = append(parts, "e.assignee_id = ?")
			}
			if !valid {
				continue
			}
			if len(parts) == 0 {
				predicates = []string{"1 = 1"}
				args = nil
				break
			}
			predicates = append(predicates, "("+strings.Join(parts, " AND ")+")")
			for range parts {
				args = append(args, plan.UserID)
			}
		}
		if len(predicates) > 0 {
			query := `SELECT r.engagement_id, r.client_id, r.entry_id, r.price_id, r.offering_name, r.price_mode, r.price_amount, r.price_currency, r.price_variant, r.price_eligibility, r.recorded_at, e.client_id, e.assignee_id FROM intake_offering_requests r LEFT JOIN engagements e ON e.id = r.engagement_id AND e.workspace_id = r.workspace_id WHERE r.workspace_id = ? AND (e.id IS NULL OR ` + strings.Join(predicates, " OR ") + `) ORDER BY r.engagement_id LIMIT ?`
			queryArgs := append([]any{workspace}, args...)
			queryArgs = append(queryArgs, limit)
			rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), queryArgs...)
			if err != nil {
				return nil, 0, err
			}
			values := []exportedOfferingRequest{}
			type refs struct {
				client, entry, price int64
				currency             string
			}
			references := []refs{}
			for rows.Next() {
				var value exportedOfferingRequest
				var engagement, client, entry, price int64
				var engagementClient, assignee sql.NullInt64
				if err := rows.Scan(&engagement, &client, &entry, &price, &value.Name, &value.Mode, &value.Amount, &value.Currency, &value.Variant, &value.Eligibility, &value.RecordedAt, &engagementClient, &assignee); err != nil {
					rows.Close()
					return nil, 0, err
				}
				if !engagementClient.Valid || engagementClient.Int64 != client || !plan.Allows(identity.ResourceAttributes{AssignedTo: identity.UserID(assignee.Int64)}) || !catalogAccess {
					rows.Close()
					return nil, 0, identity.ErrForbidden
				}
				value.EngagementID = id.EncodeKey(id.TypeEngagement, engagement)
				value.ClientID = id.EncodeKey(id.TypeClient, client)
				value.EntryID = id.EncodeKey(id.TypeCatalogEntry, entry)
				value.PriceID = id.EncodeKey(id.TypeCatalogPrice, price)
				values = append(values, value)
				references = append(references, refs{client, entry, price, value.Currency})
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, 0, err
			}
			if err := rows.Close(); err != nil {
				return nil, 0, err
			}
			for _, ref := range references {
				clientPlan, ok := plans["clients:read"]
				if !ok {
					return nil, 0, identity.ErrForbidden
				}
				var creator sql.NullInt64
				err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT created_by_user_id FROM clients WHERE workspace_id = ? AND id = ?`), workspace, ref.client).Scan(&creator)
				if errors.Is(err, sql.ErrNoRows) {
					return nil, 0, identity.ErrForbidden
				}
				if err != nil {
					return nil, 0, err
				}
				if !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
					return nil, 0, identity.ErrForbidden
				}
				if err := s.validateExportOffering(ctx, tx, workspace, ref.entry, ref.price, &ref.currency); err != nil {
					return nil, 0, err
				}
			}
			result["intakeOfferingRequests"] = values
			count = len(values)
		}
	}
	if count >= limit {
		return nil, count, nil
	}
	if catalogPrimary {
		rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT entry_id, price_id FROM intake_offerings WHERE workspace_id = ? ORDER BY entry_id, price_id LIMIT ?`), workspace, limit-count)
		if err != nil {
			return nil, 0, err
		}
		type offering struct{ entry, price int64 }
		var offerings []offering
		for rows.Next() {
			var item offering
			if err := rows.Scan(&item.entry, &item.price); err != nil {
				rows.Close()
				return nil, 0, err
			}
			if !catalogAccess {
				rows.Close()
				return nil, 0, identity.ErrForbidden
			}
			offerings = append(offerings, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		published := []map[string]string{}
		for _, item := range offerings {
			if err := s.validateExportOffering(ctx, tx, workspace, item.entry, item.price, nil); err != nil {
				return nil, 0, err
			}
			published = append(published, map[string]string{"entryId": id.EncodeKey(id.TypeCatalogEntry, item.entry), "priceId": id.EncodeKey(id.TypeCatalogPrice, item.price)})
		}
		result["intakePublishedOfferings"] = published
		count += len(published)
	}
	return result, count, nil
}

func (s *Service) validateExportOffering(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry, price int64, snapshotCurrency *string) error {
	var priceCurrency string
	err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT p.currency FROM catalog_entries e JOIN catalog_prices p ON p.entry_id = e.id WHERE e.workspace_id = ? AND e.id = ? AND p.id = ?`), workspace, entry, price).Scan(&priceCurrency)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrForbidden
	}
	if err != nil {
		return err
	}
	currencies, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return err
	}
	priceFound, snapshotFound := false, snapshotCurrency == nil
	for _, configured := range currencies {
		if configured.Code == priceCurrency {
			priceFound = true
		}
		if snapshotCurrency != nil && configured.Code == *snapshotCurrency {
			snapshotFound = true
		}
	}
	if !priceFound || !snapshotFound {
		return identity.ErrForbidden
	}
	return nil
}

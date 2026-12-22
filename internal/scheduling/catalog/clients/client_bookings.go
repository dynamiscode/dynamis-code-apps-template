package catalogclients

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type ClientBooking struct {
	bookingcatalog.Booking
	ResourceName string `json:"resourceName"`
}

type ClientBookingPage struct {
	Bookings []ClientBooking `json:"bookings"`
	HasNext  bool            `json:"hasNext"`
}

// ClientBookings returns bookings the actor can read: engagement bookings and
// group-session bookings holding a reservation for this client.
func (s *Service) ClientBookings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, client clients.ClientID, past bool, page, limit int, now time.Time) (ClientBookingPage, error) {
	result := ClientBookingPage{Bookings: []ClientBooking{}}
	if page < 1 || limit < 1 || limit > 100 || page > 100000 {
		return result, bookingcatalog.ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, permission); err != nil {
			return result, err
		}
	}
	for _, feature := range []string{"catalog", "clients"} {
		available, err := s.auth.FeatureAvailableReadTx(ctx, tx, workspace, feature)
		if err != nil {
			return result, err
		}
		if !available {
			return result, identity.ErrForbidden
		}
	}
	clientPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return result, err
	}
	engagementPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "engagements:read")
	if err != nil {
		return result, err
	}
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(created_by_user_id, 0) FROM clients WHERE workspace_id = $1 AND id = $2`, workspace, client).Scan(&creator)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator})) {
		return result, bookingcatalog.ErrNotFound
	}
	if err != nil {
		return result, err
	}
	_, catalogErr := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "catalog_entries:read")
	if catalogErr != nil && !errors.Is(catalogErr, identity.ErrForbidden) {
		return result, catalogErr
	}
	comparison, order := ">=", "ASC"
	if past {
		comparison, order = "<", "DESC"
	}
	query := `SELECT b.id, b.resource_id, b.entry_id, ce.name, b.starts_at, b.ends_at, b.status, r.name, w.time_zone,
		CASE WHEN e.id IS NULL THEN 0 ELSE 1 END, COALESCE(e.assignee_id, 0)
		FROM scheduling_bookings b LEFT JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id
		JOIN scheduling_resources r ON r.id = b.resource_id AND r.workspace_id = b.workspace_id
		JOIN catalog_entries ce ON ce.id = b.entry_id AND ce.workspace_id = b.workspace_id
		JOIN workspaces w ON w.id = b.workspace_id
		WHERE b.workspace_id = $1 AND b.starts_at ` + comparison + ` $3
		AND (e.client_id = $2 OR EXISTS (SELECT 1 FROM scheduling_group_reservations gr WHERE gr.workspace_id = b.workspace_id AND gr.booking_id = b.id AND gr.client_id = $2))`
	if !past {
		query += ` AND (b.status = 'booked' OR b.status = 'group')`
	}
	query += ` ORDER BY b.starts_at ` + order + `, b.id ` + order
	rows, err := tx.QueryContext(ctx, query, workspace, client, now.UTC().Format(bookingTimeLayout))
	if err != nil {
		return result, err
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var item ClientBooking
		var start, end, zone string
		var linkedEngagement int
		var assignee identity.UserID
		if err := rows.Scan(&item.ID, &item.ResourceID, &item.EntryID, &item.EntryName, &start, &end, &item.Status, &item.ResourceName, &zone, &linkedEngagement, &assignee); err != nil {
			return result, err
		}
		if linkedEngagement == 1 && !engagementPlan.Allows(identity.ResourceAttributes{AssignedTo: assignee}) {
			continue
		}
		seen++
		if seen <= (page-1)*limit {
			continue
		}
		if len(result.Bookings) == limit {
			result.HasNext = true
			break
		}
		location, err := time.LoadLocation(zone)
		if err != nil {
			return result, err
		}
		item.Start, err = time.Parse(bookingTimeLayout, start)
		if err != nil {
			return result, err
		}
		item.End, err = time.Parse(bookingTimeLayout, end)
		if err != nil {
			return result, err
		}
		item.Start, item.End = item.Start.In(location), item.End.In(location)
		if catalogErr != nil {
			item.EntryID, item.EntryName = 0, ""
		}
		result.Bookings = append(result.Bookings, item)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if err := rows.Close(); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

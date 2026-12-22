package catalogclients

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

// QueueBookings returns upcoming bookings today without exposing inaccessible links.
func (s *Service) QueueBookings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, now time.Time) ([]engagement.QueueItem, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil {
			return nil, err
		}
		if !plan.Allows(identity.ResourceAttributes{}) {
			return nil, identity.ErrForbidden
		}
	}
	for _, feature := range []string{"catalog", "clients"} {
		available, err := s.auth.FeatureAvailableReadTx(ctx, tx, workspace, feature)
		if err != nil {
			return nil, err
		}
		if !available {
			return nil, identity.ErrForbidden
		}
	}
	engagementPlan, engagementErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "engagements:read")
	if engagementErr != nil && !errors.Is(engagementErr, identity.ErrForbidden) {
		return nil, engagementErr
	}
	clientPlan, clientErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if clientErr != nil && !errors.Is(clientErr, identity.ErrForbidden) {
		return nil, clientErr
	}
	catalogPlan, catalogErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "catalog_entries:read")
	if catalogErr != nil && !errors.Is(catalogErr, identity.ErrForbidden) {
		return nil, catalogErr
	}
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return nil, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return nil, err
	}
	local := now.In(location)
	tomorrow := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, location)
	rows, err := tx.QueryContext(ctx, `SELECT b.id, ce.name, b.engagement_id, e.id, c.id, COALESCE(e.assignee_id, 0), COALESCE(c.created_by_user_id, 0)
		FROM scheduling_bookings b JOIN catalog_entries ce ON ce.workspace_id = b.workspace_id AND ce.id = b.entry_id
		JOIN scheduling_resources r ON r.workspace_id = b.workspace_id AND r.id = b.resource_id
		LEFT JOIN engagements e ON e.workspace_id = b.workspace_id AND e.id = b.engagement_id
		LEFT JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id
		WHERE b.workspace_id = $1 AND b.status = 'booked' AND b.starts_at >= $2 AND b.starts_at < $3
		ORDER BY b.starts_at, b.id`, workspace, now.UTC().Format(bookingTimeLayout), tomorrow.UTC().Format(bookingTimeLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []engagement.QueueItem{}
	for rows.Next() {
		var id bookingcatalog.BookingID
		var title string
		var link, foundEngagement, foundClient sql.NullInt64
		var assigned, creator identity.UserID
		if err := rows.Scan(&id, &title, &link, &foundEngagement, &foundClient, &assigned, &creator); err != nil {
			return nil, err
		}
		if link.Valid && (!foundEngagement.Valid || !foundClient.Valid || engagementErr != nil || clientErr != nil || !engagementPlan.Allows(identity.ResourceAttributes{AssignedTo: assigned}) || !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator})) {
			continue
		}
		if catalogErr != nil || !catalogPlan.Allows(identity.ResourceAttributes{}) {
			title = "Booking"
		}
		result = append(result, engagement.QueueItem{ID: id.String(), Title: title})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

package catalogclients

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type Booking struct {
	bookingcatalog.Booking
	EngagementID *engagement.ID `json:"engagementId"`
}

type EngagementOption struct {
	ID       engagement.ID
	ClientID clients.ClientID
	Label    string
}

func (s *Service) BookWithEngagement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource bookingcatalog.ResourceID, entry catalog.EntryID, start time.Time, link *engagement.ID) (Booking, error) {
	var id int64
	if link != nil {
		id = int64(*link)
	}
	booking, err := s.Service.BookLinked(ctx, actor, workspace, resource, entry, start, id, s.validateEngagement)
	if err != nil {
		return Booking{}, err
	}
	return Booking{Booking: booking, EngagementID: link}, nil
}

func (s *Service) Schedule(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource bookingcatalog.ResourceID) ([]Booking, string, error) {
	bookings, zone, err := s.Service.Schedule(ctx, actor, workspace, resource)
	if err != nil {
		return nil, "", err
	}
	plan, planErr := s.auth.PlanResourceAccess(ctx, actor, workspace, "engagements:read")
	if planErr != nil {
		return wrapBookings(bookings, nil), zone, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.engagement_id, COALESCE(e.assignee_id, 0) FROM scheduling_bookings b LEFT JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id WHERE b.workspace_id = $1 AND b.resource_id = $2`, workspace, resource)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	links := make(map[bookingcatalog.BookingID]*engagement.ID, len(bookings))
	for rows.Next() {
		var id bookingcatalog.BookingID
		var raw sql.NullInt64
		var assigned identity.UserID
		if err := rows.Scan(&id, &raw, &assigned); err != nil {
			return nil, "", err
		}
		if raw.Valid && plan.Allows(identity.ResourceAttributes{AssignedTo: assigned}) {
			value := engagement.ID(raw.Int64)
			links[id] = &value
		}
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	return wrapBookings(bookings, links), zone, nil
}

func wrapBookings(bookings []bookingcatalog.Booking, links map[bookingcatalog.BookingID]*engagement.ID) []Booking {
	result := make([]Booking, len(bookings))
	for i, booking := range bookings {
		result[i] = Booking{Booking: booking, EngagementID: links[booking.ID]}
	}
	return result
}

func (s *Service) NextBooking(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, now time.Time) (*bookingcatalog.NextBooking, error) {
	booking, err := s.Service.NextBooking(ctx, actor, workspace, now)
	if err != nil || booking == nil {
		return booking, err
	}
	engagementPlan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "engagements:read")
	if err != nil {
		return booking, nil
	}
	clientPlan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "clients:read")
	if err != nil {
		return booking, nil
	}
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "engagement_stages:read"); err != nil {
		return booking, nil
	}
	var id engagement.ID
	var client, stage string
	var assigned, creator identity.UserID
	err = s.db.QueryRowContext(ctx, `SELECT e.id, c.display_name, st.name, COALESCE(e.assignee_id, 0), COALESCE(c.created_by_user_id, 0)
		FROM scheduling_bookings b
		JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id
		JOIN clients c ON c.id = e.client_id AND c.workspace_id = e.workspace_id
		JOIN engagement_stages st ON st.id = e.stage_id AND st.workspace_id = e.workspace_id
		WHERE b.workspace_id = $1 AND b.id = $2`, workspace, booking.ID).Scan(&id, &client, &stage, &assigned, &creator)
	if errors.Is(err, sql.ErrNoRows) {
		return booking, nil
	}
	if err != nil {
		return nil, err
	}
	if engagementPlan.Allows(identity.ResourceAttributes{AssignedTo: assigned}) && clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
		booking.EngagementLabel = client + " — " + stage + " (" + id.String() + ")"
	}
	return booking, nil
}

func (s *Service) EngagementOptions(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]EngagementOption, error) {
	engagementPlan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "engagements:read")
	if err != nil {
		return nil, err
	}
	clientPlan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "clients:read")
	if err != nil {
		return nil, err
	}
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "engagement_stages:read"); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, c.id, c.display_name, e.name, st.name, COALESCE(e.assignee_id, 0), COALESCE(c.created_by_user_id, 0) FROM engagements e JOIN clients c ON c.id = e.client_id AND c.workspace_id = e.workspace_id JOIN engagement_stages st ON st.id = e.stage_id AND st.workspace_id = e.workspace_id WHERE e.workspace_id = $1 ORDER BY c.display_name, e.id`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var options []EngagementOption
	for rows.Next() {
		var option EngagementOption
		var client, name, stage string
		var assigned, creator identity.UserID
		if err := rows.Scan(&option.ID, &option.ClientID, &client, &name, &stage, &assigned, &creator); err != nil {
			return nil, err
		}
		if !engagementPlan.Allows(identity.ResourceAttributes{AssignedTo: assigned}) || !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			continue
		}
		option.Label = client + " — " + name + " — " + stage + " (" + option.ID.String() + ")"
		options = append(options, option)
	}
	return options, rows.Err()
}

func (s *Service) SetEngagement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking bookingcatalog.BookingID, link *engagement.ID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.requireFeatureInTx(ctx, tx, workspace, "catalog"); err != nil {
		return err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "bookings:update"); err != nil {
		return err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "engagements:read")
	if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{}) {
		return identity.ErrForbidden
	}
	var id *int64
	if link != nil {
		value := int64(*link)
		id = &value
		if err := s.validateEngagement(ctx, tx, actor, workspace, value); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_bookings SET engagement_id = $1 WHERE workspace_id = $2 AND id = $3 AND status <> 'group'`, id, workspace, booking)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return bookingcatalog.ErrNotFound
	}
	if err := refreshReminder(ctx, tx, workspace, booking, false); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) validateEngagement(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, link int64) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "engagements:read")
	if err != nil {
		return err
	}
	var assigned identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(assignee_id, 0) FROM engagements WHERE workspace_id = $1 AND id = $2`, workspace, link).Scan(&assigned)
	if errors.Is(err, sql.ErrNoRows) {
		return bookingcatalog.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{AssignedTo: assigned}) {
		return bookingcatalog.ErrNotFound
	}
	return nil
}

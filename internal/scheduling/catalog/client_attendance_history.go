package catalog

import (
	"context"
	"database/sql"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type ClientAttendanceHistoryItem struct {
	ReservationID string                 `json:"reservationId"`
	BookingID     string                 `json:"bookingId"`
	StartsAt      string                 `json:"startsAt"`
	TimeZone      string                 `json:"timeZone"`
	Attendance    string                 `json:"attendance"`
	Events        []GroupAttendanceEvent `json:"events"`
}

// ClientAttendanceHistory reads the authoritative attendance events for one visible client.
func (s *Service) ClientAttendanceHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID) ([]ClientAttendanceHistoryItem, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.requireGroupFeaturesTx(ctx, tx, workspace); err != nil {
		return nil, err
	}
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, permission); err != nil {
			return nil, err
		}
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return nil, err
	}
	attrs, found, err := clientAccessTx(ctx, tx, workspace, clientID)
	if err != nil {
		return nil, err
	}
	if !found || !plan.Allows(attrs) {
		return nil, ErrNotFound
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.booking_id, b.starts_at, w.time_zone, r.attendance, e.id, e.status, e.reason, e.actor_user_id, e.created_at FROM scheduling_group_reservations r JOIN scheduling_bookings b ON b.id = r.booking_id AND b.workspace_id = r.workspace_id JOIN workspaces w ON w.id = r.workspace_id JOIN scheduling_attendance_events e ON e.reservation_id = r.id AND e.workspace_id = r.workspace_id WHERE r.workspace_id = $1 AND r.client_id = $2 ORDER BY b.starts_at DESC, r.id DESC, e.id`, workspace, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ClientAttendanceHistoryItem{}
	for rows.Next() {
		var reservationID, bookingID, eventID int64
		var start, zone, attendance string
		var event GroupAttendanceEvent
		var eventActor sql.NullInt64
		if err := rows.Scan(&reservationID, &bookingID, &start, &zone, &attendance, &eventID, &event.Status, &event.Reason, &eventActor, &event.CreatedAt); err != nil {
			return nil, err
		}
		id := strconv.FormatInt(reservationID, 10)
		if len(items) == 0 || items[len(items)-1].ReservationID != id {
			items = append(items, ClientAttendanceHistoryItem{ReservationID: id, BookingID: BookingID(bookingID).String(), StartsAt: start, TimeZone: zone, Attendance: attendance, Events: []GroupAttendanceEvent{}})
		}
		event.ID = strconv.FormatInt(eventID, 10)
		if eventActor.Valid {
			user := identity.UserID(eventActor.Int64)
			event.ActorUserID = &user
		}
		items[len(items)-1].Events = append(items[len(items)-1].Events, event)
	}
	return items, rows.Err()
}

package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type GroupAttendanceEvent struct {
	ID          string           `json:"id"`
	Status      string           `json:"status"`
	Reason      string           `json:"reason"`
	ActorUserID *identity.UserID `json:"actorUserId,omitempty"`
	CreatedAt   string           `json:"createdAt"`
}

type GroupReservation struct {
	ID               string                 `json:"id"`
	ClientID         clients.ClientID       `json:"clientId"`
	ClientName       string                 `json:"clientName"`
	Status           string                 `json:"status"`
	CourtesyState    string                 `json:"courtesyState"`
	Attendance       string                 `json:"attendance"`
	AttendanceEvents []GroupAttendanceEvent `json:"attendanceEvents"`
}

func (s *Service) GroupRoster(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID) ([]GroupReservation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, feature := range []string{"catalog", "clients"} {
		if err := s.requireFeatureInTx(ctx, tx, workspace, feature); err != nil {
			return nil, err
		}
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
	var found int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM scheduling_group_sessions WHERE workspace_id = $1 AND booking_id = $2`, workspace, booking).Scan(&found); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	events, err := s.attendanceEventsForBookingTx(ctx, tx, workspace, booking)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.client_id, c.display_name, r.status, r.courtesy_state, r.attendance, COALESCE(c.created_by_user_id, 0) FROM scheduling_group_reservations r JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 AND r.booking_id = $2 ORDER BY r.id`, workspace, booking)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roster := []GroupReservation{}
	for rows.Next() {
		var reservation GroupReservation
		var id GroupReservationID
		var creator identity.UserID
		if err := rows.Scan(&id, &reservation.ClientID, &reservation.ClientName, &reservation.Status, &reservation.CourtesyState, &reservation.Attendance, &creator); err != nil {
			return nil, err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			continue
		}
		reservation.ID = id.String()
		reservation.AttendanceEvents = events[id]
		if reservation.AttendanceEvents == nil {
			reservation.AttendanceEvents = []GroupAttendanceEvent{}
		}
		roster = append(roster, reservation)
	}
	return roster, rows.Err()
}

func (s *Service) attendanceEventsForBookingTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID) (map[GroupReservationID][]GroupAttendanceEvent, error) {
	rows, err := tx.QueryContext(ctx, `SELECT e.id, e.reservation_id, e.status, e.reason, e.actor_user_id, e.created_at FROM scheduling_attendance_events e JOIN scheduling_group_reservations r ON r.id = e.reservation_id AND r.workspace_id = e.workspace_id WHERE e.workspace_id = $1 AND r.booking_id = $2 ORDER BY e.id`, workspace, booking)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := map[GroupReservationID][]GroupAttendanceEvent{}
	for rows.Next() {
		var id, reservationID int64
		var event GroupAttendanceEvent
		var actor sql.NullInt64
		if err := rows.Scan(&id, &reservationID, &event.Status, &event.Reason, &actor, &event.CreatedAt); err != nil {
			return nil, err
		}
		event.ID = strconv.FormatInt(id, 10)
		if actor.Valid {
			user := identity.UserID(actor.Int64)
			event.ActorUserID = &user
		}
		events[GroupReservationID(reservationID)] = append(events[GroupReservationID(reservationID)], event)
	}
	return events, rows.Err()
}

package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type GroupExportSource struct{ Service *Service }

type exportGroupSession struct {
	BookingID BookingID `json:"bookingId"`
	Capacity  int       `json:"capacity"`
}
type exportGroupReservation struct {
	ID            string           `json:"id"`
	BookingID     BookingID        `json:"bookingId"`
	ClientID      clients.ClientID `json:"clientId"`
	Status        string           `json:"status"`
	CourtesyState string           `json:"courtesyState"`
	Attendance    string           `json:"attendance"`
}

type exportGroupAttendanceEvent struct {
	ID            string           `json:"id"`
	ReservationID string           `json:"reservationId"`
	BookingID     BookingID        `json:"bookingId"`
	ClientID      clients.ClientID `json:"clientId"`
	Status        string           `json:"status"`
	Reason        string           `json:"reason"`
	ActorUserID   *identity.UserID `json:"actorUserId,omitempty"`
	CreatedAt     string           `json:"createdAt"`
}

type exportGroupReservationMove struct {
	ID            string           `json:"id"`
	ReservationID string           `json:"reservationId"`
	FromBookingID BookingID        `json:"fromBookingId"`
	ToBookingID   BookingID        `json:"toBookingId"`
	ActorUserID   *identity.UserID `json:"actorUserId,omitempty"`
	CreatedAt     string           `json:"createdAt"`
}

type exportGroupSessionMove struct {
	ID              string           `json:"id"`
	BookingID       BookingID        `json:"bookingId"`
	OldResourceID   ResourceID       `json:"oldResourceId"`
	NewResourceID   ResourceID       `json:"newResourceId"`
	OldStart        string           `json:"oldStart"`
	OldEnd          string           `json:"oldEnd"`
	NewStart        string           `json:"newStart"`
	NewEnd          string           `json:"newEnd"`
	ExpectedVersion int64            `json:"expectedVersion"`
	RequestKey      string           `json:"requestKey"`
	ActorUserID     *identity.UserID `json:"actorUserId,omitempty"`
	CreatedAt       string           `json:"createdAt"`
}

func (e GroupExportSource) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read", "catalog_entries:read"} {
		plan, err := e.Service.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if errors.Is(err, identity.ErrForbidden) {
			plan, err = e.Service.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, permission)
		}
		if errors.Is(err, identity.ErrForbidden) {
			return nil, 0, nil
		}
		if err != nil {
			return nil, 0, err
		}
		if !plan.Allows(identity.ResourceAttributes{}) {
			return nil, 0, identity.ErrForbidden
		}
	}
	clientPlan, err := e.Service.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if errors.Is(err, identity.ErrForbidden) {
		clientPlan, err = e.Service.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, "clients:read")
	}
	if errors.Is(err, identity.ErrForbidden) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	memberPlan, memberErr := e.Service.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "members:read")
	readMembers := memberErr == nil && memberPlan.Allows(identity.ResourceAttributes{})
	sessions := []exportGroupSession{}
	rows, err := tx.QueryContext(ctx, `SELECT g.booking_id, g.capacity, b.id FROM scheduling_group_sessions g LEFT JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE g.workspace_id = $1 ORDER BY g.booking_id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var item exportGroupSession
		var booking sql.NullInt64
		if err := rows.Scan(&item.BookingID, &item.Capacity, &booking); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if !booking.Valid {
			rows.Close()
			return nil, 0, identity.ErrForbidden
		}
		sessions = append(sessions, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	rows.Close()
	reservations := []exportGroupReservation{}
	rows, err = tx.QueryContext(ctx, `SELECT r.id, r.booking_id, r.client_id, r.status, r.courtesy_state, r.attendance, g.booking_id, c.id, COALESCE(c.created_by_user_id, 0) FROM scheduling_group_reservations r LEFT JOIN scheduling_group_sessions g ON g.booking_id = r.booking_id AND g.workspace_id = r.workspace_id LEFT JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 ORDER BY r.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item exportGroupReservation
		var id int64
		var session, client sql.NullInt64
		var creator identity.UserID
		if err := rows.Scan(&id, &item.BookingID, &item.ClientID, &item.Status, &item.CourtesyState, &item.Attendance, &session, &client, &creator); err != nil {
			return nil, 0, err
		}
		if !session.Valid || !client.Valid || !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			return nil, 0, identity.ErrForbidden
		}
		item.ID = strconv.FormatInt(id, 10)
		reservations = append(reservations, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	events := []exportGroupAttendanceEvent{}
	rows, err = tx.QueryContext(ctx, `SELECT e.id, e.reservation_id, r.booking_id, r.client_id, e.status, e.reason, e.actor_user_id, e.created_at, COALESCE(c.created_by_user_id, 0) FROM scheduling_attendance_events e JOIN scheduling_group_reservations r ON r.id = e.reservation_id AND r.workspace_id = e.workspace_id JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE e.workspace_id = $1 ORDER BY e.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item exportGroupAttendanceEvent
		var eventID, reservationID int64
		var actorRow sql.NullInt64
		var creator identity.UserID
		if err := rows.Scan(&eventID, &reservationID, &item.BookingID, &item.ClientID, &item.Status, &item.Reason, &actorRow, &item.CreatedAt, &creator); err != nil {
			return nil, 0, err
		}
		if !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			return nil, 0, identity.ErrForbidden
		}
		item.ID = strconv.FormatInt(eventID, 10)
		item.ReservationID = GroupReservationID(reservationID).String()
		if actorRow.Valid && (readMembers || identity.UserID(actorRow.Int64) == actor.UserID) {
			user := identity.UserID(actorRow.Int64)
			item.ActorUserID = &user
		}
		events = append(events, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	moves := []exportGroupReservationMove{}
	rows, err = tx.QueryContext(ctx, `SELECT m.id, m.reservation_id, m.from_booking_id, m.to_booking_id, m.actor_user_id, m.created_at, COALESCE(c.created_by_user_id, 0) FROM scheduling_reservation_moves m JOIN scheduling_group_reservations r ON r.id = m.reservation_id AND r.workspace_id = m.workspace_id JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE m.workspace_id = $1 ORDER BY m.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item exportGroupReservationMove
		var id, reservationID int64
		var actorRow sql.NullInt64
		var creator identity.UserID
		if err := rows.Scan(&id, &reservationID, &item.FromBookingID, &item.ToBookingID, &actorRow, &item.CreatedAt, &creator); err != nil {
			return nil, 0, err
		}
		if !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			return nil, 0, identity.ErrForbidden
		}
		item.ID = strconv.FormatInt(id, 10)
		item.ReservationID = GroupReservationID(reservationID).String()
		if actorRow.Valid && (readMembers || identity.UserID(actorRow.Int64) == actor.UserID) {
			user := identity.UserID(actorRow.Int64)
			item.ActorUserID = &user
		}
		moves = append(moves, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	sessionMoves := []exportGroupSessionMove{}
	remaining := limit - len(sessions) - len(reservations) - len(events) - len(moves)
	if remaining > 0 {
		rows, err = tx.QueryContext(ctx, `SELECT m.id, m.booking_id, m.old_resource_id, m.new_resource_id, m.old_start, m.old_end, m.new_start, m.new_end, m.expected_version, m.request_key, m.actor_user_id, m.created_at FROM scheduling_group_session_moves m WHERE m.workspace_id = $1 ORDER BY m.id LIMIT $2`, workspace, remaining)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		for rows.Next() {
			var item exportGroupSessionMove
			var id int64
			var actor sql.NullInt64
			if err := rows.Scan(&id, &item.BookingID, &item.OldResourceID, &item.NewResourceID, &item.OldStart, &item.OldEnd, &item.NewStart, &item.NewEnd, &item.ExpectedVersion, &item.RequestKey, &actor, &item.CreatedAt); err != nil {
				return nil, 0, err
			}
			item.ID = strconv.FormatInt(id, 10)
			if actor.Valid {
				user := identity.UserID(actor.Int64)
				item.ActorUserID = &user
			}
			if item.ActorUserID != nil && !readMembers {
				item.ActorUserID = nil
			}
			sessionMoves = append(sessionMoves, item)
		}
		if err := rows.Err(); err != nil {
			return nil, 0, err
		}
	}
	return map[string]any{"schedulingGroupSessions": sessions, "schedulingGroupReservations": reservations, "schedulingAttendanceEvents": events, "schedulingReservationMoves": moves, "schedulingGroupSessionMoves": sessionMoves}, len(sessions) + len(reservations) + len(events) + len(moves) + len(sessionMoves), nil
}

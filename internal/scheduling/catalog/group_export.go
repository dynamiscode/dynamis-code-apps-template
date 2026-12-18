package catalog

import (
	"context"
	"database/sql"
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
	ID        string           `json:"id"`
	BookingID BookingID        `json:"bookingId"`
	ClientID  clients.ClientID `json:"clientId"`
	Status    string           `json:"status"`
}

func (e GroupExportSource) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read", "catalog_entries:read"} {
		plan, err := e.Service.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return nil, 0, identity.ErrForbidden
		}
	}
	clientPlan, err := e.Service.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return nil, 0, identity.ErrForbidden
	}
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
	rows, err = tx.QueryContext(ctx, `SELECT r.id, r.booking_id, r.client_id, r.status, g.booking_id, c.id, COALESCE(c.created_by_user_id, 0) FROM scheduling_group_reservations r LEFT JOIN scheduling_group_sessions g ON g.booking_id = r.booking_id AND g.workspace_id = r.workspace_id LEFT JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 ORDER BY r.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item exportGroupReservation
		var id int64
		var session, client sql.NullInt64
		var creator identity.UserID
		if err := rows.Scan(&id, &item.BookingID, &item.ClientID, &item.Status, &session, &client, &creator); err != nil {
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
	return map[string]any{"schedulingGroupSessions": sessions, "schedulingGroupReservations": reservations}, len(sessions) + len(reservations), nil
}

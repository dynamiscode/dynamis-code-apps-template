package catalog

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type GroupReservation struct {
	ClientID   clients.ClientID `json:"clientId"`
	ClientName string           `json:"clientName"`
	Status     string           `json:"status"`
}

func (s *Service) GroupRoster(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID) ([]GroupReservation, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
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
	rows, err := tx.QueryContext(ctx, `SELECT r.client_id, c.display_name, r.status, COALESCE(c.created_by_user_id, 0) FROM scheduling_group_reservations r JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 AND r.booking_id = $2 ORDER BY r.id`, workspace, booking)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roster := []GroupReservation{}
	for rows.Next() {
		var reservation GroupReservation
		var creator identity.UserID
		if err := rows.Scan(&reservation.ClientID, &reservation.ClientName, &reservation.Status, &creator); err != nil {
			return nil, err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			continue
		}
		roster = append(roster, reservation)
	}
	return roster, rows.Err()
}

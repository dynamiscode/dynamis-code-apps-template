package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) moveReservationTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, source, target BookingID, id GroupReservationID, clientFilter clients.ClientID, plan *identity.ResourceAccessPlan, actor identity.UserID, requestKey string, customer bool) (GroupReservation, error) {
	key, err := validRequestKey(requestKey)
	if err != nil || source == target {
		return GroupReservation{}, ErrInvalidInput
	}
	var current BookingID
	err = tx.QueryRowContext(ctx, `SELECT booking_id FROM scheduling_group_reservations WHERE workspace_id = $1 AND id = $2`, workspace, id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return GroupReservation{}, ErrNotFound
	}
	if err != nil {
		return GroupReservation{}, err
	}
	if source < target {
		if err := lockGroupSessionTx(ctx, tx, workspace, source); err != nil {
			return GroupReservation{}, err
		}
		if err := lockGroupSessionTx(ctx, tx, workspace, target); err != nil {
			return GroupReservation{}, err
		}
	} else {
		if err := lockGroupSessionTx(ctx, tx, workspace, target); err != nil {
			return GroupReservation{}, err
		}
		if err := lockGroupSessionTx(ctx, tx, workspace, source); err != nil {
			return GroupReservation{}, err
		}
	}
	record, err := s.lockReservationTx(ctx, tx, workspace, current, id)
	if err != nil {
		return GroupReservation{}, err
	}
	if clientFilter != 0 && record.ClientID != clientFilter || plan != nil && !plan.Allows(identity.ResourceAttributes{CreatedBy: record.Creator}) {
		return GroupReservation{}, ErrNotFound
	}
	if key != "" {
		var previousID GroupReservationID
		var previousSource, previousTarget BookingID
		err := tx.QueryRowContext(ctx, `SELECT reservation_id, from_booking_id, to_booking_id FROM scheduling_reservation_moves WHERE workspace_id = $1 AND request_key = $2`, workspace, key).Scan(&previousID, &previousSource, &previousTarget)
		if err == nil {
			if previousID != id || previousSource != source || previousTarget != target {
				return GroupReservation{}, ErrIdempotencyConflict
			}
			return s.reservationViewTx(ctx, tx, workspace, current, id)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return GroupReservation{}, err
		}
	}
	if current != source {
		return GroupReservation{}, ErrNotFound
	}
	if record.Status != "confirmed" || record.Attendance != "" {
		return GroupReservation{}, ErrInvalidTransition
	}
	if customer {
		start, err := s.sessionStartTx(ctx, tx, workspace, source)
		if err != nil {
			return GroupReservation{}, err
		}
		if !start.After(s.clock()) {
			return GroupReservation{}, ErrCancelTooLate
		}
	}
	var capacity, confirmed, duplicates int
	var starts, status string
	err = tx.QueryRowContext(ctx, `SELECT g.capacity, b.starts_at, b.status, (SELECT COUNT(*) FROM scheduling_group_reservations r WHERE r.workspace_id = g.workspace_id AND r.booking_id = g.booking_id AND r.status = 'confirmed'), (SELECT COUNT(*) FROM scheduling_group_reservations r WHERE r.workspace_id = g.workspace_id AND r.booking_id = g.booking_id AND r.client_id = $3 AND r.status = 'confirmed') FROM scheduling_group_sessions g JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE g.workspace_id = $1 AND g.booking_id = $2`, workspace, target, record.ClientID).Scan(&capacity, &starts, &status, &confirmed, &duplicates)
	if err != nil {
		return GroupReservation{}, err
	}
	if status != "group" {
		return GroupReservation{}, ErrNotFound
	}
	start, err := time.Parse(bookingTimeLayout, starts)
	if err != nil {
		return GroupReservation{}, err
	}
	if !start.After(s.clock()) {
		return GroupReservation{}, ErrSessionStarted
	}
	if duplicates != 0 {
		return GroupReservation{}, ErrAlreadyReserved
	}
	if confirmed >= capacity {
		return GroupReservation{}, ErrSessionFull
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_reservations SET booking_id = $1 WHERE workspace_id = $2 AND id = $3`, target, workspace, id); err != nil {
		if isUniqueViolation(err) {
			return GroupReservation{}, ErrAlreadyReserved
		}
		return GroupReservation{}, err
	}
	var actorValue any
	if actor != 0 {
		actorValue = actor
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO scheduling_reservation_moves (workspace_id, reservation_id, from_booking_id, to_booking_id, actor_user_id, request_key, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`, workspace, id, source, target, actorValue, key, s.clock().Format(time.RFC3339Nano)); err != nil {
		if isUniqueViolation(err) {
			return GroupReservation{}, ErrIdempotencyConflict
		}
		return GroupReservation{}, err
	}
	if err := touchGroupSessionVersionTx(ctx, tx, workspace, source); err != nil {
		return GroupReservation{}, err
	}
	if err := touchGroupSessionVersionTx(ctx, tx, workspace, target); err != nil {
		return GroupReservation{}, err
	}
	if err := s.refreshReservation(ctx, tx, workspace, int64(id), true); err != nil {
		return GroupReservation{}, err
	}
	return s.reservationViewTx(ctx, tx, workspace, target, id)
}

func (s *Service) MoveGroupReservation(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, source, target BookingID, id GroupReservationID, requestKey string) (GroupReservation, error) {
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		plan, err := s.staffGroupPlanTx(ctx, tx, actor, workspace, "bookings:update")
		if err != nil {
			return GroupReservation{}, err
		}
		return s.moveReservationTx(ctx, tx, workspace, source, target, id, 0, &plan, actor.UserID, requestKey, false)
	})
}

func (s *Service) CustomerMove(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID, source, target BookingID, id GroupReservationID, requestKey string) (GroupReservation, error) {
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		clientID, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
		if err != nil {
			return GroupReservation{}, err
		}
		return s.moveReservationTx(ctx, tx, workspace, source, target, id, clientID, nil, user, requestKey, true)
	})
}

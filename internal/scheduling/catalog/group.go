package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	catalogmodel "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrCapacityOccupied = errors.New("capacity is below confirmed reservations")

func (s *Service) CreateGroupSession(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalogmodel.EntryID, start time.Time, capacity int) (Booking, error) {
	return s.createGroupSession(ctx, actor, workspace, resource, entry, start, capacity, "")
}

func (s *Service) CreateGroupSessionLocal(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalogmodel.EntryID, start time.Time, capacity int, zone string) (Booking, error) {
	if zone == "" {
		return Booking{}, ErrInvalidInput
	}
	return s.createGroupSession(ctx, actor, workspace, resource, entry, start, capacity, zone)
}

func (s *Service) createGroupSession(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalogmodel.EntryID, start time.Time, capacity int, zone string) (Booking, error) {
	if capacity < 1 || capacity > 10000 {
		return Booking{}, ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		booking, err := s.book(ctx, actor, workspace, resource, entry, start, 0, nil, capacity, zone)
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "40001" || attempt == 2 {
			return booking, err
		}
		if err := ctx.Err(); err != nil {
			return Booking{}, err
		}
	}
}

func (s *Service) SetGroupCapacity(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, capacity int) error {
	if capacity < 1 || capacity > 10000 {
		return ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		err := s.setGroupCapacityOnce(ctx, actor, workspace, booking, capacity)
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "40P01") || attempt == 2 {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *Service) setGroupCapacityOnce(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, capacity int) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, feature := range []string{"catalog", "clients"} {
		if err := s.requireFeatureInTx(ctx, tx, workspace, feature); err != nil {
			return err
		}
	}
	for _, permission := range []identity.Permission{"bookings:update", "bookings:read", "scheduling_resources:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET capacity = capacity WHERE workspace_id = $1 AND booking_id = $2`, workspace, booking)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrNotFound
	}
	var occupied int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND status = 'confirmed'`, workspace, booking).Scan(&occupied); err != nil {
		return err
	}
	if capacity < occupied {
		return ErrCapacityOccupied
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET capacity = $1, version = version + 1 WHERE workspace_id = $2 AND booking_id = $3`, capacity, workspace, booking); err != nil {
		return err
	}
	return tx.Commit()
}

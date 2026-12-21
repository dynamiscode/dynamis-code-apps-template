package catalog

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"time"

	catalogmodel "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type GroupSessionMovePreview struct {
	BookingID     BookingID            `json:"bookingId"`
	OldResourceID ResourceID           `json:"oldResourceId"`
	NewResourceID ResourceID           `json:"newResourceId"`
	OldStart      time.Time            `json:"oldStart"`
	OldEnd        time.Time            `json:"oldEnd"`
	NewStart      time.Time            `json:"newStart"`
	NewEnd        time.Time            `json:"newEnd"`
	EntryID       catalogmodel.EntryID `json:"entryId,omitempty"`
	EntryName     string               `json:"entryName"`
	Capacity      int                  `json:"capacity"`
	Confirmed     int                  `json:"confirmed"`
	Reservations  int                  `json:"reservations"`
	Version       int64                `json:"version"`
}

type GroupSessionMoveResult struct {
	GroupSessionMovePreview
	MovedAt time.Time `json:"movedAt"`
}

type groupSessionMoveState struct {
	BookingID  BookingID
	ResourceID ResourceID
	EntryID    catalogmodel.EntryID
	EntryName  string
	OldStart   time.Time
	OldEnd     time.Time
	Status     BookingStatus
	Capacity   int
	Confirmed  int
	Attendance int
	Version    int64
	Duration   int64
}

func (s *Service) authorizeGroupSessionMoveTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	if err := s.requireGroupFeaturesTx(ctx, tx, workspace); err != nil {
		return err
	}
	for _, permission := range []identity.Permission{"bookings:update", "bookings:read", "working_hours:read", "scheduling_resources:read", "catalog_entries:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	return nil
}

func loadGroupSessionMoveStateTx(ctx context.Context, q queryRower, workspace identity.WorkspaceID, booking BookingID) (groupSessionMoveState, error) {
	var state groupSessionMoveState
	var entryID int64
	var start, end, status string
	var duration sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT b.id, b.resource_id, b.entry_id, COALESCE(e.name, ''), b.starts_at, b.ends_at, b.status, g.capacity, g.version,
		(SELECT COUNT(*) FROM scheduling_group_reservations r WHERE r.workspace_id = g.workspace_id AND r.booking_id = g.booking_id AND r.status = 'confirmed'),
		(SELECT COUNT(*) FROM scheduling_group_reservations r WHERE r.workspace_id = g.workspace_id AND r.booking_id = g.booking_id AND r.attendance <> ''),
		e.duration_minutes
		FROM scheduling_group_sessions g
		JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id
		LEFT JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id
		WHERE g.workspace_id = $1 AND g.booking_id = $2`, workspace, booking).Scan(
		&state.BookingID, &state.ResourceID, &entryID, &state.EntryName, &start, &end, &status,
		&state.Capacity, &state.Version, &state.Confirmed, &state.Attendance, &duration,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return state, ErrNotFound
	}
	if err != nil {
		return state, err
	}
	state.EntryID = catalogmodel.EntryID(entryID)
	state.Status = BookingStatus(status)
	if state.OldStart, err = time.Parse(bookingTimeLayout, start); err != nil {
		return state, err
	}
	if state.OldEnd, err = time.Parse(bookingTimeLayout, end); err != nil {
		return state, err
	}
	if !duration.Valid {
		return state, ErrNoDuration
	}
	if duration.Int64 <= 0 {
		return state, ErrInvalidInput
	}
	if duration.Int64 > math.MaxInt64/int64(time.Minute) {
		return state, ErrOutsideHours
	}
	state.Duration = duration.Int64
	return state, nil
}

func groupSessionMoveEnd(start time.Time, durationMinutes int64) (time.Time, error) {
	if durationMinutes <= 0 || durationMinutes > math.MaxInt64/int64(time.Minute) {
		return time.Time{}, ErrInvalidInput
	}
	delta := time.Duration(durationMinutes) * time.Minute
	if start.Add(delta).Before(start) {
		return time.Time{}, ErrOutsideHours
	}
	return start.Add(delta), nil
}

func lockGroupSessionResourcesTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, resources ...ResourceID) error {
	ids := make([]int64, 0, len(resources))
	for _, resource := range resources {
		value := int64(resource)
		duplicate := false
		for _, existing := range ids {
			duplicate = duplicate || existing == value
		}
		if !duplicate {
			ids = append(ids, value)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, `UPDATE scheduling_resources SET name = name WHERE workspace_id = $1 AND id = $2`, workspace, id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrNotFound
		}
	}
	return nil
}

func validateGroupSessionMoveTargetTx(ctx context.Context, q queryRower, workspace identity.WorkspaceID, state groupSessionMoveState, targetResource ResourceID, start time.Time) (time.Time, time.Time, error) {
	if start.IsZero() {
		return time.Time{}, time.Time{}, ErrInvalidInput
	}
	start = start.UTC()
	newEnd, err := groupSessionMoveEnd(start, state.Duration)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if state.ResourceID == targetResource && start.Equal(state.OldStart) {
		return time.Time{}, time.Time{}, ErrSessionMoveSame
	}
	var zone string
	if err := q.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return time.Time{}, time.Time{}, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	localStart, localEnd, sameDay := workingHoursBounds(start, newEnd, location)
	if !sameDay {
		return time.Time{}, time.Time{}, ErrOutsideHours
	}
	var within bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scheduling_working_hours WHERE resource_id = $1 AND weekday = $2 AND start_time || ':00.000000000' <= $3 AND end_time || ':00.000000000' >= $4)`, targetResource, int(localStart.Weekday()), localStart.Format("15:04:05.000000000"), localEnd.Format("15:04:05.000000000")).Scan(&within); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !within {
		return time.Time{}, time.Time{}, ErrOutsideHours
	}
	var overlap bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scheduling_bookings WHERE workspace_id = $1 AND resource_id = $2 AND id <> $3 AND status IN ('booked', 'done', 'group') AND starts_at < $4 AND ends_at > $5)`, workspace, targetResource, state.BookingID, newEnd.Format(bookingTimeLayout), start.Format(bookingTimeLayout)).Scan(&overlap); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if overlap {
		return time.Time{}, time.Time{}, ErrOverlap
	}
	return start, newEnd, nil
}

func groupSessionMovePreviewFromState(state groupSessionMoveState, targetResource ResourceID, newStart, newEnd time.Time) GroupSessionMovePreview {
	return GroupSessionMovePreview{
		BookingID: state.BookingID, OldResourceID: state.ResourceID, NewResourceID: targetResource,
		OldStart: state.OldStart, OldEnd: state.OldEnd, NewStart: newStart, NewEnd: newEnd,
		EntryID: state.EntryID, EntryName: state.EntryName, Capacity: state.Capacity,
		Confirmed: state.Confirmed, Reservations: state.Confirmed, Version: state.Version,
	}
}

func (s *Service) PreviewGroupSessionMove(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, targetResource ResourceID, start time.Time, expectedVersion int64) (GroupSessionMovePreview, error) {
	if expectedVersion <= 0 || start.IsZero() {
		return GroupSessionMovePreview{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return GroupSessionMovePreview{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeGroupSessionMoveTx(ctx, tx, actor, workspace); err != nil {
		return GroupSessionMovePreview{}, err
	}
	state, err := loadGroupSessionMoveStateTx(ctx, tx, workspace, booking)
	if err != nil {
		return GroupSessionMovePreview{}, err
	}
	if state.Status != "group" {
		return GroupSessionMovePreview{}, ErrInvalidTransition
	}
	if state.Version != expectedVersion {
		return GroupSessionMovePreview{}, ErrSessionStale
	}
	if state.Attendance > 0 {
		return GroupSessionMovePreview{}, ErrSessionAttendance
	}
	if state.Confirmed > state.Capacity {
		return GroupSessionMovePreview{}, ErrCapacityOccupied
	}
	var found int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM scheduling_resources WHERE workspace_id = $1 AND id = $2`, workspace, targetResource).Scan(&found); errors.Is(err, sql.ErrNoRows) {
		return GroupSessionMovePreview{}, ErrNotFound
	} else if err != nil {
		return GroupSessionMovePreview{}, err
	}
	newStart, newEnd, err := validateGroupSessionMoveTargetTx(ctx, tx, workspace, state, targetResource, start)
	if err != nil {
		return GroupSessionMovePreview{}, err
	}
	return groupSessionMovePreviewFromState(state, targetResource, newStart, newEnd), tx.Commit()
}

func (s *Service) MoveGroupSession(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, targetResource ResourceID, start time.Time, expectedVersion int64, requestKey string) (GroupSessionMoveResult, error) {
	key, err := validRequestKey(requestKey)
	if err != nil || key == "" || expectedVersion <= 0 || start.IsZero() {
		return GroupSessionMoveResult{}, ErrInvalidInput
	}
	for attempt := 0; ; attempt++ {
		result, err := s.moveGroupSessionOnce(ctx, actor, workspace, booking, targetResource, start, expectedVersion, key)
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "40P01") || attempt == 2 {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return GroupSessionMoveResult{}, err
		}
	}
}

func (s *Service) moveGroupSessionOnce(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, targetResource ResourceID, start time.Time, expectedVersion int64, key string) (GroupSessionMoveResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return GroupSessionMoveResult{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeGroupSessionMoveTx(ctx, tx, actor, workspace); err != nil {
		return GroupSessionMoveResult{}, err
	}
	if err := lockGroupSessionTx(ctx, tx, workspace, booking); err != nil {
		return GroupSessionMoveResult{}, err
	}
	var previous BookingID
	var previousResource, previousOldResource ResourceID
	var previousStart, previousEnd, previousNewStart, previousNewEnd, previousCreated string
	var previousVersion int64
	err = tx.QueryRowContext(ctx, `SELECT booking_id, old_resource_id, new_resource_id, old_start, old_end, new_start, new_end, expected_version, created_at FROM scheduling_group_session_moves WHERE workspace_id = $1 AND request_key = $2`, workspace, key).Scan(
		&previous, &previousOldResource, &previousResource, &previousStart, &previousEnd, &previousNewStart, &previousNewEnd, &previousVersion, &previousCreated,
	)
	if err == nil {
		previousNew, parseErr := time.Parse(bookingTimeLayout, previousNewStart)
		if parseErr != nil {
			return GroupSessionMoveResult{}, parseErr
		}
		if previous != booking || previousResource != targetResource || !previousNew.Equal(start.UTC()) {
			return GroupSessionMoveResult{}, ErrIdempotencyConflict
		}
		oldStart, parseErr := time.Parse(bookingTimeLayout, previousStart)
		if parseErr != nil {
			return GroupSessionMoveResult{}, parseErr
		}
		oldEnd, parseErr := time.Parse(bookingTimeLayout, previousEnd)
		if parseErr != nil {
			return GroupSessionMoveResult{}, parseErr
		}
		newEnd, parseErr := time.Parse(bookingTimeLayout, previousNewEnd)
		if parseErr != nil {
			return GroupSessionMoveResult{}, parseErr
		}
		movedAt, parseErr := time.Parse(bookingTimeLayout, previousCreated)
		if parseErr != nil {
			return GroupSessionMoveResult{}, parseErr
		}
		state, stateErr := loadGroupSessionMoveStateTx(ctx, tx, workspace, booking)
		if stateErr != nil {
			return GroupSessionMoveResult{}, stateErr
		}
		preview := GroupSessionMovePreview{
			BookingID: booking, OldResourceID: previousOldResource, NewResourceID: previousResource,
			OldStart: oldStart, OldEnd: oldEnd, NewStart: previousNew, NewEnd: newEnd,
			EntryID: state.EntryID, EntryName: state.EntryName, Capacity: state.Capacity,
			Confirmed: state.Confirmed, Reservations: state.Confirmed, Version: previousVersion + 1,
		}
		if err := tx.Commit(); err != nil {
			return GroupSessionMoveResult{}, err
		}
		return GroupSessionMoveResult{GroupSessionMovePreview: preview, MovedAt: movedAt}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return GroupSessionMoveResult{}, err
	}
	state, err := loadGroupSessionMoveStateTx(ctx, tx, workspace, booking)
	if err != nil {
		return GroupSessionMoveResult{}, err
	}
	if state.Status != "group" {
		return GroupSessionMoveResult{}, ErrInvalidTransition
	}
	if state.Version != expectedVersion {
		return GroupSessionMoveResult{}, ErrSessionStale
	}
	if state.Attendance > 0 {
		return GroupSessionMoveResult{}, ErrSessionAttendance
	}
	if state.Confirmed > state.Capacity {
		return GroupSessionMoveResult{}, ErrCapacityOccupied
	}
	if err := lockGroupSessionResourcesTx(ctx, tx, workspace, state.ResourceID, targetResource); err != nil {
		return GroupSessionMoveResult{}, err
	}
	newStart, newEnd, err := validateGroupSessionMoveTargetTx(ctx, tx, workspace, state, targetResource, start)
	if err != nil {
		return GroupSessionMoveResult{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_bookings SET resource_id = $1, starts_at = $2, ends_at = $3 WHERE workspace_id = $4 AND id = $5 AND status = 'group'`, targetResource, newStart.Format(bookingTimeLayout), newEnd.Format(bookingTimeLayout), workspace, booking)
	if err != nil {
		return GroupSessionMoveResult{}, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return GroupSessionMoveResult{}, err
	} else if n != 1 {
		return GroupSessionMoveResult{}, ErrInvalidTransition
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET version = version + 1 WHERE workspace_id = $1 AND booking_id = $2`, workspace, booking); err != nil {
		return GroupSessionMoveResult{}, err
	}
	var actorValue any
	if actor.UserID != 0 {
		actorValue = actor.UserID
	}
	movedAt := s.clock().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO scheduling_group_session_moves (workspace_id, booking_id, old_resource_id, new_resource_id, old_start, old_end, new_start, new_end, actor_user_id, expected_version, request_key, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`, workspace, booking, state.ResourceID, targetResource, state.OldStart.Format(bookingTimeLayout), state.OldEnd.Format(bookingTimeLayout), newStart.Format(bookingTimeLayout), newEnd.Format(bookingTimeLayout), actorValue, expectedVersion, key, movedAt.Format(bookingTimeLayout)); err != nil {
		if isUniqueViolation(err) {
			return GroupSessionMoveResult{}, ErrIdempotencyConflict
		}
		return GroupSessionMoveResult{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND status = 'confirmed' ORDER BY id`, workspace, booking)
	if err != nil {
		return GroupSessionMoveResult{}, err
	}
	var reservationIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return GroupSessionMoveResult{}, err
		}
		reservationIDs = append(reservationIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return GroupSessionMoveResult{}, err
	}
	if err := rows.Close(); err != nil {
		return GroupSessionMoveResult{}, err
	}
	for _, id := range reservationIDs {
		if err := s.refreshReservation(ctx, tx, workspace, id, true); err != nil {
			return GroupSessionMoveResult{}, err
		}
	}
	preview := groupSessionMovePreviewFromState(state, targetResource, newStart, newEnd)
	preview.Version = state.Version + 1
	if err := tx.Commit(); err != nil {
		return GroupSessionMoveResult{}, err
	}
	return GroupSessionMoveResult{GroupSessionMovePreview: preview, MovedAt: movedAt}, nil
}

package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type GroupReservationID int64

func (id GroupReservationID) String() string { return strconv.FormatInt(int64(id), 10) }

func ParseGroupReservationID(raw string) (GroupReservationID, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, ErrInvalidInput
	}
	return GroupReservationID(value), nil
}

type CourtesyStatus struct {
	Status        string `json:"status"`
	BookingID     string `json:"bookingId,omitempty"`
	ReservationID string `json:"reservationId,omitempty"`
}

type CustomerWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CustomerSession struct {
	ID           string `json:"id"`
	ResourceID   string `json:"resourceId"`
	ResourceName string `json:"resourceName"`
	EntryName    string `json:"entryName"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Capacity     int    `json:"capacity"`
	Confirmed    int    `json:"confirmed"`
}

type CustomerReservation struct {
	ID            string `json:"id"`
	BookingID     string `json:"bookingId"`
	Status        string `json:"status"`
	Courtesy      bool   `json:"courtesy"`
	CourtesyState string `json:"courtesyState"`
	Attendance    string `json:"attendance"`
}

type CustomerBookings struct {
	TimeZone     string                `json:"timeZone"`
	Sessions     []CustomerSession     `json:"sessions"`
	Reservations []CustomerReservation `json:"reservations"`
}

var (
	ErrSessionFull         = errors.New("group session is full")
	ErrSessionStarted      = errors.New("group session has already started")
	ErrAlreadyReserved     = errors.New("client already has an active reservation for this session")
	ErrCourtesyHeld        = errors.New("client already holds a complimentary session")
	ErrCourtesyUsed        = errors.New("client already used the complimentary session")
	ErrCourtesyConflict    = errors.New("complimentary session correction conflicts with another active reservation or use")
	ErrAttendanceRecorded  = errors.New("attendance is already recorded; use an owner or admin correction")
	ErrAttendanceMissing   = errors.New("attendance has not been recorded")
	ErrAttendanceChanged   = errors.New("attendance changed since it was reviewed")
	ErrAttendanceInvalid   = errors.New("attendance must be attended or absent")
	ErrCorrectionReason    = errors.New("a correction reason is required")
	ErrCancelTooLate       = errors.New("reservation can no longer be cancelled")
	ErrIdempotencyConflict = errors.New("request key conflicts with a previous operation")
	ErrSessionAttendance   = errors.New("session has recorded attendance; resolve outcomes before moving")
	ErrSessionStale        = errors.New("session changed since it was reviewed")
	ErrSessionMoveSame     = errors.New("session move must change its time or resource")
)

type reservationRecord struct {
	ID            GroupReservationID
	BookingID     BookingID
	ClientID      clients.ClientID
	ClientName    string
	Creator       identity.UserID
	Status        string
	CourtesyState string
	Attendance    string
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Service) withSerializableTx(ctx context.Context, fn func(*sql.Tx) (GroupReservation, error)) (GroupReservation, error) {
	for attempt := 0; ; attempt++ {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return GroupReservation{}, err
		}
		value, err := fn(tx)
		if err == nil {
			err = tx.Commit()
			if err == nil {
				return value, nil
			}
		}
		_ = tx.Rollback()
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "40P01") || attempt == 2 {
			return GroupReservation{}, err
		}
		if ctx.Err() != nil {
			return GroupReservation{}, ctx.Err()
		}
	}
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && state.SQLState() == "23505" {
		return true
	}
	text := err.Error()
	return strings.Contains(text, "UNIQUE constraint") || strings.Contains(text, "duplicate key")
}

func validRequestKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if len(key) > 128 {
		return "", ErrInvalidInput
	}
	return key, nil
}

func (s *Service) requireGroupFeaturesTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) error {
	for _, feature := range []string{"catalog", "clients"} {
		if err := s.requireFeatureInTx(ctx, tx, workspace, feature); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) staffGroupPlanTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) (identity.ResourceAccessPlan, error) {
	if err := s.requireGroupFeaturesTx(ctx, tx, workspace); err != nil {
		return identity.ResourceAccessPlan{}, err
	}
	for _, required := range []identity.Permission{permission, "bookings:read", "scheduling_resources:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, required); err != nil {
			return identity.ResourceAccessPlan{}, err
		}
	}
	return s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
}

func clientAccessTx(ctx context.Context, q queryRower, workspace identity.WorkspaceID, clientID clients.ClientID) (identity.ResourceAttributes, bool, error) {
	var name string
	var creator identity.UserID
	err := q.QueryRowContext(ctx, `SELECT display_name, COALESCE(created_by_user_id, 0) FROM clients WHERE workspace_id = $1 AND id = $2`, workspace, clientID).Scan(&name, &creator)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ResourceAttributes{}, false, nil
	}
	if err != nil {
		return identity.ResourceAttributes{}, false, err
	}
	return identity.ResourceAttributes{CreatedBy: creator}, true, nil
}

func (s *Service) reservationViewTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID) (GroupReservation, error) {
	var view GroupReservation
	var rawID int64
	err := tx.QueryRowContext(ctx, `SELECT r.id, r.client_id, c.display_name, r.status, r.courtesy_state, r.attendance FROM scheduling_group_reservations r JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 AND r.booking_id = $2 AND r.id = $3`, workspace, booking, id).
		Scan(&rawID, &view.ClientID, &view.ClientName, &view.Status, &view.CourtesyState, &view.Attendance)
	if errors.Is(err, sql.ErrNoRows) {
		return view, ErrNotFound
	}
	if err != nil {
		return view, err
	}
	view.ID = GroupReservationID(rawID).String()
	view.AttendanceEvents, err = s.attendanceEventsForReservationTx(ctx, tx, workspace, id)
	if err != nil {
		return view, err
	}
	return view, nil
}

func (s *Service) attendanceEventsForReservationTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, id GroupReservationID) ([]GroupAttendanceEvent, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, status, reason, actor_user_id, created_at FROM scheduling_attendance_events WHERE workspace_id = $1 AND reservation_id = $2 ORDER BY id`, workspace, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []GroupAttendanceEvent{}
	for rows.Next() {
		var eventID int64
		var event GroupAttendanceEvent
		var actor sql.NullInt64
		if err := rows.Scan(&eventID, &event.Status, &event.Reason, &actor, &event.CreatedAt); err != nil {
			return nil, err
		}
		event.ID = strconv.FormatInt(eventID, 10)
		if actor.Valid {
			user := identity.UserID(actor.Int64)
			event.ActorUserID = &user
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func lockGroupSessionTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID) error {
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET version = version WHERE workspace_id = $1 AND booking_id = $2`, workspace, booking)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrNotFound
	}
	return nil
}

func touchGroupSessionVersionTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID) error {
	_, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET version = version + 1 WHERE workspace_id = $1 AND booking_id = $2`, workspace, booking)
	return err
}

func (s *Service) lockReservationTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID) (reservationRecord, error) {
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_group_reservations SET status = status WHERE workspace_id = $1 AND booking_id = $2 AND id = $3`, workspace, booking, id)
	if err != nil {
		return reservationRecord{}, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return reservationRecord{}, err
	} else if n != 1 {
		return reservationRecord{}, ErrNotFound
	}
	var record reservationRecord
	var rawID int64
	err = tx.QueryRowContext(ctx, `SELECT r.id, r.booking_id, r.client_id, c.display_name, COALESCE(c.created_by_user_id, 0), r.status, r.courtesy_state, r.attendance FROM scheduling_group_reservations r JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 AND r.booking_id = $2 AND r.id = $3`, workspace, booking, id).
		Scan(&rawID, &record.BookingID, &record.ClientID, &record.ClientName, &record.Creator, &record.Status, &record.CourtesyState, &record.Attendance)
	if errors.Is(err, sql.ErrNoRows) {
		return reservationRecord{}, ErrNotFound
	}
	if err != nil {
		return reservationRecord{}, err
	}
	record.ID = GroupReservationID(rawID)
	return record, nil
}

func (s *Service) sessionStartTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID) (time.Time, error) {
	var start string
	err := tx.QueryRowContext(ctx, `SELECT b.starts_at FROM scheduling_group_sessions g JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE g.workspace_id = $1 AND g.booking_id = $2`, workspace, booking).Scan(&start)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(bookingTimeLayout, start)
}

func (s *Service) reserveTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, clientID clients.ClientID, courtesy bool, requestKey string, requireFuture bool) (GroupReservation, error) {
	key, err := validRequestKey(requestKey)
	if err != nil || key == "" {
		return GroupReservation{}, ErrInvalidInput
	}
	if key != "" {
		var existingID int64
		var existingBooking, originalBooking BookingID
		var existingClient clients.ClientID
		var existingCourtesy string
		err := tx.QueryRowContext(ctx, `SELECT r.id, r.booking_id, COALESCE((SELECT m.from_booking_id FROM scheduling_reservation_moves m WHERE m.workspace_id = r.workspace_id AND m.reservation_id = r.id ORDER BY m.id LIMIT 1), r.booking_id), r.client_id, r.courtesy_state FROM scheduling_group_reservations r WHERE r.workspace_id = $1 AND r.request_key = $2`, workspace, key).Scan(&existingID, &existingBooking, &originalBooking, &existingClient, &existingCourtesy)
		if err == nil {
			if originalBooking != booking || existingClient != clientID || (existingCourtesy != "none") != courtesy {
				return GroupReservation{}, ErrIdempotencyConflict
			}
			return s.reservationViewTx(ctx, tx, workspace, existingBooking, GroupReservationID(existingID))
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return GroupReservation{}, err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET capacity = capacity WHERE workspace_id = $1 AND booking_id = $2`, workspace, booking)
	if err != nil {
		return GroupReservation{}, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return GroupReservation{}, err
	} else if n != 1 {
		return GroupReservation{}, ErrNotFound
	}
	var capacity int
	var startText, status string
	if err := tx.QueryRowContext(ctx, `SELECT g.capacity, b.starts_at, b.status FROM scheduling_group_sessions g JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE g.workspace_id = $1 AND g.booking_id = $2`, workspace, booking).Scan(&capacity, &startText, &status); err != nil {
		return GroupReservation{}, err
	}
	if status != "group" {
		return GroupReservation{}, ErrNotFound
	}
	if requireFuture {
		start, err := time.Parse(bookingTimeLayout, startText)
		if err != nil {
			return GroupReservation{}, err
		}
		if !start.After(s.clock()) {
			return GroupReservation{}, ErrSessionStarted
		}
	}
	var exists, confirmed int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND client_id = $3 AND status = 'confirmed'`, workspace, booking, clientID).Scan(&exists); err != nil {
		return GroupReservation{}, err
	}
	if exists > 0 {
		return GroupReservation{}, ErrAlreadyReserved
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_reservations WHERE workspace_id = $1 AND booking_id = $2 AND status = 'confirmed'`, workspace, booking).Scan(&confirmed); err != nil {
		return GroupReservation{}, err
	}
	if confirmed >= capacity {
		return GroupReservation{}, ErrSessionFull
	}
	state := "none"
	if courtesy {
		state = "held"
		var activeState string
		err := tx.QueryRowContext(ctx, `SELECT courtesy_state FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 AND courtesy_state IN ('held', 'used') LIMIT 1`, workspace, clientID).Scan(&activeState)
		if err == nil {
			if activeState == "used" {
				return GroupReservation{}, ErrCourtesyUsed
			}
			return GroupReservation{}, ErrCourtesyHeld
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return GroupReservation{}, err
		}
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status, courtesy_state, attendance, request_key) VALUES ($1, $2, $3, 'confirmed', $4, '', $5) RETURNING id`, workspace, booking, clientID, state, key).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			if courtesy {
				return GroupReservation{}, ErrCourtesyHeld
			}
			return GroupReservation{}, ErrAlreadyReserved
		}
		return GroupReservation{}, err
	}
	if err := touchGroupSessionVersionTx(ctx, tx, workspace, booking); err != nil {
		return GroupReservation{}, err
	}
	if err := s.refreshReservation(ctx, tx, workspace, id, false); err != nil {
		return GroupReservation{}, err
	}
	return s.reservationViewTx(ctx, tx, workspace, booking, GroupReservationID(id))
}

func (s *Service) ReserveGroupSession(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, clientID clients.ClientID, courtesy bool, requestKey string) (GroupReservation, error) {
	if clientID <= 0 {
		return GroupReservation{}, ErrInvalidInput
	}
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		plan, err := s.staffGroupPlanTx(ctx, tx, actor, workspace, "bookings:create")
		if err != nil {
			return GroupReservation{}, err
		}
		attrs, found, err := clientAccessTx(ctx, tx, workspace, clientID)
		if err != nil {
			return GroupReservation{}, err
		}
		if !found || !plan.Allows(attrs) {
			return GroupReservation{}, ErrNotFound
		}
		return s.reserveTx(ctx, tx, workspace, booking, clientID, courtesy, requestKey, true)
	})
}

func (s *Service) cancelTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID, clientFilter clients.ClientID, requireFuture bool) (GroupReservation, error) {
	if err := lockGroupSessionTx(ctx, tx, workspace, booking); err != nil {
		return GroupReservation{}, err
	}
	record, err := s.lockReservationTx(ctx, tx, workspace, booking, id)
	if err != nil {
		return GroupReservation{}, err
	}
	if clientFilter != 0 && record.ClientID != clientFilter {
		return GroupReservation{}, ErrNotFound
	}
	if record.Status == "cancelled" {
		return s.reservationViewTx(ctx, tx, workspace, booking, id)
	}
	if record.Attendance != "" {
		return GroupReservation{}, ErrInvalidTransition
	}
	if requireFuture {
		start, err := s.sessionStartTx(ctx, tx, workspace, booking)
		if err != nil {
			return GroupReservation{}, err
		}
		if !start.After(s.clock()) {
			return GroupReservation{}, ErrCancelTooLate
		}
	}
	state := record.CourtesyState
	if state == "held" {
		state = "released"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_reservations SET status = 'cancelled', courtesy_state = $1 WHERE workspace_id = $2 AND booking_id = $3 AND id = $4`, state, workspace, booking, id); err != nil {
		return GroupReservation{}, err
	}
	if err := touchGroupSessionVersionTx(ctx, tx, workspace, booking); err != nil {
		return GroupReservation{}, err
	}
	if err := s.refreshReservation(ctx, tx, workspace, int64(id), false); err != nil {
		return GroupReservation{}, err
	}
	return s.reservationViewTx(ctx, tx, workspace, booking, id)
}

func (s *Service) CancelGroupReservation(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID, requestKey string) (GroupReservation, error) {
	if _, err := validRequestKey(requestKey); err != nil {
		return GroupReservation{}, err
	}
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		plan, err := s.staffGroupPlanTx(ctx, tx, actor, workspace, "bookings:update")
		if err != nil {
			return GroupReservation{}, err
		}
		if err := lockGroupSessionTx(ctx, tx, workspace, booking); err != nil {
			return GroupReservation{}, err
		}
		record, err := s.lockReservationTx(ctx, tx, workspace, booking, id)
		if err != nil {
			return GroupReservation{}, err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: record.Creator}) {
			return GroupReservation{}, ErrNotFound
		}
		if record.Status == "cancelled" {
			return s.reservationViewTx(ctx, tx, workspace, booking, id)
		}
		if record.Attendance != "" {
			return GroupReservation{}, ErrInvalidTransition
		}
		state := record.CourtesyState
		if state == "held" {
			state = "released"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_reservations SET status = 'cancelled', courtesy_state = $1 WHERE workspace_id = $2 AND booking_id = $3 AND id = $4`, state, workspace, booking, id); err != nil {
			return GroupReservation{}, err
		}
		if err := touchGroupSessionVersionTx(ctx, tx, workspace, booking); err != nil {
			return GroupReservation{}, err
		}
		if err := s.refreshReservation(ctx, tx, workspace, int64(id), false); err != nil {
			return GroupReservation{}, err
		}
		return s.reservationViewTx(ctx, tx, workspace, booking, id)
	})
}

func (s *Service) attendanceTransaction(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID, status, reason, requestKey, expectedEventID string, correction bool, checkinCode string) (GroupReservation, error) {
	if status != "attended" && status != "absent" {
		return GroupReservation{}, ErrAttendanceInvalid
	}
	key, err := validRequestKey(requestKey)
	if err != nil {
		return GroupReservation{}, err
	}
	reason = strings.TrimSpace(reason)
	if correction && (reason == "" || len(reason) > 1000) {
		return GroupReservation{}, ErrCorrectionReason
	}
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		plan, err := s.staffGroupPlanTx(ctx, tx, actor, workspace, "bookings:update")
		if err != nil {
			return GroupReservation{}, err
		}
		if err := lockGroupSessionTx(ctx, tx, workspace, booking); err != nil {
			return GroupReservation{}, err
		}
		if checkinCode != "" {
			id, err = s.checkinReservationTx(ctx, tx, workspace, booking, checkinCode, true)
			if err != nil {
				return GroupReservation{}, err
			}
		}
		if correction {
			current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "bookings:update")
			if err != nil {
				return GroupReservation{}, err
			}
			if current.Role != identity.Owner && current.Role != identity.Admin {
				return GroupReservation{}, identity.ErrForbidden
			}
		}
		record, err := s.lockReservationTx(ctx, tx, workspace, booking, id)
		if err != nil {
			return GroupReservation{}, err
		}
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: record.Creator}) {
			return GroupReservation{}, ErrNotFound
		}
		if record.Status == "cancelled" {
			return GroupReservation{}, ErrInvalidTransition
		}
		if key != "" {
			var eventID, eventReservation int64
			var eventStatus, eventReason string
			err := tx.QueryRowContext(ctx, `SELECT id, reservation_id, status, reason FROM scheduling_attendance_events WHERE workspace_id = $1 AND request_key = $2`, workspace, key).Scan(&eventID, &eventReservation, &eventStatus, &eventReason)
			if err == nil {
				if GroupReservationID(eventReservation) != id || eventStatus != status || eventReason != reason {
					return GroupReservation{}, ErrIdempotencyConflict
				}
				if correction {
					var previousID int64
					if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM scheduling_attendance_events WHERE workspace_id = $1 AND reservation_id = $2 AND id < $3`, workspace, id, eventID).Scan(&previousID); err != nil {
						return GroupReservation{}, err
					}
					if expectedEventID != strconv.FormatInt(previousID, 10) {
						return GroupReservation{}, ErrIdempotencyConflict
					}
				}
				return s.reservationViewTx(ctx, tx, workspace, booking, id)
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return GroupReservation{}, err
			}
		}
		if correction {
			if record.Attendance == "" {
				return GroupReservation{}, ErrAttendanceMissing
			}
			var latestID int64
			if err := tx.QueryRowContext(ctx, `SELECT id FROM scheduling_attendance_events WHERE workspace_id = $1 AND reservation_id = $2 ORDER BY id DESC LIMIT 1`, workspace, id).Scan(&latestID); err != nil {
				return GroupReservation{}, err
			}
			if expectedEventID != strconv.FormatInt(latestID, 10) {
				return GroupReservation{}, ErrAttendanceChanged
			}
		} else if record.Attendance != "" {
			if record.Attendance == status {
				return s.reservationViewTx(ctx, tx, workspace, booking, id)
			}
			return GroupReservation{}, ErrAttendanceRecorded
		}
		if record.Attendance == status {
			return s.reservationViewTx(ctx, tx, workspace, booking, id)
		}
		state := record.CourtesyState
		if state != "none" {
			if status == "attended" {
				if state != "used" {
					var other int
					if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 AND id <> $3 AND courtesy_state IN ('held', 'used')`, workspace, record.ClientID, id).Scan(&other); err != nil {
						return GroupReservation{}, err
					}
					if other > 0 {
						return GroupReservation{}, ErrCourtesyConflict
					}
					state = "used"
				}
			} else if state == "held" || state == "used" {
				state = "released"
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_reservations SET attendance = $1, courtesy_state = $2 WHERE workspace_id = $3 AND booking_id = $4 AND id = $5`, status, state, workspace, booking, id); err != nil {
			if isUniqueViolation(err) {
				return GroupReservation{}, ErrCourtesyConflict
			}
			return GroupReservation{}, err
		}
		var actorValue any
		if actor.UserID != 0 {
			actorValue = actor.UserID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO scheduling_attendance_events (workspace_id, reservation_id, status, reason, actor_user_id, request_key, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`, workspace, id, status, reason, actorValue, key, s.clock().Format(time.RFC3339Nano)); err != nil {
			if isUniqueViolation(err) {
				return GroupReservation{}, ErrIdempotencyConflict
			}
			return GroupReservation{}, err
		}
		if err := touchGroupSessionVersionTx(ctx, tx, workspace, booking); err != nil {
			return GroupReservation{}, err
		}
		if err := s.refreshReservation(ctx, tx, workspace, int64(id), false); err != nil {
			return GroupReservation{}, err
		}
		return s.reservationViewTx(ctx, tx, workspace, booking, id)
	})
}

func (s *Service) RecordGroupAttendance(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID, status, requestKey string) (GroupReservation, error) {
	return s.attendanceTransaction(ctx, actor, workspace, booking, id, status, "", requestKey, "", false, "")
}

func (s *Service) CorrectGroupAttendance(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID, status, reason, requestKey, expectedEventID string) (GroupReservation, error) {
	return s.attendanceTransaction(ctx, actor, workspace, booking, id, status, reason, requestKey, expectedEventID, true, "")
}

func courtesyStatusWithoutSource(ctx context.Context, q queryRower, workspace identity.WorkspaceID, clientID clients.ClientID) (CourtesyStatus, error) {
	result := CourtesyStatus{Status: "available"}
	var state string
	err := q.QueryRowContext(ctx, `SELECT courtesy_state FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 AND courtesy_state IN ('held', 'used') ORDER BY id LIMIT 1`, workspace, clientID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if state == "used" {
		result.Status = "used"
	} else {
		result.Status = "reserved"
	}
	return result, nil
}

func courtesyStatusQuery(ctx context.Context, q queryRower, workspace identity.WorkspaceID, clientID clients.ClientID) (CourtesyStatus, error) {
	result := CourtesyStatus{Status: "available"}
	var id int64
	var booking BookingID
	var state string
	err := q.QueryRowContext(ctx, `SELECT id, booking_id, courtesy_state FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 AND courtesy_state IN ('held', 'used') ORDER BY id LIMIT 1`, workspace, clientID).Scan(&id, &booking, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if state == "used" {
		result.Status = "used"
	} else {
		result.Status = "reserved"
	}
	result.BookingID = booking.String()
	result.ReservationID = GroupReservationID(id).String()
	return result, nil
}

func (s *Service) ClientCourtesyStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID) (CourtesyStatus, error) {
	if clientID <= 0 {
		return CourtesyStatus{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CourtesyStatus{}, err
	}
	defer tx.Rollback()
	if err := s.requireGroupFeaturesTx(ctx, tx, workspace); err != nil {
		return CourtesyStatus{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return CourtesyStatus{}, err
	}
	attrs, found, err := clientAccessTx(ctx, tx, workspace, clientID)
	if err != nil {
		return CourtesyStatus{}, err
	}
	if !found || !plan.Allows(attrs) {
		return CourtesyStatus{}, ErrNotFound
	}
	status, err := courtesyStatusQuery(ctx, tx, workspace, clientID)
	if err != nil {
		return CourtesyStatus{}, err
	}
	sourceAllowed := true
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, permission); err != nil {
			sourceAllowed = false
		}
	}
	if !sourceAllowed && status.Status != "available" {
		if boxed, err := courtesyStatusWithoutSource(ctx, tx, workspace, clientID); err == nil {
			status = boxed
		}
	}
	return status, tx.Commit()
}

func (s *Service) resolveCustomerClientTx(ctx context.Context, tx *sql.Tx, user identity.UserID, workspace identity.WorkspaceID) (clients.ClientID, error) {
	if err := s.requireGroupFeaturesTx(ctx, tx, workspace); err != nil {
		return 0, err
	}
	var clientID clients.ClientID
	err := tx.QueryRowContext(ctx, `SELECT g.client_id FROM customer_grants g JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id JOIN users u ON u.id = g.user_id WHERE g.workspace_id = $1 AND g.user_id = $2 AND g.accepted_at IS NOT NULL AND g.revoked_at IS NULL AND c.archived_at IS NULL AND c.email = g.email AND u.email = g.email AND u.email_verified_at IS NOT NULL ORDER BY g.created_at, g.token_hash LIMIT 1`, workspace, user).Scan(&clientID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, identity.ErrForbidden
	}
	if err != nil {
		return 0, err
	}
	return clientID, nil
}

func (s *Service) CustomerWorkspaces(ctx context.Context, user identity.UserID) ([]CustomerWorkspace, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT w.id, w.name FROM customer_grants g JOIN workspaces w ON w.id = g.workspace_id JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id JOIN users u ON u.id = g.user_id WHERE g.user_id = $1 AND g.accepted_at IS NOT NULL AND g.revoked_at IS NULL AND c.archived_at IS NULL AND c.email = g.email AND u.email = g.email AND u.email_verified_at IS NOT NULL ORDER BY w.name, w.id`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workspaces := []CustomerWorkspace{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		workspaces = append(workspaces, CustomerWorkspace{ID: strconv.FormatInt(id, 10), Name: name})
	}
	return workspaces, rows.Err()
}

func (s *Service) CustomerBookings(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID) (CustomerBookings, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CustomerBookings{}, err
	}
	defer tx.Rollback()
	clientID, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
	if err != nil {
		return CustomerBookings{}, err
	}
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return CustomerBookings{}, err
	}
	sessions := []CustomerSession{}
	rows, err := tx.QueryContext(ctx, `SELECT b.id, b.resource_id, r.name, COALESCE(e.name, ''), b.starts_at, b.ends_at, g.capacity, (SELECT COUNT(*) FROM scheduling_group_reservations c WHERE c.workspace_id = g.workspace_id AND c.booking_id = g.booking_id AND c.status = 'confirmed') FROM scheduling_group_sessions g JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id JOIN scheduling_resources r ON r.id = b.resource_id AND r.workspace_id = b.workspace_id LEFT JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id WHERE g.workspace_id = $1 AND b.status = 'group' ORDER BY b.starts_at, g.booking_id`, workspace)
	if err != nil {
		return CustomerBookings{}, err
	}
	for rows.Next() {
		var bookingID BookingID
		var resourceID ResourceID
		var session CustomerSession
		var start, end string
		if err := rows.Scan(&bookingID, &resourceID, &session.ResourceName, &session.EntryName, &start, &end, &session.Capacity, &session.Confirmed); err != nil {
			rows.Close()
			return CustomerBookings{}, err
		}
		startTime, err := time.Parse(bookingTimeLayout, start)
		if err != nil {
			rows.Close()
			return CustomerBookings{}, err
		}
		endTime, err := time.Parse(bookingTimeLayout, end)
		if err != nil {
			rows.Close()
			return CustomerBookings{}, err
		}
		session.ID = bookingID.String()
		session.ResourceID = resourceID.String()
		session.Start = startTime.UTC().Format(time.RFC3339)
		session.End = endTime.UTC().Format(time.RFC3339)
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CustomerBookings{}, err
	}
	rows.Close()
	reservations := []CustomerReservation{}
	booked := map[string]bool{}
	rows, err = tx.QueryContext(ctx, `SELECT id, booking_id, status, courtesy_state, attendance FROM scheduling_group_reservations WHERE workspace_id = $1 AND client_id = $2 ORDER BY id`, workspace, clientID)
	if err != nil {
		return CustomerBookings{}, err
	}
	for rows.Next() {
		var id int64
		var booking BookingID
		var reservation CustomerReservation
		if err := rows.Scan(&id, &booking, &reservation.Status, &reservation.CourtesyState, &reservation.Attendance); err != nil {
			rows.Close()
			return CustomerBookings{}, err
		}
		reservation.ID = GroupReservationID(id).String()
		reservation.BookingID = booking.String()
		reservation.Courtesy = reservation.CourtesyState != "none"
		if reservation.Status == "confirmed" {
			booked[reservation.BookingID] = true
		}
		reservations = append(reservations, reservation)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CustomerBookings{}, err
	}
	rows.Close()
	now := s.clock()
	visible := make([]CustomerSession, 0, len(sessions))
	for _, session := range sessions {
		start, err := time.Parse(time.RFC3339, session.Start)
		if err != nil {
			return CustomerBookings{}, err
		}
		if start.After(now) || booked[session.ID] {
			visible = append(visible, session)
		}
	}
	return CustomerBookings{TimeZone: zone, Sessions: visible, Reservations: reservations}, tx.Commit()
}

func (s *Service) CustomerCourtesy(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID) (CourtesyStatus, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CourtesyStatus{}, err
	}
	defer tx.Rollback()
	clientID, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
	if err != nil {
		return CourtesyStatus{}, err
	}
	status, err := courtesyStatusQuery(ctx, tx, workspace, clientID)
	if err != nil {
		return CourtesyStatus{}, err
	}
	return status, tx.Commit()
}

func (s *Service) CustomerReserve(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID, booking BookingID, courtesy bool, requestKey string) (GroupReservation, error) {
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		clientID, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
		if err != nil {
			return GroupReservation{}, err
		}
		return s.reserveTx(ctx, tx, workspace, booking, clientID, courtesy, requestKey, true)
	})
}

func (s *Service) CustomerCancel(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID, requestKey string) (GroupReservation, error) {
	if _, err := validRequestKey(requestKey); err != nil {
		return GroupReservation{}, err
	}
	return s.withSerializableTx(ctx, func(tx *sql.Tx) (GroupReservation, error) {
		clientID, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
		if err != nil {
			return GroupReservation{}, err
		}
		return s.cancelTx(ctx, tx, workspace, booking, id, clientID, true)
	})
}

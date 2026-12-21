package catalogclients

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type FollowUpScheduleRequest struct {
	EventType string
	EventID   int64
	Purpose   string
	Channel   string
	Template  string
	Confirmed bool
}

type complimentaryFollowUpState struct {
	ReservationID      int64
	BookingID          int64
	ClientID           clients.ClientID
	ReservationStatus  string
	CourtesyState      string
	Attendance         string
	BookingStatus      string
	ResourceID         int64
	StartsAt           string
	ResourceName       string
	TimeZone           string
	EventLabel         string
	AttendanceEventID  int64
	AttendanceStatus   string
	AttendanceRecorded time.Time
	EventVersion       string
	ScheduledAt        time.Time
	Eligible           bool
	Reason             string
}

func (s *Service) loadComplimentaryFollowUpStateTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reservationID int64) (complimentaryFollowUpState, error) {
	var state complimentaryFollowUpState
	var attendanceCreated string
	err := tx.QueryRowContext(ctx, `SELECT r.id, r.booking_id, r.client_id, r.status, r.courtesy_state, r.attendance,
		b.status, b.resource_id, b.starts_at, r2.name, w.time_zone, COALESCE(e.name, ''),
		COALESCE(ae.id, 0), COALESCE(ae.status, ''), COALESCE(ae.created_at, '')
		FROM scheduling_group_reservations r
		JOIN scheduling_bookings b ON b.id = r.booking_id AND b.workspace_id = r.workspace_id
		JOIN scheduling_resources r2 ON r2.id = b.resource_id AND r2.workspace_id = b.workspace_id
		JOIN workspaces w ON w.id = r.workspace_id
		LEFT JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id
		LEFT JOIN scheduling_attendance_events ae ON ae.id = (SELECT MAX(a.id) FROM scheduling_attendance_events a WHERE a.workspace_id = r.workspace_id AND a.reservation_id = r.id)
		WHERE r.workspace_id = $1 AND r.id = $2`, workspace, reservationID).Scan(
		&state.ReservationID, &state.BookingID, &state.ClientID, &state.ReservationStatus, &state.CourtesyState, &state.Attendance,
		&state.BookingStatus, &state.ResourceID, &state.StartsAt, &state.ResourceName, &state.TimeZone, &state.EventLabel,
		&state.AttendanceEventID, &state.AttendanceStatus, &attendanceCreated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return complimentaryFollowUpState{}, clients.ErrNotFound
	}
	if err != nil {
		return complimentaryFollowUpState{}, err
	}
	if state.EventLabel == "" {
		state.EventLabel = state.ResourceName
	}
	state.EventVersion = fmt.Sprintf("%d:%d:%d:%s", state.AttendanceEventID, state.BookingID, state.ResourceID, state.StartsAt)
	if attendanceCreated != "" && state.AttendanceEventID > 0 {
		recorded, parseErr := time.Parse(time.RFC3339Nano, attendanceCreated)
		if parseErr != nil {
			return complimentaryFollowUpState{}, parseErr
		}
		state.AttendanceRecorded = recorded.UTC()
		state.ScheduledAt = recorded.UTC().Add(24 * time.Hour)
	}
	switch {
	case state.ReservationStatus != "confirmed":
		if state.ReservationStatus == "cancelled" {
			state.Reason = "booking-canceled"
		} else {
			state.Reason = "source-changed"
		}
	case state.AttendanceEventID == 0 || state.Attendance != "attended" || state.AttendanceStatus != "attended":
		state.Reason = "attendance-changed"
	case state.CourtesyState != "used":
		state.Reason = "courtesy-ineligible"
	case state.BookingStatus != "group":
		state.Reason = "booking-changed"
	}
	state.Eligible = state.Reason == ""
	return state, nil
}

func (s *Service) admitComplimentaryFollowUpTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, clientID clients.ClientID, eventID int64) (clients.FollowUpSource, error) {
	if err := s.requireFollowUpFeaturesTx(ctx, tx, workspace); err != nil {
		return clients.FollowUpSource{}, err
	}
	state, err := s.loadComplimentaryFollowUpStateTx(ctx, tx, workspace, eventID)
	if errors.Is(err, clients.ErrNotFound) {
		return clients.FollowUpSource{}, clients.ErrNotFound
	}
	if err != nil {
		return clients.FollowUpSource{}, err
	}
	if state.ClientID != clientID {
		return clients.FollowUpSource{}, clients.ErrNotFound
	}
	if !state.Eligible {
		return clients.FollowUpSource{}, &clients.FollowUpBlockedError{Reason: state.Reason}
	}
	return clients.FollowUpSource{EventVersion: state.EventVersion, BookingID: state.BookingID, EventLabel: state.EventLabel, ScheduledAt: state.ScheduledAt}, nil
}

func (s *Service) loadComplimentaryFollowUpEventsTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, clientID clients.ClientID) ([]clients.FollowUpEvent, error) {
	// Context reads run in a read-only transaction, so they cannot take the
	// managed-feature admission lock used by write paths.
	for _, feature := range []string{"catalog", "clients"} {
		available, err := s.auth.FeatureAvailableReadTx(ctx, tx, workspace, feature)
		if err != nil {
			return nil, err
		}
		if !available {
			return nil, identity.ErrForbidden
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id FROM scheduling_group_reservations r
		JOIN scheduling_bookings b ON b.id = r.booking_id AND b.workspace_id = r.workspace_id
		WHERE r.workspace_id = $1 AND r.client_id = $2 AND r.courtesy_state = 'used' AND r.attendance = 'attended' AND r.status = 'confirmed'
		ORDER BY b.starts_at DESC, r.id DESC LIMIT 50`, workspace, clientID)
	if err != nil {
		return nil, err
	}
	var reservationIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		reservationIDs = append(reservationIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	events := make([]clients.FollowUpEvent, 0, len(reservationIDs))
	for _, reservationID := range reservationIDs {
		state, err := s.loadComplimentaryFollowUpStateTx(ctx, tx, workspace, reservationID)
		if errors.Is(err, clients.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !state.Eligible {
			continue
		}
		events = append(events, clients.FollowUpEvent{
			EventType: clients.FollowUpEventComplimentaryAttendance, EventID: state.ReservationID, EventVersion: state.EventVersion,
			BookingID: state.BookingID, EventLabel: state.EventLabel, StartsAt: state.StartsAt, TimeZone: state.TimeZone,
			AttendanceRecordedAt: state.AttendanceRecorded, ScheduledAt: state.ScheduledAt,
		})
	}
	return events, nil
}

// FollowUpContext builds the review and status context for complimentary
// attendance follow-ups.
func (s *Service) FollowUpContext(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID) (clients.FollowUpContext, error) {
	if s.emailDispatch == nil {
		return clients.FollowUpContext{}, clients.ErrFollowUpUnavailable
	}
	return s.emailDispatch.FollowUpContext(ctx, actor, workspace, clientID, s.loadComplimentaryFollowUpEventsTx)
}

// ScheduleFollowUp validates the complimentary attendance event inside the
// serialized clients transaction and queues one consent-aware dispatch.
func (s *Service) ScheduleFollowUp(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID, request FollowUpScheduleRequest, audit identity.AuditContext) (clients.FollowUp, bool, error) {
	if s.emailDispatch == nil {
		return clients.FollowUp{}, false, clients.ErrFollowUpUnavailable
	}
	input := clients.FollowUpScheduleInput{
		EventType: request.EventType, EventID: request.EventID, Purpose: request.Purpose,
		Channel: request.Channel, Template: request.Template, Confirmed: request.Confirmed,
		Admit: func(ctx context.Context, tx *sql.Tx) (clients.FollowUpSource, error) {
			return s.admitComplimentaryFollowUpTx(ctx, tx, workspace, clientID, request.EventID)
		},
	}
	return s.emailDispatch.ScheduleFollowUp(ctx, actor, workspace, clientID, input, audit)
}

func (s *Service) CancelFollowUp(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID, followUpID int64, audit identity.AuditContext) (clients.FollowUp, error) {
	if s.emailDispatch == nil {
		return clients.FollowUp{}, clients.ErrFollowUpUnavailable
	}
	return s.emailDispatch.CancelFollowUp(ctx, actor, workspace, clientID, followUpID, audit)
}

func (s *Service) FollowUpSettings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (clients.FollowUpSettingsView, error) {
	if s.emailDispatch == nil {
		return clients.FollowUpSettingsView{}, clients.ErrFollowUpUnavailable
	}
	return s.emailDispatch.FollowUpSettings(ctx, actor, workspace)
}

func (s *Service) SaveFollowUpSettings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input clients.FollowUpSettingsInput, audit identity.AuditContext) (clients.FollowUpSettingsView, error) {
	if s.emailDispatch == nil {
		return clients.FollowUpSettingsView{}, clients.ErrFollowUpUnavailable
	}
	return s.emailDispatch.SaveFollowUpSettings(ctx, actor, workspace, input, audit)
}

// CheckFollowUpSourceTx verifies the authoritative attendance event at send
// time, before any provider call.
func (s *Service) CheckFollowUpSourceTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, eventType string, eventID int64, eventVersion string) error {
	if eventType != clients.FollowUpEventComplimentaryAttendance {
		return fmt.Errorf("%w: follow-up-unavailable", clients.ErrEmailDispatchSuppressed)
	}
	if err := s.requireFollowUpFeaturesTx(ctx, tx, workspace); err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return fmt.Errorf("%w: source-unavailable", clients.ErrEmailDispatchSuppressed)
		}
		return err
	}
	state, err := s.loadComplimentaryFollowUpStateTx(ctx, tx, workspace, eventID)
	if errors.Is(err, clients.ErrNotFound) {
		return fmt.Errorf("%w: source-unavailable", clients.ErrEmailDispatchSuppressed)
	}
	if err != nil {
		return err
	}
	if !state.Eligible {
		return fmt.Errorf("%w: %s", clients.ErrEmailDispatchSuppressed, state.Reason)
	}
	if state.EventVersion != eventVersion {
		return fmt.Errorf("%w: booking-changed", clients.ErrEmailDispatchSuppressed)
	}
	return nil
}

func (s *Service) refreshFollowUpReservationTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reservationID int64) error {
	if s.emailDispatch == nil {
		return nil
	}
	state, err := s.loadComplimentaryFollowUpStateTx(ctx, tx, workspace, reservationID)
	if errors.Is(err, clients.ErrNotFound) {
		return s.emailDispatch.ReconcileFollowUpSourceTx(ctx, tx, workspace, clients.FollowUpEventComplimentaryAttendance, reservationID, "", false, "source-unavailable")
	}
	if err != nil {
		return err
	}
	return s.emailDispatch.ReconcileFollowUpSourceTx(ctx, tx, workspace, clients.FollowUpEventComplimentaryAttendance, reservationID, state.EventVersion, state.Eligible, state.Reason)
}

func (s *Service) requireFollowUpFeaturesTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) error {
	for _, feature := range []string{"catalog", "clients"} {
		if err := s.requireFeatureInTx(ctx, tx, workspace, feature); err != nil {
			return err
		}
	}
	return nil
}

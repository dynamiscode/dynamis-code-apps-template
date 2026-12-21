package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	catalogmodel "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	schedulingmodel "example.com/dynamis-code/apps-template/internal/scheduling/model"
)

type Service struct {
	db                         *sql.DB
	auth                       *identity.Service
	refreshReminder            func(context.Context, *sql.Tx, identity.WorkspaceID, BookingID, bool) error
	refreshReservationReminder func(context.Context, *sql.Tx, identity.WorkspaceID, int64, bool) error
	now                        func() time.Time
}

func NewService(db *sql.DB, auth *identity.Service) *Service {
	return &Service{db: db, auth: auth, now: time.Now}
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) SetReminderRefresher(refresh func(context.Context, *sql.Tx, identity.WorkspaceID, BookingID, bool) error) {
	s.refreshReminder = refresh
}

func (s *Service) SetReservationReminderRefresher(refresh func(context.Context, *sql.Tx, identity.WorkspaceID, int64, bool) error) {
	s.refreshReservationReminder = refresh
}

func (s *Service) refreshReservation(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reservation int64, force bool) error {
	if s.refreshReservationReminder == nil {
		return nil
	}
	return s.refreshReservationReminder(ctx, tx, workspace, reservation, force)
}

func (s *Service) refresh(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, force bool) error {
	if s.refreshReminder == nil {
		return nil
	}
	return s.refreshReminder(ctx, tx, workspace, booking, force)
}
func (s *Service) requireFeatureInTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, feature string) error {
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrForbidden
	}
	return nil
}

var (
	ErrNoDuration        = errors.New("catalog entry has no duration")
	ErrOverlap           = errors.New("booking overlaps another booking")
	ErrOutsideHours      = errors.New("booking is outside working hours")
	ErrInvalidTransition = errors.New("invalid booking transition")
	ErrInvalidInput      = schedulingmodel.ErrInvalidInput
	ErrNotFound          = schedulingmodel.ErrNotFound
)

type BookingStatus string

const (
	BookingBooked    BookingStatus = "booked"
	BookingDone      BookingStatus = "done"
	BookingCancelled BookingStatus = "cancelled"
	BookingNoShow    BookingStatus = "no-show"
)

func EvaluateBookingTransition(from, to BookingStatus) (BookingStatus, error) {
	if from != BookingBooked || (to != BookingDone && to != BookingCancelled && to != BookingNoShow) {
		return from, ErrInvalidTransition
	}
	return to, nil
}

type BookingID int64

func (v BookingID) String() string               { return id.EncodeKey(id.TypeSchedulingBooking, int64(v)) }
func (v BookingID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseBookingID(value string) BookingID {
	key, _ := id.DecodeKey(id.TypeSchedulingBooking, value)
	return BookingID(key)
}

type Booking struct {
	ID         BookingID                  `json:"id"`
	ResourceID schedulingmodel.ResourceID `json:"resourceId"`
	EntryID    catalogmodel.EntryID       `json:"entryId,omitempty"`
	EntryName  string                     `json:"entryName,omitempty"`
	Start      time.Time                  `json:"start"`
	End        time.Time                  `json:"end"`
	Status     BookingStatus              `json:"status"`
}

const bookingTimeLayout = "2006-01-02T15:04:05.000000000Z"

type ResourceID = schedulingmodel.ResourceID

func EntryInUse(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry int64) (bool, error) {
	var used bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scheduling_bookings WHERE workspace_id = $1 AND entry_id = $2)`, workspace, entry).Scan(&used)
	return used, err
}

func (s *Service) Schedule(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID) ([]Booking, string, error) {
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "bookings:read"); err != nil {
		return nil, "", err
	}
	if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, "scheduling_resources:read"); err != nil {
		return nil, "", err
	}
	_, catalogErr := s.auth.AuthorizePrincipal(ctx, actor, workspace, "catalog_entries:read")
	var zone string
	if err := s.db.QueryRowContext(ctx, `SELECT w.time_zone FROM workspaces w JOIN scheduling_resources r ON r.workspace_id = w.id WHERE w.id = $1 AND r.id = $2`, workspace, resource).Scan(&zone); errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	} else if err != nil {
		return nil, "", err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.entry_id, e.name, b.starts_at, b.ends_at, b.status FROM scheduling_bookings b JOIN catalog_entries e ON e.id = b.entry_id WHERE b.workspace_id = $1 AND b.resource_id = $2 ORDER BY b.starts_at, b.id`, workspace, resource)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	bookings := []Booking{}
	for rows.Next() {
		var b Booking
		var start, end string
		b.ResourceID = resource
		if err := rows.Scan(&b.ID, &b.EntryID, &b.EntryName, &start, &end, &b.Status); err != nil {
			return nil, "", err
		}
		if catalogErr != nil {
			b.EntryID, b.EntryName = 0, ""
		}
		b.Start, err = time.Parse(bookingTimeLayout, start)
		if err != nil {
			return nil, "", err
		}
		b.End, err = time.Parse(bookingTimeLayout, end)
		if err != nil {
			return nil, "", err
		}
		b.Start, b.End = b.Start.In(location), b.End.In(location)
		bookings = append(bookings, b)
	}
	return bookings, zone, rows.Err()
}

type NextBooking struct {
	Booking
	ResourceName    string
	EngagementLabel string
}

func (s *Service) NextBooking(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, now time.Time) (*NextBooking, error) {
	for _, permission := range []identity.Permission{"bookings:read", "scheduling_resources:read"} {
		if _, err := s.auth.AuthorizePrincipal(ctx, actor, workspace, permission); err != nil {
			return nil, err
		}
	}
	available, err := s.auth.FeatureAvailable(ctx, workspace, "catalog")
	if err != nil {
		return nil, err
	}
	if !available {
		return nil, identity.ErrForbidden
	}
	_, catalogErr := s.auth.AuthorizePrincipal(ctx, actor, workspace, "catalog_entries:read")
	var result NextBooking
	var start, end, zone string
	err = s.db.QueryRowContext(ctx, `SELECT b.id, b.resource_id, b.entry_id, e.name, b.starts_at, b.ends_at, r.name, w.time_zone
		FROM scheduling_bookings b
		JOIN scheduling_resources r ON r.id = b.resource_id AND r.workspace_id = b.workspace_id
		JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id
		JOIN workspaces w ON w.id = b.workspace_id
		WHERE b.workspace_id = $1 AND b.status = 'booked' AND b.starts_at >= $2
		ORDER BY b.starts_at, b.resource_id, b.id LIMIT 1`, workspace, now.UTC().Truncate(time.Minute).Format(bookingTimeLayout)).
		Scan(&result.ID, &result.ResourceID, &result.EntryID, &result.EntryName, &start, &end, &result.ResourceName, &zone)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return nil, err
	}
	result.Start, err = time.Parse(bookingTimeLayout, start)
	if err != nil {
		return nil, err
	}
	result.End, err = time.Parse(bookingTimeLayout, end)
	if err != nil {
		return nil, err
	}
	result.Start, result.End = result.Start.In(location), result.End.In(location)
	if catalogErr != nil {
		result.EntryID, result.EntryName = 0, ""
	}
	return &result, nil
}

func (s *Service) Book(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalogmodel.EntryID, start time.Time) (Booking, error) {
	return s.BookLinked(ctx, actor, workspace, resource, entry, start, 0, nil)
}

func (s *Service) BookLinked(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalogmodel.EntryID, start time.Time, link int64, validateLink func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int64) error) (Booking, error) {
	if link != 0 && validateLink == nil {
		return Booking{}, ErrInvalidInput
	}

	for attempt := 0; ; attempt++ {
		booking, err := s.book(ctx, actor, workspace, resource, entry, start, link, validateLink, 0, "")
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "40001" || attempt == 2 {
			return booking, err
		}
		if err := ctx.Err(); err != nil {
			return Booking{}, err
		}
	}
}

func (s *Service) book(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalogmodel.EntryID, start time.Time, link int64, validateLink func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int64) error, capacity int, expectedZone string) (Booking, error) {
	b := Booking{ResourceID: resource, EntryID: entry, Start: start.UTC(), Status: BookingBooked}
	if capacity > 0 {
		b.Status = "group"
	}
	if start.IsZero() {
		return Booking{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Booking{}, err
	}
	defer tx.Rollback()
	if err := s.requireFeatureInTx(ctx, tx, workspace, "catalog"); err != nil {
		return Booking{}, err
	}
	if capacity > 0 {
		if err := s.requireFeatureInTx(ctx, tx, workspace, "clients"); err != nil {
			return Booking{}, err
		}
	}
	for _, permission := range []identity.Permission{"bookings:create", "bookings:read", "working_hours:read", "scheduling_resources:read", "catalog_entries:read"} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, permission); err != nil {
			return Booking{}, err
		}
	}
	if link != 0 && validateLink != nil {
		if err := validateLink(ctx, tx, actor, workspace, link); err != nil {
			return Booking{}, err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_resources SET name = name WHERE workspace_id = $1 AND id = $2`, workspace, resource)
	if err != nil {
		return Booking{}, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return Booking{}, err
	}
	if count == 0 {
		return Booking{}, ErrNotFound
	}
	var duration sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT name, duration_minutes FROM catalog_entries WHERE workspace_id = $1 AND id = $2 AND archived_at IS NULL`, workspace, entry).Scan(&b.EntryName, &duration); errors.Is(err, sql.ErrNoRows) {
		return Booking{}, ErrNotFound
	} else if err != nil {
		return Booking{}, err
	}
	if !duration.Valid {
		return Booking{}, ErrNoDuration
	}
	if duration.Int64 <= 0 {
		return Booking{}, ErrInvalidInput
	}
	if duration.Int64 > math.MaxInt64/int64(time.Minute) {
		return Booking{}, ErrOutsideHours
	}
	b.End = b.Start.Add(time.Duration(duration.Int64) * time.Minute)
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return Booking{}, err
	}
	if expectedZone != "" && expectedZone != zone {
		return Booking{}, ErrInvalidInput
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return Booking{}, err
	}
	localStart, localEnd, sameDay := workingHoursBounds(b.Start, b.End, location)
	if !sameDay {
		return Booking{}, ErrOutsideHours
	}
	var within bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scheduling_working_hours WHERE resource_id = $1 AND weekday = $2 AND start_time || ':00.000000000' <= $3 AND end_time || ':00.000000000' >= $4)`, resource, int(localStart.Weekday()), localStart.Format("15:04:05.000000000"), localEnd.Format("15:04:05.000000000")).Scan(&within); err != nil {
		return Booking{}, err
	}
	if !within {
		return Booking{}, ErrOutsideHours
	}
	var overlap bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scheduling_bookings WHERE workspace_id = $1 AND resource_id = $2 AND status IN ('booked', 'done', 'group') AND starts_at < $3 AND ends_at > $4)`, workspace, resource, b.End.Format(bookingTimeLayout), b.Start.Format(bookingTimeLayout)).Scan(&overlap); err != nil {
		return Booking{}, err
	}
	if overlap {
		return Booking{}, ErrOverlap
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, 0)) RETURNING id`, workspace, resource, entry, b.Start.Format(bookingTimeLayout), b.End.Format(bookingTimeLayout), b.Status, link).Scan(&b.ID); err != nil {
		return Booking{}, err
	}

	if capacity > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES ($1, $2, $3)`, b.ID, workspace, capacity); err != nil {
			return Booking{}, err
		}
	} else if err := s.refresh(ctx, tx, workspace, b.ID, false); err != nil {
		return Booking{}, err
	}
	if err := tx.Commit(); err != nil {
		return Booking{}, err
	}
	return b, nil
}

func (s *Service) SetBookingStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, booking BookingID, target BookingStatus) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.requireFeatureInTx(ctx, tx, workspace, "catalog"); err != nil {
		return err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "bookings:update"); err != nil {
		return err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "scheduling_resources:read"); err != nil {
		return err
	}
	var current BookingStatus
	if err := tx.QueryRowContext(ctx, `SELECT status FROM scheduling_bookings WHERE workspace_id = $1 AND resource_id = $2 AND id = $3`, workspace, resource, booking).Scan(&current); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if _, err := EvaluateBookingTransition(current, target); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE scheduling_bookings SET status = $1 WHERE workspace_id = $2 AND resource_id = $3 AND id = $4 AND status = $5`, target, workspace, resource, booking, current)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrInvalidTransition
	}
	if err := s.refresh(ctx, tx, workspace, booking, false); err != nil {
		return err
	}
	return tx.Commit()
}

func workingHoursBounds(start, end time.Time, location *time.Location) (time.Time, time.Time, bool) {
	first := start.In(location)
	min, max := first, first
	check := func(t time.Time) bool {
		local := t.In(location)
		if local.Year() != first.Year() || local.YearDay() != first.YearDay() {
			return false
		}
		clock := local.Format("15:04:05.000000000")
		if clock < min.Format("15:04:05.000000000") {
			min = local
		}
		if clock > max.Format("15:04:05.000000000") {
			max = local
		}
		return true
	}
	for cursor := start; ; {
		_, boundary := cursor.In(location).ZoneBounds()
		if boundary.IsZero() || boundary.After(end) {
			break
		}
		if !check(boundary.Add(-time.Nanosecond)) || !check(boundary) {
			return min, max, false
		}
		cursor = boundary
	}
	valid := check(end)
	return min, max, valid
}

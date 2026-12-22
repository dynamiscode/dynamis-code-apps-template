package scheduling

import (
	"context"
	"database/sql"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/mail"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type BookingID = bookingcatalog.BookingID
type BookingStatus = bookingcatalog.BookingStatus
type BookingMove = bookingcatalog.BookingMove

var (
	ErrNoDuration        = bookingcatalog.ErrNoDuration
	ErrOverlap           = bookingcatalog.ErrOverlap
	ErrOutsideHours      = bookingcatalog.ErrOutsideHours
	ErrInvalidTransition = bookingcatalog.ErrInvalidTransition
)

const (
	BookingBooked    = bookingcatalog.BookingBooked
	BookingDone      = bookingcatalog.BookingDone
	BookingCancelled = bookingcatalog.BookingCancelled
	BookingNoShow    = bookingcatalog.BookingNoShow
)

func EvaluateBookingTransition(from, to BookingStatus) (BookingStatus, error) {
	return bookingcatalog.EvaluateBookingTransition(from, to)
}

type catalogTestAdapter struct {
	*bookingcatalog.Service
	clients *catalogclients.Service
}

func (s *Service) catalogTestAdapter() catalogTestAdapter {
	bookings := bookingcatalog.NewService(s.db, s.auth)
	composite := catalogclients.NewService(s.db, s.auth, bookings)
	return catalogTestAdapter{Service: bookings, clients: composite}
}

func (s *Service) Book(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalog.EntryID, start time.Time) (bookingcatalog.Booking, error) {
	return s.catalogTestAdapter().Service.Book(ctx, actor, workspace, resource, entry, start)
}

func (s *Service) BookWithEngagement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, entry catalog.EntryID, start time.Time, link *engagement.ID) (catalogclients.Booking, error) {
	return s.catalogTestAdapter().clients.BookWithEngagement(ctx, actor, workspace, resource, entry, start, link)
}

func (s *Service) Schedule(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID) ([]catalogclients.Booking, string, error) {
	return s.catalogTestAdapter().clients.Schedule(ctx, actor, workspace, resource)
}

func (s *Service) SetBookingStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, booking BookingID, status BookingStatus) error {
	return s.catalogTestAdapter().Service.SetBookingStatus(ctx, actor, workspace, resource, booking, status)
}

func (s *Service) MoveBooking(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, booking BookingID, start time.Time) error {
	return s.catalogTestAdapter().Service.MoveBooking(ctx, actor, workspace, resource, booking, start)
}

func (s *Service) BookingHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID, booking BookingID) ([]BookingMove, error) {
	return s.catalogTestAdapter().Service.BookingHistory(ctx, actor, workspace, resource, booking)
}

func (s *Service) SetEngagement(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, link *engagement.ID) error {
	return s.catalogTestAdapter().clients.SetEngagement(ctx, actor, workspace, booking, link)
}

func (s *Service) EngagementOptions(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]catalogclients.EngagementOption, error) {
	return s.catalogTestAdapter().clients.EngagementOptions(ctx, actor, workspace)
}

func (s *Service) SetReminderAuthority(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, user identity.UserID, token identity.APITokenID) error {
	return s.catalogTestAdapter().clients.SetReminderAuthority(ctx, actor, workspace, user, token)
}

func (s *Service) ReconcileReminders(ctx context.Context) error {
	return s.catalogTestAdapter().clients.ReconcileReminders(ctx)
}

func (s *Service) RefreshClientRemindersTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, client clients.ClientID) error {
	return s.catalogTestAdapter().clients.RefreshClientRemindersTx(ctx, tx, workspace, client)
}

var testReminderDispatch *clients.Service

func (s *Service) ReminderHandler(sender mail.Sender) jobs.Handler {
	composite := s.catalogTestAdapter().clients
	if testReminderDispatch != nil {
		composite.SetEmailDispatch(testReminderDispatch)
	}
	return composite.ReminderHandler(sender)
}

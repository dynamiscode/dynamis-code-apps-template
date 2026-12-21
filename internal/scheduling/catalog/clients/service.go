package catalogclients

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type Service struct {
	*bookingcatalog.Service
	db            *sql.DB
	auth          *identity.Service
	emailDispatch *clients.Service
}

// SetEmailDispatch connects reminder delivery to the shared client email
// dispatch boundary. Without it reminders fail closed.
func (s *Service) SetEmailDispatch(dispatch *clients.Service) { s.emailDispatch = dispatch }

func NewService(db *sql.DB, auth *identity.Service, bookings *bookingcatalog.Service) *Service {
	service := &Service{db: db, auth: auth, Service: bookings}
	bookings.SetReminderRefresher(refreshReminder)
	bookings.SetReservationReminderRefresher(service.refreshGroupReservationReminder)
	return service
}

const bookingTimeLayout = "2006-01-02T15:04:05.000000000Z"

const BookingBooked = bookingcatalog.BookingBooked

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

package rootweb

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	catalogscheduling "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/web"
	"time"
)

func configureSchedulingUI(handler *web.Handler, bookings *catalogscheduling.Service, withClients *catalogclients.Service) {
	ui := web.SchedulingUI{}
	if bookings != nil {
		ui.BookingHistory = bookings.BookingHistory
		ui.SetBookingStatus = bookings.SetBookingStatus
		ui.MoveBooking = bookings.MoveBooking
		if withClients == nil {
			ui.Schedule = func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource scheduling.ResourceID) ([]web.SchedulingBooking, string, error) {
				bookings, zone, err := bookings.Schedule(ctx, actor, workspace, resource)
				return webBookings(bookings), zone, err
			}
			ui.Book = func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource scheduling.ResourceID, entry catalog.EntryID, start time.Time, link *engagement.ID) error {
				if link != nil {
					return catalogscheduling.ErrInvalidInput
				}
				_, err := bookings.Book(ctx, actor, workspace, resource, entry, start)
				return err
			}
		} else {
			ui.Schedule = func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource scheduling.ResourceID) ([]web.SchedulingBooking, string, error) {
				bookings, zone, err := withClients.Schedule(ctx, actor, workspace, resource)
				return webClientBookings(bookings), zone, err
			}
			ui.Book = func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource scheduling.ResourceID, entry catalog.EntryID, start time.Time, link *engagement.ID) error {
				_, err := withClients.BookWithEngagement(ctx, actor, workspace, resource, entry, start, link)
				return err
			}
			ui.EngagementOptions = func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]web.SchedulingEngagementOption, error) {
				options, err := withClients.EngagementOptions(ctx, actor, workspace)
				if err != nil {
					return nil, err
				}
				result := make([]web.SchedulingEngagementOption, 0, len(options))
				for _, option := range options {
					result = append(result, web.SchedulingEngagementOption{
						ID: option.ID, Label: option.Label,
						ClientURL: "/workspaces/" + workspace.String() + "/clients/" + option.ClientID.String(),
					})
				}
				return result, nil
			}
			ui.SetEngagement = withClients.SetEngagement
			ui.SetReminderAuthority = withClients.SetReminderAuthority
			ui.ReminderStatus = func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (web.ReminderAuthorityStatus, error) {
				status, err := withClients.ReminderStatus(ctx, actor, workspace)
				return web.ReminderAuthorityStatus{
					Configured: status.Configured, Enabled: status.Enabled, FailedDeliveries: status.FailedDeliveries,
				}, err
			}
		}
	}
	handler.ConfigureSchedulingUI(ui)
}

func webBookings(bookings []catalogscheduling.Booking) []web.SchedulingBooking {
	result := make([]web.SchedulingBooking, 0, len(bookings))
	for _, booking := range bookings {
		result = append(result, web.SchedulingBooking{
			ID: booking.ID, Start: booking.Start, End: booking.End,
			EntryName: booking.EntryName, Status: booking.Status,
		})
	}
	return result
}

func webClientBookings(bookings []catalogclients.Booking) []web.SchedulingBooking {
	result := make([]web.SchedulingBooking, 0, len(bookings))
	for _, booking := range bookings {
		result = append(result, web.SchedulingBooking{
			ID: booking.ID, Start: booking.Start, End: booking.End,
			EntryName: booking.EntryName, Status: booking.Status, EngagementID: booking.EngagementID,
		})
	}
	return result
}

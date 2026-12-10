package catalog

import (
	"context"

	httpcatalog "example.com/dynamis-code/apps-template/internal/httpapi/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type scheduleSource interface {
	Schedule(context.Context, identity.Principal, identity.WorkspaceID, bookingcatalog.ResourceID) ([]bookingcatalog.Booking, string, error)
}

func NewScheduleListAdapter(source scheduleSource) httpcatalog.ScheduleList {
	if source == nil {
		return nil
	}
	return httpcatalog.ScheduleListFunc(func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource bookingcatalog.ResourceID) ([]httpcatalog.ScheduleBooking, string, error) {
		bookings, zone, err := source.Schedule(ctx, actor, workspace, resource)
		if err != nil {
			return nil, "", err
		}
		result := make([]httpcatalog.ScheduleBooking, len(bookings))
		for i, booking := range bookings {
			result[i] = httpcatalog.ScheduleBooking{Booking: booking}
		}
		return result, zone, nil
	})
}

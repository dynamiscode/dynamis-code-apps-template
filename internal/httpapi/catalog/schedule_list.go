package catalog

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type ScheduleBooking struct {
	bookingcatalog.Booking
	EngagementID *string `json:"engagementId"`
}

type ScheduleList interface {
	Schedule(context.Context, identity.Principal, identity.WorkspaceID, bookingcatalog.ResourceID) ([]ScheduleBooking, string, error)
}

type ScheduleListFunc func(context.Context, identity.Principal, identity.WorkspaceID, bookingcatalog.ResourceID) ([]ScheduleBooking, string, error)

func (f ScheduleListFunc) Schedule(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource bookingcatalog.ResourceID) ([]ScheduleBooking, string, error) {
	return f(ctx, actor, workspace, resource)
}

package catalog

import (
	"context"
	"testing"

	httpcatalog "example.com/dynamis-code/apps-template/internal/httpapi/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type scheduleSourceStub struct {
	bookings []bookingcatalog.Booking
	zone     string
	err      error
}

func (s scheduleSourceStub) Schedule(context.Context, identity.Principal, identity.WorkspaceID, bookingcatalog.ResourceID) ([]bookingcatalog.Booking, string, error) {
	return s.bookings, s.zone, s.err
}

func TestCatalogScheduleListAdapterLeavesEngagementIDEmpty(t *testing.T) {
	booking := bookingcatalog.Booking{ID: 7, EntryName: "Consultation"}
	adapter := NewScheduleListAdapter(scheduleSourceStub{bookings: []bookingcatalog.Booking{booking}, zone: "Europe/London"})

	got, zone, err := adapter.Schedule(context.Background(), identity.Principal{}, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	if zone != "Europe/London" {
		t.Fatalf("zone = %q, want Europe/London", zone)
	}
	if len(got) != 1 || got[0].Booking != booking || got[0].EngagementID != nil {
		t.Fatalf("schedule list = %#v, want booking without engagement ID", got)
	}
	var _ httpcatalog.ScheduleList = adapter
}

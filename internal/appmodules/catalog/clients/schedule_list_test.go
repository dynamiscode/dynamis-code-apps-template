package clients

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/engagement"
	httpcatalog "example.com/dynamis-code/apps-template/internal/httpapi/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	schedulingclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

type compositeScheduleSourceStub struct {
	bookings []schedulingclients.Booking
	zone     string
	err      error
}

func (s compositeScheduleSourceStub) Schedule(context.Context, identity.Principal, identity.WorkspaceID, bookingcatalog.ResourceID) ([]schedulingclients.Booking, string, error) {
	return s.bookings, s.zone, s.err
}

func TestClientsCatalogScheduleListAdapterPreservesEngagementID(t *testing.T) {
	engagementID := engagement.ID(42)
	booking := bookingcatalog.Booking{ID: 7, EntryName: "Consultation"}
	adapter := NewScheduleListAdapter(compositeScheduleSourceStub{
		bookings: []schedulingclients.Booking{{Booking: booking, EngagementID: &engagementID}},
		zone:     "Europe/London",
	})

	got, zone, err := adapter.Schedule(context.Background(), identity.Principal{}, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	if zone != "Europe/London" {
		t.Fatalf("zone = %q, want Europe/London", zone)
	}
	if len(got) != 1 || got[0].Booking != booking || got[0].EngagementID == nil || *got[0].EngagementID != engagementID.String() {
		t.Fatalf("schedule list = %#v, want engagement ID %q", got, engagementID.String())
	}
	var _ httpcatalog.ScheduleList = adapter
}

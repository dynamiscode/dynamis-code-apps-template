package catalogclients

import (
	"testing"

	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestSchedulingBookingBatchUseCasesRegister(t *testing.T) {
	parents, err := (&Service{Service: &bookingcatalog.Service{}}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	batches, err := BatchUseCases(parents)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range append(parents, batches...) {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"scheduling_booking_bulk_create_v1", "scheduling_booking_bulk_move_v1",
		"scheduling_booking_status_bulk_set_v1", "scheduling_booking_engagement_bulk_set_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
}

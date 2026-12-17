package listviews

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestListViewsBatchUseCasesRegister(t *testing.T) {
	service, _, _ := newTestService(t)
	parents, err := service.UseCases(listprefs.NewService(service.db, service.driver, service.auth), nil)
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
	for _, id := range []string{"list_view_bulk_create_v1", "list_view_bulk_update_v1", "list_view_bulk_delete_v1"} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
}

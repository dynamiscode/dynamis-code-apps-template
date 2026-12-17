package managementinput

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestManagementBatchUseCasesRegister(t *testing.T) {
	parents, err := ManagedWorkspaceUseCases(&identity.Service{})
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
		"managed_grants_bulk_update_v1", "managed_limits_bulk_update_v1",
		"management_preset_bulk_create_v1", "management_preset_bulk_update_v1",
		"management_preset_bulk_delete_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
}

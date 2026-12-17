package files

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestFileBatchUseCasesRegister(t *testing.T) {
	parents, err := (&Service{}).UseCases()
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
		"files_bulk_create_v1", "files_upload_bulk_initiate_v1", "files_upload_bulk_complete_v1",
		"files_upload_bulk_cancel_v1", "files_upload_bulk_acknowledge_v1", "files_bulk_copy_v1",
		"files_version_bulk_upload_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
}

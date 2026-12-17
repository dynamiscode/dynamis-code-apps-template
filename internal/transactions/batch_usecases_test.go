package transactions

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestTransactionBatchUseCasesRegister(t *testing.T) {
	parents, err := (&Service{}).AssistantUseCases()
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
		"transactions_method_bulk_create_v1", "transactions_method_bulk_update_v1",
		"transactions_category_bulk_create_v1", "transactions_category_bulk_rename_v1",
		"transactions_category_bulk_archive_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
	for _, id := range []string{"transactions_create_bulk_v1", "transactions_void_bulk_v1"} {
		if _, ok := registry.Get(id); ok {
			t.Fatalf("approval-gated action %q must not have a batch", id)
		}
	}
}

package webhooks

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestWebhookBatchUseCasesRegister(t *testing.T) {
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
	for _, id := range []string{"webhook_bulk_create_v1", "webhook_bulk_delete_v1"} {
		descriptor, ok := registry.Get(id)
		if !ok {
			t.Fatalf("missing batch %q", id)
		}
		parent, _ := registry.Get(descriptor.Batch.Action)
		if parent == nil || descriptor.Classification != parent.Classification || descriptor.Risk != parent.Risk {
			t.Fatalf("batch %q does not inherit parent metadata", id)
		}
	}
	if _, ok := registry.Get("webhook_secret_bulk_rotate_v1"); ok {
		t.Fatal("credential rotation must not have a batch")
	}
}

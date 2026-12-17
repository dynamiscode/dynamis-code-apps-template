package engagement

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestEngagementBatchUseCasesRegister(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	parents := make([]*usecases.Descriptor, 0, 32)
	for _, source := range []func() ([]*usecases.Descriptor, error){f.service.UseCases, f.service.AdditionalUseCases, f.service.ActionUseCases} {
		items, err := source()
		if err != nil {
			t.Fatal(err)
		}
		parents = append(parents, items...)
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
	expected := []string{
		"engagements_bulk_create_v1", "engagements_bulk_rename_v1", "engagements_notes_bulk_set_v1",
		"engagements_set_bulk_assignee_v1", "engagement_stages_bulk_create_v1",
		"engagement_stages_bulk_rename_v1", "engagement_stages_bulk_archive_v1",
	}
	for _, id := range expected {
		descriptor, ok := registry.Get(id)
		if !ok {
			t.Fatalf("missing batch %q", id)
		}
		parent, _ := registry.Get(descriptor.Batch.Action)
		if parent == nil || descriptor.Risk != parent.Risk || descriptor.Classification != parent.Classification ||
			len(descriptor.Permissions) != len(parent.Permissions) {
			t.Fatalf("batch %q does not inherit parent metadata", id)
		}
	}
	if _, ok := registry.Get("engagements_bulk_move_v1"); !ok {
		t.Fatal("existing bulk move batch was removed")
	}
}

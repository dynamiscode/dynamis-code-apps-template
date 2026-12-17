package workspaceai

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestWorkspaceAIBatchUseCasesRegister(t *testing.T) {
	f := newSQLiteFixture(t, true)
	parents, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	management, err := f.service.ManagementUseCases(&fakeProviders{}, &fakeCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	parents = append(parents, management...)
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
		"workspace_ai_provider_bulk_save_v1", "workspace_ai_provider_bulk_delete_v1",
		"workspace_ai_model_default_bulk_set_v1", "workspace_ai_model_enabled_bulk_set_v1",
		"workspace_ai_model_bulk_delete_v1", "workspace_ai_skills_bulk_update_v1",
		"workspace_ai_exceptions_bulk_update_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
}

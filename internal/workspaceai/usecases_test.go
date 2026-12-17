package workspaceai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/aicatalog"
	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func newWorkspaceAIKernel(t *testing.T, descriptors []*usecases.Descriptor, authorizer usecases.Authorizer) (*usecases.Registry, *usecases.Kernel) {
	t.Helper()
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, authorizer)
	if err != nil {
		t.Fatal(err)
	}
	return registry, kernel
}

func executeWorkspaceAI(t *testing.T, kernel *usecases.Kernel, id string, actor identity.Principal, workspaceID identity.WorkspaceID, input string) (usecases.Response, error) {
	t.Helper()
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: workspaceID,
		Input: json.RawMessage(input), RequestID: "req-ai",
	})
}

func TestSettingsUseCasesMaskSecretsAndEnforceOwner(t *testing.T) {
	f := newSQLiteFixture(t, true)
	descriptors, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(f.db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	registry, kernel := newWorkspaceAIKernel(t, descriptors, auth)
	for _, id := range []string{
		"workspace_ai_settings_get_v1", "workspace_ai_settings_update_v1", "workspace_ai_enable_v1", "workspace_ai_disable_v1",
		"workspace_ai_skills_get_v1", "workspace_ai_skills_update_v1", "workspace_ai_exceptions_get_v1",
		"workspace_ai_exceptions_update_v1", "workspace_ai_models_list_v1", "workspace_ai_model_default_set_v1",
		"workspace_ai_model_enabled_set_v1", "workspace_ai_model_delete_v1",
	} {
		descriptor, ok := registry.Get(id)
		if !ok {
			t.Fatalf("missing use case %s", id)
		}
		if descriptor.Risk == usecases.RiskRead && !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("secret-free read %s must be assistant-visible", id)
		}
		if descriptor.Risk == usecases.RiskWrite && descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("workspace AI write %s has no proposal and must stay user-only", id)
		}
	}

	initial, err := executeWorkspaceAI(t, kernel, "workspace_ai_settings_get_v1", f.owner, f.boot.WorkspaceID, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Data.(Settings).Configured {
		t.Fatal("new workspace unexpectedly configured")
	}

	updateInput := `{
		"revision": 0, "provider": "openai", "model": "gpt-one",
		"models": [{"provider": "openai", "model": "gpt-one"}],
		"workspaceMonthlyBudgetCents": 5000, "userMonthlyBudgetCents": 1000,
		"apiKey": "sk-secret-use-case-key"
	}`
	updated, err := executeWorkspaceAI(t, kernel, "workspace_ai_settings_update_v1", f.owner, f.boot.WorkspaceID, updateInput)
	if err != nil {
		t.Fatal(err)
	}
	settings := updated.Data.(Settings)
	if !settings.APIKeySet || !settings.Configured {
		t.Fatalf("updated settings = %+v", settings)
	}
	encoded, _ := json.Marshal(updated)
	if strings.Contains(string(encoded), "sk-secret-use-case-key") {
		t.Fatalf("use-case response leaked API key: %s", encoded)
	}

	enabled, err := executeWorkspaceAI(t, kernel, "workspace_ai_enable_v1", f.owner, f.boot.WorkspaceID,
		`{"revision":`+itoa(settings.Revision)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	if !enabled.Data.(Settings).SavedEnabled {
		t.Fatalf("enabled settings = %+v", enabled.Data)
	}

	admin := insertMemberPrincipal(t, f, "admin@example.com", identity.Admin)
	if _, err := executeWorkspaceAI(t, kernel, "workspace_ai_settings_get_v1", admin, f.boot.WorkspaceID, `{}`); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("admin settings read error = %v, want forbidden", err)
	}
	if _, err := executeWorkspaceAI(t, kernel, "workspace_ai_settings_update_v1", admin, f.boot.WorkspaceID, updateInput); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("admin settings update error = %v, want forbidden", err)
	}
	if _, err := executeWorkspaceAI(t, kernel, "workspace_ai_settings_update_v1", f.owner, f.boot.WorkspaceID, updateInput); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("stale settings update error = %v, want invalid input", err)
	}

	models, err := executeWorkspaceAI(t, kernel, "workspace_ai_models_list_v1", f.owner, f.boot.WorkspaceID, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(models.Data.(workspaceModelsUseCaseResult).Models) != 1 {
		t.Fatalf("models = %+v", models.Data)
	}
	defaults, err := executeWorkspaceAI(t, kernel, "workspace_ai_model_default_set_v1", f.owner, f.boot.WorkspaceID,
		`{"provider":"openai","model":"gpt-one"}`)
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Data.(workspaceModelsUseCaseResult).DefaultModel != "gpt-one" {
		t.Fatalf("model defaults = %+v", defaults.Data)
	}

	skills, err := executeWorkspaceAI(t, kernel, "workspace_ai_skills_get_v1", f.owner, f.boot.WorkspaceID, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	view := skills.Data.(SkillsView)
	updatedSkills, err := executeWorkspaceAI(t, kernel, "workspace_ai_skills_update_v1", f.owner, f.boot.WorkspaceID,
		`{"revision":`+itoa(view.Revision)+`,"skills":[{"id":"clients_overview","enabled":false}]}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, skill := range updatedSkills.Data.(SkillsView).Skills {
		if skill.ID == "clients_overview" && skill.Enabled {
			t.Fatal("disabled skill still enabled")
		}
	}

	exceptions, err := executeWorkspaceAI(t, kernel, "workspace_ai_exceptions_get_v1", f.owner, f.boot.WorkspaceID, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	exceptionsView := exceptions.Data.(ExceptionsView)
	f.service.SetUnrestrictedCatalog(exceptionCatalogTestTools)
	f.service.SetUnrestrictedCatalogFixture(true)
	updatedExceptions, err := executeWorkspaceAI(t, kernel, "workspace_ai_exceptions_update_v1", f.owner, f.boot.WorkspaceID,
		`{"revision":`+itoa(exceptionsView.Revision)+`,"catalogVersion":"`+exceptionsView.CatalogVersion+`","enabledActions":["clients_delete_v1"],"confirmed":true}`)
	if err != nil {
		t.Fatal(err)
	}
	enabledAction := false
	for _, action := range updatedExceptions.Data.(ExceptionsView).Actions {
		if action.Action == "clients_delete_v1" && action.Enabled {
			enabledAction = true
		}
	}
	if !enabledAction {
		t.Fatalf("exception action not enabled: %+v", updatedExceptions.Data)
	}
}

func itoa(value int64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

type fakeProviders struct {
	connections []aiproviders.Connection
	lastQueryID int64
	lastSave    aiproviders.SaveInput
	lastDelete  int64
}

func (f *fakeProviders) List(_ context.Context, workspaceID int64) ([]aiproviders.Connection, error) {
	f.lastQueryID = workspaceID
	return f.connections, nil
}

func (f *fakeProviders) Save(_ context.Context, workspaceID int64, input aiproviders.SaveInput) (aiproviders.Connection, error) {
	f.lastQueryID = workspaceID
	f.lastSave = input
	return aiproviders.Connection{ID: 7, Provider: input.Provider, Name: input.Name, APIKeySet: input.APIKey != ""}, nil
}

func (f *fakeProviders) Delete(_ context.Context, workspaceID, id int64, input aiproviders.DeleteInput) (aiproviders.DeleteResult, error) {
	f.lastQueryID = workspaceID
	f.lastDelete = id
	return aiproviders.DeleteResult{Deleted: true, AffectedModels: 1}, nil
}

type fakeCatalog struct {
	query      aicatalog.Query
	syncCalled bool
	pinID      int64
}

func (f *fakeCatalog) Status(context.Context) (aicatalog.State, error) {
	return aicatalog.State{Status: "ready"}, nil
}

func (f *fakeCatalog) List(_ context.Context, query aicatalog.Query) (aicatalog.Result, error) {
	f.query = query
	return aicatalog.Result{Total: 1, Models: []aicatalog.Model{{Provider: "openai", Model: "gpt-one"}}}, nil
}

func (f *fakeCatalog) Snapshots(context.Context) ([]aicatalog.Snapshot, error) {
	return []aicatalog.Snapshot{{ID: 3, Version: "v1"}}, nil
}

func (f *fakeCatalog) Sync(context.Context, string) (aicatalog.SyncResult, error) {
	f.syncCalled = true
	return aicatalog.SyncResult{SnapshotID: 4, ModelCount: 2}, nil
}

func (f *fakeCatalog) Pin(_ context.Context, snapshotID int64) error {
	f.pinID = snapshotID
	return nil
}

func TestManagementUseCasesProvidersCatalogAndOperatorClassification(t *testing.T) {
	f := newSQLiteFixture(t, true)
	providers := &fakeProviders{connections: []aiproviders.Connection{{
		ID: 1, Provider: "openai", Status: aiproviders.StatusValidated, AvailableModels: []string{"gpt-one"}, ModelsEnumerated: true,
	}}}
	catalog := &fakeCatalog{}
	descriptors, err := f.service.ManagementUseCases(providers, catalog)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(f.db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	registry, kernel := newWorkspaceAIKernel(t, descriptors, auth)
	for _, id := range []string{
		"workspace_ai_providers_list_v1", "workspace_ai_provider_save_v1", "workspace_ai_provider_delete_v1",
		"workspace_ai_catalog_get_v1", "operator_ai_catalog_action_v1",
	} {
		descriptor, ok := registry.Get(id)
		if !ok {
			t.Fatalf("missing use case %s", id)
		}
		wantAssistant := id == "workspace_ai_providers_list_v1" || id == "workspace_ai_catalog_get_v1"
		if descriptor.Supports(usecases.SurfaceAssistant) != wantAssistant {
			t.Fatalf("%s assistant surface = %v, want %v", id, descriptor.Supports(usecases.SurfaceAssistant), wantAssistant)
		}
	}

	list, err := executeWorkspaceAI(t, kernel, "workspace_ai_providers_list_v1", f.owner, f.boot.WorkspaceID, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Data.(providerListUseCaseResult).Connections) != 1 {
		t.Fatalf("providers list = %+v", list.Data)
	}
	saved, err := executeWorkspaceAI(t, kernel, "workspace_ai_provider_save_v1", f.owner, f.boot.WorkspaceID,
		`{"provider":"openai","name":"Primary","apiKey":"sk-provider-secret"}`)
	if err != nil {
		t.Fatal(err)
	}
	if providers.lastSave.APIKey != "sk-provider-secret" || !saved.Data.(providerSaveUseCaseResult).Saved.APIKeySet {
		t.Fatalf("provider save = %+v", saved.Data)
	}
	encoded, _ := json.Marshal(saved)
	if strings.Contains(string(encoded), "sk-provider-secret") {
		t.Fatalf("provider save response leaked secret: %s", encoded)
	}

	query, err := executeWorkspaceAI(t, kernel, "workspace_ai_catalog_get_v1", f.owner, f.boot.WorkspaceID,
		`{"provider":"openai","q":"gpt","limit":10}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.query.AllowedModels["openai"]) != 1 || catalog.query.AllowedModels["openai"][0] != "gpt-one" {
		t.Fatalf("catalog query = %+v", catalog.query)
	}
	if result := query.Data.(catalogGetUseCaseResult); result.Total != 1 || result.Status.Status != "ready" {
		t.Fatalf("catalog result = %+v", result)
	}

	operator, ok := registry.Get("operator_ai_catalog_action_v1")
	if !ok || operator.Scope != usecases.ScopePlatform || operator.Classification.Effective(true).Class != usecases.ActionClassOrdinary {
		t.Fatalf("operator descriptor = %+v", operator)
	}
	operatorInput := json.RawMessage(`{"action":"sync"}`)
	if _, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: "operator_ai_catalog_action_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalPrivateUIService, Input: operatorInput,
	}); err != nil {
		t.Fatal(err)
	}
	if !catalog.syncCalled {
		t.Fatal("operator sync did not call catalog sync")
	}
	if _, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: "operator_ai_catalog_action_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalPrivateUIService, Input: json.RawMessage(`{"action":"rollback","snapshotId":3}`),
	}); err != nil {
		t.Fatal(err)
	}
	if catalog.pinID != 3 {
		t.Fatalf("pinned snapshot = %d", catalog.pinID)
	}
	if _, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: "operator_ai_catalog_action_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalPrivateUIService, Input: json.RawMessage(`{"action":"bogus"}`),
	}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("bogus operator action error = %v", err)
	}
}

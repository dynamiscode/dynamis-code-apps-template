package portability

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestWorkspaceExportPrivateUIRouteMetadata(t *testing.T) {
	service := &Service{identity: &identity.Service{}}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	bindings := map[string]usecases.RouteBinding{}
	for _, descriptor := range descriptors {
		for _, binding := range descriptor.Routes() {
			if binding.Surface == usecases.SurfacePrivateUI {
				bindings[binding.Method+" "+binding.Path] = binding
			}
		}
	}
	if _, ok := bindings[http.MethodGet+" /_internal/ui/v1/workspaces/{workspaceId}/settings/export"]; !ok {
		t.Fatal("missing private UI export settings binding")
	}
	download, ok := bindings[http.MethodGet+" /_internal/ui/v1/workspaces/{workspaceId}/settings/export/download"]
	if !ok {
		t.Fatal("missing private UI export download binding")
	}
	if download.ResponseHeaders["Cache-Control"] != "no-store" ||
		download.ResponseHeaders["Content-Disposition"] != `attachment; filename="workspace-export.json"` {
		t.Fatalf("export download response headers = %#v", download.ResponseHeaders)
	}
}

func TestWorkspaceExportDownloadContractDescribesObject(t *testing.T) {
	service := &Service{identity: &identity.Service{}}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if descriptor.ID != "workspace_export_download_v1" {
			continue
		}
		var schema struct {
			Type       string                     `json:"type"`
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal(descriptor.OutputSchema(), &schema); err != nil {
			t.Fatal(err)
		}
		if schema.Type != "object" {
			t.Fatalf("export output schema type = %q, want object", schema.Type)
		}
		for _, field := range []string{"formatVersion", "workspace", "members", "auditEvents", "excluded"} {
			if _, ok := schema.Properties[field]; !ok {
				t.Errorf("export output schema omits %q", field)
			}
		}
		return
	}
	t.Fatal("workspace export download contract is missing")
}

func TestWorkspaceExportUseCasesThroughKernel(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Portable",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, workspaceExportPermission)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, 1000, 1<<20, nil)
	service.AddSource(sourceFunc(func(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, int) (map[string]any, int, error) {
		return map[string]any{"futureRecords": []string{"preserved"}}, 1, nil
	}))
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptors) != 2 {
		t.Fatalf("descriptors = %d, want 2", len(descriptors))
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	get, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_export_get_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: bootstrap.WorkspaceID,
		Input: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	settings, ok := get.Data.(workspaceExportSettingsView)
	if !ok || !settings.CanExport || settings.WorkspaceName != "Portable" || settings.WorkspaceID != int64(bootstrap.WorkspaceID) {
		t.Fatalf("export settings = %#v", get.Data)
	}
	if get.Reference == nil || get.Reference.WorkspaceID != int64(bootstrap.WorkspaceID) {
		t.Fatalf("export settings reference = %+v", get.Reference)
	}
	download, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_export_download_v1", Surface: usecases.SurfaceAPI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: bootstrap.WorkspaceID,
		Input: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(download.Data)
	var document Export
	var extra struct {
		FutureRecords []string `json:"futureRecords"`
	}
	if err != nil || json.Unmarshal(raw, &document) != nil || json.Unmarshal(raw, &extra) != nil ||
		document.FormatVersion != FormatVersion || document.Workspace.Name != "Portable" ||
		len(extra.FutureRecords) != 1 || extra.FutureRecords[0] != "preserved" {
		t.Fatalf("export document = %#v", download.Data)
	}
	descriptor, ok := registry.Get("workspace_export_download_v1")
	if !ok {
		t.Fatal("workspace export download contract is missing")
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(descriptor.OutputSchema(), &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	var instance any
	if err := json.Unmarshal(raw, &instance); err != nil {
		t.Fatal(err)
	}
	if err := resolved.Validate(instance); err != nil {
		t.Fatalf("export does not match its output schema: %v", err)
	}
	rich := Export{
		Members: []Member{{UserID: bootstrap.UserID}},
		AuditEvents: []AuditEvent{{
			WorkspaceID: bootstrap.WorkspaceID,
			Metadata:    json.RawMessage(`{"record":true}`),
		}},
		ClientExport: &ClientExport{Clients: []ClientRecord{
			{WorkspaceID: bootstrap.WorkspaceID, CreatedByUserID: &bootstrap.UserID, CustomValues: map[string]string{}},
			{WorkspaceID: bootstrap.WorkspaceID, CustomValues: map[string]string{}},
		}},
	}
	raw, err = json.Marshal(rich)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &instance); err != nil {
		t.Fatal(err)
	}
	if err := resolved.Validate(instance); err != nil {
		t.Fatalf("populated export does not match its output schema: %v", err)
	}
	foundExclusion := false
	for _, excluded := range document.Excluded {
		if excluded == "credentials" {
			foundExclusion = true
			break
		}
	}
	if !foundExclusion {
		t.Fatalf("export exclusions omit credentials: %v", document.Excluded)
	}
	if download.Reference == nil || download.Reference.WorkspaceID != int64(bootstrap.WorkspaceID) {
		t.Fatalf("export download reference = %+v", download.Reference)
	}
}

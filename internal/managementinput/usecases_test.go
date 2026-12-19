package managementinput

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/contractgen"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func newFixture(t *testing.T) (*identity.Service, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "usecases.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	return service, db
}

func bootstrapOwnerFixture(t *testing.T, service *identity.Service) identity.BootstrapResult {
	t.Helper()
	bootstrap, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Root",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return bootstrap
}

var unrestrictedGrants = `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":true},"connections":{"exercise":true,"delegate":true}}`

func fixtureTimestamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
}

func insertManagedWorkspace(t *testing.T, db *sql.DB, name string, userId identity.UserID, manager identity.WorkspaceID, grants string) identity.WorkspaceID {
	t.Helper()
	now := fixtureTimestamp()
	var workspaceID identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, now).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, workspaceID, userId, now); err != nil {
		t.Fatal(err)
	}
	if manager != 0 {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspaceID, manager, now, grants); err != nil {
			t.Fatal(err)
		}
	}
	return workspaceID
}

func registerAll(t *testing.T, service *identity.Service, connections *workspaceemail.Service) (*usecases.Registry, *usecases.Kernel) {
	t.Helper()
	registry := usecases.NewRegistry()
	groups := make([][]*usecases.Descriptor, 0, 3)
	lifecycle, err := WorkspaceLifecycleUseCases(service)
	if err != nil {
		t.Fatal(err)
	}
	groups = append(groups, lifecycle)
	managed, err := ManagedWorkspaceUseCases(service)
	if err != nil {
		t.Fatal(err)
	}
	groups = append(groups, managed)
	if connections != nil {
		connectionUseCases, err := ManagedConnectionUseCases(connections)
		if err != nil {
			t.Fatal(err)
		}
		groups = append(groups, connectionUseCases)
	}
	for _, descriptors := range groups {
		for _, descriptor := range descriptors {
			if err := registry.Register(descriptor); err != nil {
				t.Fatalf("register %s: %v", descriptor.ID, err)
			}
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, service)
	if err != nil {
		t.Fatal(err)
	}
	return registry, kernel
}

func TestManagedWorkspaceUseCasesRegisterAndDeclareMetadata(t *testing.T) {
	service, _ := newFixture(t)
	connections := workspaceemail.NewService(nil, config.SQLite, service, secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1), nil, nil)
	registry, _ := registerAll(t, service, connections)

	want := []string{
		"workspace_deletion_preview_v1", "workspace_deletion_schedule_v1", "workspace_deletion_cancel_v1",
		"workspace_delete_v1", "recoverable_workspaces_list_v1", "workspace_restore_v1",
		"managed_workspaces_overview_get_v1", "managed_features_get_v1", "managed_feature_set_v1",
		"managed_grants_get_v1", "managed_grants_update_v1", "managed_grants_preview_v1", "managed_grants_apply_v1",
		"management_grants_get_v1", "management_grants_resolve_v1",
		"managed_limits_get_v1", "managed_limits_revision_get_v1", "managed_limits_revision_v1", "managed_limits_update_v1",
		"managed_limits_preview_v1", "managed_limits_apply_v1", "management_limits_get_v1",
		"managed_connections_get_v1", "managed_connection_apply_v1", "managed_connection_remove_v1", "managed_connection_review_v1",
		"management_presets_list_v1", "management_preset_create_v1", "management_preset_update_v1",
		"management_presets_save_v1", "management_presets_delete_v1",
		"management_preset_delete_v1", "management_preset_preview_v1", "management_preset_apply_v1",
		"preset_invitation_context_get_v1", "preset_invitation_review_v1", "preset_invitation_send_v1",
		"managed_invitation_start_v1", "managed_invitation_proof_check_v1", "managed_invitation_proof_complete_v1",
		"managed_invitation_continue_check_v1", "managed_invitation_continue_accept_v1", "managed_invitation_continue_decline_v1",
	}
	for _, id := range want {
		if _, ok := registry.Get(id); !ok {
			t.Errorf("registry missing %s", id)
		}
	}
	if got := len(registry.All()); got != len(want) {
		t.Fatalf("registered %d use cases, want %d", got, len(want))
	}
	for _, descriptor := range registry.All() {
		if len(descriptor.Permissions) == 0 &&
			descriptor.ID != "recoverable_workspaces_list_v1" && descriptor.ID != "workspace_restore_v1" {
			t.Errorf("%s has no permissions", descriptor.ID)
		}
		if len(descriptor.InputSchema()) == 0 || len(descriptor.OutputSchema()) == 0 {
			t.Errorf("%s has an empty schema", descriptor.ID)
		}
		if descriptor.Writable() {
			if descriptor.EffectiveClassification().Class == usecases.ActionClassUnclassified {
				t.Errorf("%s write is unclassified", descriptor.ID)
			}
			if descriptor.Recovery == "" || descriptor.AuditAction == "" {
				t.Errorf("%s write lacks recovery or audit metadata", descriptor.ID)
			}
		}
	}
	for _, check := range []struct {
		id         string
		category   string
		permission identity.Permission
	}{
		{"workspace_deletion_schedule_v1", usecases.ActionCategoryDestructive, identity.WorkspaceDelete},
		{"workspace_delete_v1", usecases.ActionCategoryDestructive, identity.WorkspaceDelete},
		{"managed_feature_set_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"managed_grants_update_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"managed_grants_apply_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"management_grants_resolve_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"managed_limits_update_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"managed_limits_apply_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"management_preset_apply_v1", usecases.ActionCategoryAccessPolicy, identity.WorkspaceUpdate},
		{"managed_connection_apply_v1", usecases.ActionCategoryExternalDelivery, identity.WorkspaceUpdate},
		{"managed_connection_remove_v1", usecases.ActionCategoryExternalDelivery, identity.WorkspaceUpdate},
		{"preset_invitation_send_v1", usecases.ActionCategoryExternalDelivery, identity.WorkspaceUpdate},
	} {
		descriptor, ok := registry.Get(check.id)
		if !ok {
			continue
		}
		class := descriptor.EffectiveClassification()
		if class.Class != usecases.ActionClassHighRisk || class.Category != check.category {
			t.Errorf("%s classification = %+v, want high_risk/%s", check.id, class, check.category)
		}
		if !containsPermission(descriptor.Permissions, check.permission) {
			t.Errorf("%s permissions = %v, want %s", check.id, descriptor.Permissions, check.permission)
		}
	}
	for _, id := range []string{"recoverable_workspaces_list_v1", "workspace_restore_v1", "notifications_placeholder"} {
		if descriptor, ok := registry.Get(id); ok && descriptor.Scope != usecases.ScopeSelf {
			t.Errorf("%s scope = %q, want self", id, descriptor.Scope)
		}
	}
	if descriptor, _ := registry.Get("managed_invitation_start_v1"); descriptor.Scope != usecases.ScopePlatform {
		t.Errorf("managed_invitation_start_v1 scope = %q, want platform", descriptor.Scope)
	}
	if err := contractgen.ValidateSurfaceMetadata(registry, usecases.Exposure{}); err != nil {
		t.Fatal(err)
	}
}

func containsPermission(values []identity.Permission, want identity.Permission) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func executeUseCase(t *testing.T, kernel *usecases.Kernel, id string, surface usecases.Surface, actor identity.Principal, workspaceID identity.WorkspaceID, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: surface, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspaceID, Input: raw,
	})
}

func TestWorkspaceDeletionRecoveryUseCasesThroughKernel(t *testing.T) {
	service, db := newFixture(t)
	bootstrap := bootstrapOwnerFixture(t, service)
	// The managed workspace is the one whose lifecycle is exercised.
	middle := insertManagedWorkspace(t, db, "Middle", bootstrap.UserID, bootstrap.WorkspaceID, unrestrictedGrants)
	_, kernel := registerAll(t, service, nil)

	actor, err := service.Authorize(context.Background(), bootstrap.UserID, middle, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	previewResponse, err := executeUseCase(t, kernel, "workspace_deletion_preview_v1", usecases.SurfacePrivateUI, actor, middle, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	preview, ok := previewResponse.Data.(deletionPreviewUIView)
	if !ok {
		t.Fatalf("preview data type %T", previewResponse.Data)
	}
	if preview.ConsequenceToken == "" || previewResponse.Reference == nil || previewResponse.Reference.ID != middle.String() {
		t.Fatalf("preview response = %+v reference=%+v", preview, previewResponse.Reference)
	}
	at := time.Now().UTC().Add(time.Hour)
	scheduleResponse, err := executeUseCase(t, kernel, "workspace_deletion_schedule_v1", usecases.SurfacePrivateUI, actor, middle,
		map[string]any{"confirm": true, "at": at.Format(time.RFC3339), "consequenceToken": preview.ConsequenceToken})
	if err != nil {
		t.Fatal(err)
	}
	if scheduleResponse.Reference == nil || scheduleResponse.Reference.ID != middle.String() {
		t.Fatalf("schedule reference = %+v", scheduleResponse.Reference)
	}
	if _, err := executeUseCase(t, kernel, "workspace_deletion_cancel_v1", usecases.SurfacePrivateUI, actor, middle, struct{}{}); err != nil {
		t.Fatal(err)
	}
	previewResponse, err = executeUseCase(t, kernel, "workspace_deletion_preview_v1", usecases.SurfacePrivateUI, actor, middle, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	preview = previewResponse.Data.(deletionPreviewUIView)
	deleteResponse, err := executeUseCase(t, kernel, "workspace_delete_v1", usecases.SurfacePrivateUI, actor, middle,
		map[string]any{"confirm": true, "consequenceToken": preview.ConsequenceToken})
	if err != nil {
		t.Fatal(err)
	}
	if deleteResponse.Reference == nil || deleteResponse.Reference.ID != middle.String() {
		t.Fatalf("delete reference = %+v", deleteResponse.Reference)
	}

	owner, err := service.Authorize(context.Background(), bootstrap.UserID, bootstrap.WorkspaceID, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.CreateAPIToken(context.Background(), owner, "recovery", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, "workspace:read workspace:update workspace:delete", token.ID); err != nil {
		t.Fatal(err)
	}
	tokenActor, err := service.AuthenticateAPIToken(context.Background(), token.Secret, "", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	listResponse, err := executeUseCase(t, kernel, "recoverable_workspaces_list_v1", usecases.SurfaceAPI, tokenActor, 0, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	listed, ok := listResponse.Data.(recoverableWorkspacesView)
	if !ok || len(listed.Workspaces) != 1 || listed.Workspaces[0].WorkspaceID != middle.String() {
		t.Fatalf("recoverable list = %#v (%T)", listResponse.Data, listResponse.Data)
	}
	restoreResponse, err := executeUseCase(t, kernel, "workspace_restore_v1", usecases.SurfaceAPI, tokenActor, 0,
		map[string]any{"workspaceId": middle.String(), "confirm": true})
	if err != nil {
		t.Fatal(err)
	}
	if restoreResponse.Reference == nil || restoreResponse.Reference.ID != middle.String() {
		t.Fatalf("restore reference = %+v", restoreResponse.Reference)
	}
	if _, err := service.Authorize(context.Background(), bootstrap.UserID, middle, identity.WorkspaceRead); err != nil {
		t.Fatalf("restored workspace is not readable: %v", err)
	}

}

func TestManagedWorkspaceGrantsLimitsAndPresetsThroughKernel(t *testing.T) {
	service, db := newFixture(t)
	bootstrap := bootstrapOwnerFixture(t, service)
	child := insertManagedWorkspace(t, db, "Child", bootstrap.UserID, bootstrap.WorkspaceID, unrestrictedGrants)
	_, kernel := registerAll(t, service, nil)
	actor, err := service.Authorize(context.Background(), bootstrap.UserID, bootstrap.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	overview, err := executeUseCase(t, kernel, "managed_workspaces_overview_get_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	view, ok := overview.Data.(managedWorkspacesOverviewView)
	if !ok || len(view.Workspaces) != 1 || view.Workspaces[0].ID != int64(child) {
		t.Fatalf("overview = %#v", overview.Data)
	}

	grantsResponse, err := executeUseCase(t, kernel, "managed_grants_get_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String()})
	if err != nil {
		t.Fatal(err)
	}
	grants, ok := grantsResponse.Data.(managedGrantsUIView)
	if !ok || !grants.Manager || grants.TargetName != "Child" {
		t.Fatalf("grants = %#v", grantsResponse.Data)
	}
	if grantsResponse.Reference == nil || grantsResponse.Reference.ID != child.String() {
		t.Fatalf("grants reference = %+v", grantsResponse.Reference)
	}
	proposed := identity.ManagementGrants{
		Limits:      identity.ManagementRight{Exercise: true, Delegate: false},
		Features:    identity.ManagementRight{Exercise: true, Delegate: true},
		Connections: identity.ManagementRight{Exercise: true, Delegate: true},
	}
	previewResponse, err := executeUseCase(t, kernel, "managed_grants_preview_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "revision": grants.Revision, "grants": proposed})
	if err != nil {
		t.Fatal(err)
	}
	preview, ok := previewResponse.Data.(managedGrantPreviewView)
	if !ok || preview.ReviewToken == "" {
		t.Fatalf("grant preview = %#v", previewResponse.Data)
	}
	applyResponse, err := executeUseCase(t, kernel, "managed_grants_apply_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "revision": grants.Revision, "grants": proposed, "reviewToken": preview.ReviewToken})
	if err != nil {
		t.Fatal(err)
	}
	if applyResponse.Reference == nil || applyResponse.Reference.ID != child.String() {
		t.Fatalf("grant apply reference = %+v", applyResponse.Reference)
	}
	if _, err := executeUseCase(t, kernel, "managed_grants_apply_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "revision": grants.Revision, "grants": proposed, "reviewToken": "bogus"}); err == nil {
		t.Fatal("grant apply accepted a mismatched review token")
	}

	limitsResponse, err := executeUseCase(t, kernel, "managed_limits_get_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String()})
	if err != nil {
		t.Fatal(err)
	}
	limits := limitsResponse.Data.(managedLimitsUIView)
	limitsInput := map[string]any{"targetId": child.String(), "expectedRevision": limits.Revision, "descendants": 4, "memberships": 8}
	limitsPreview, err := executeUseCase(t, kernel, "managed_limits_preview_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID, limitsInput)
	if err != nil {
		t.Fatal(err)
	}
	limitsPreviewView := limitsPreview.Data.(managedLimitsPreviewView)
	if limitsPreviewView.ReviewToken == "" || limitsPreviewView.Revision != limits.Revision {
		t.Fatalf("limits preview = %+v", limitsPreviewView)
	}
	limitsApplyInput := map[string]any{
		"targetId": child.String(), "expectedRevision": limits.Revision,
		"descendants": 4, "memberships": 8, "reviewToken": limitsPreviewView.ReviewToken,
	}
	limitsApply, err := executeUseCase(t, kernel, "managed_limits_apply_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID, limitsApplyInput)
	if err != nil {
		t.Fatal(err)
	}
	if limitsApply.Reference == nil || limitsApply.Reference.ID != child.String() {
		t.Fatalf("limits apply reference = %+v", limitsApply.Reference)
	}
	tampered := map[string]any{
		"targetId": child.String(), "expectedRevision": limits.Revision,
		"descendants": 5, "memberships": 8, "reviewToken": limitsPreviewView.ReviewToken,
	}
	if _, err := executeUseCase(t, kernel, "managed_limits_apply_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID, tampered); !errors.Is(err, identity.ErrManagedLimitsStale) {
		t.Fatalf("tampered limits apply error = %v, want stale", err)
	}

	presetResponse, err := executeUseCase(t, kernel, "management_preset_create_v1", usecases.SurfaceAPI, actor, bootstrap.WorkspaceID,
		map[string]any{"name": "Narrow", "controls": map[string]any{"descendants": map[string]any{"action": "set", "value": 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if presetResponse.Reference == nil || presetResponse.Reference.Type != "management_preset" {
		t.Fatalf("preset reference = %+v", presetResponse.Reference)
	}
	presetPreview, err := executeUseCase(t, kernel, "management_preset_preview_v1", usecases.SurfaceAPI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "controls": map[string]any{"descendants": map[string]any{"action": "set", "value": 3}}})
	if err != nil {
		t.Fatal(err)
	}
	presetPreviewView := presetPreview.Data.(managementPresetPreviewView)
	if presetPreviewView.ReviewToken == "" {
		t.Fatal("preset preview returned no review token")
	}
	presetApply, err := executeUseCase(t, kernel, "management_preset_apply_v1", usecases.SurfaceAPI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "controls": map[string]any{"descendants": map[string]any{"action": "set", "value": 3}}, "reviewToken": presetPreviewView.ReviewToken})
	if err != nil {
		t.Fatal(err)
	}
	if presetApply.Reference == nil || presetApply.Reference.ID != child.String() {
		t.Fatalf("preset apply reference = %+v", presetApply.Reference)
	}
}

func TestManagedConnectionViewRedactsCredentials(t *testing.T) {
	service, db := newFixture(t)
	bootstrap := bootstrapOwnerFixture(t, service)
	child := insertManagedWorkspace(t, db, "Child", bootstrap.UserID, bootstrap.WorkspaceID, unrestrictedGrants)
	connections := workspaceemail.NewService(db, config.SQLite, service, secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1), nil, nil)
	_, kernel := registerAll(t, service, connections)
	actor, err := service.Authorize(context.Background(), bootstrap.UserID, bootstrap.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	response, err := executeUseCase(t, kernel, "managed_connections_get_v1", usecases.SurfaceAPI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String()})
	if err != nil {
		t.Fatal(err)
	}
	if response.Reference == nil || response.Reference.ID != child.String() {
		t.Fatalf("connection reference = %+v", response.Reference)
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"password", "accountToken", "secret", "host", "username"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("connection output leaked %q: %s", forbidden, encoded)
		}
	}
}

func TestManagedLimitsOmittedCeilingsPreservedThroughKernel(t *testing.T) {
	service, db := newFixture(t)
	bootstrap := bootstrapOwnerFixture(t, service)
	child := insertManagedWorkspace(t, db, "Child", bootstrap.UserID, bootstrap.WorkspaceID, unrestrictedGrants)
	_, kernel := registerAll(t, service, nil)
	actor, err := service.Authorize(context.Background(), bootstrap.UserID, bootstrap.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	getLimits := func() managedLimitsUIView {
		t.Helper()
		response, err := executeUseCase(t, kernel, "managed_limits_get_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
			map[string]any{"targetId": child.String()})
		if err != nil {
			t.Fatal(err)
		}
		view, ok := response.Data.(managedLimitsUIView)
		if !ok {
			t.Fatalf("limits view = %#v", response.Data)
		}
		return view
	}
	if view := getLimits(); !view.ClientsEnabled || !view.FilesEnabled {
		t.Fatalf("fixture missing clients/files features: clientsEnabled=%v filesEnabled=%v", view.ClientsEnabled, view.FilesEnabled)
	}
	update := func(input map[string]any) {
		t.Helper()
		if _, err := executeUseCase(t, kernel, "managed_limits_update_v1", usecases.SurfaceAPI, actor, bootstrap.WorkspaceID, input); err != nil {
			t.Fatal(err)
		}
	}
	update(map[string]any{"targetId": child.String(), "expectedRevision": getLimits().Revision, "descendants": 4, "memberships": 8, "clients": 3, "retainedBytes": 10})
	// Legacy update omits clients/retainedBytes: both ceilings must survive.
	update(map[string]any{"targetId": child.String(), "expectedRevision": getLimits().Revision, "descendants": 1, "memberships": 2})
	if view := getLimits(); view.Direct.Descendants == nil || *view.Direct.Descendants != 1 ||
		view.Direct.Memberships == nil || *view.Direct.Memberships != 2 ||
		view.Direct.Clients == nil || *view.Direct.Clients != 3 ||
		view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != 10 {
		t.Fatalf("omitted ceilings not preserved: %+v", view.Direct)
	}
	// Explicit null clears clients; omitted retainedBytes still preserves.
	update(map[string]any{"targetId": child.String(), "expectedRevision": getLimits().Revision, "descendants": 1, "memberships": 2, "clients": nil})
	if view := getLimits(); view.Direct.Clients != nil || view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != 10 {
		t.Fatalf("explicit null did not clear only clients: %+v", view.Direct)
	}
	// Preview/apply bind the preserved ceilings into the review token.
	revision := getLimits().Revision
	previewResponse, err := executeUseCase(t, kernel, "managed_limits_preview_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "expectedRevision": revision, "descendants": 0, "memberships": 2})
	if err != nil {
		t.Fatal(err)
	}
	preview, ok := previewResponse.Data.(managedLimitsPreviewView)
	if !ok || preview.Limits.Clients != nil || preview.Limits.RetainedBytes == nil || *preview.Limits.RetainedBytes != 10 {
		t.Fatalf("preview = %#v", previewResponse.Data)
	}
	if _, err := executeUseCase(t, kernel, "managed_limits_apply_v1", usecases.SurfacePrivateUI, actor, bootstrap.WorkspaceID,
		map[string]any{"targetId": child.String(), "expectedRevision": revision, "descendants": 0, "memberships": 2, "reviewToken": preview.ReviewToken}); err != nil {
		t.Fatal(err)
	}
	if view := getLimits(); view.Direct.Descendants == nil || *view.Direct.Descendants != 0 ||
		view.Direct.Clients != nil || view.Direct.RetainedBytes == nil || *view.Direct.RetainedBytes != 10 {
		t.Fatalf("preview/apply did not preserve ceilings: %+v", view.Direct)
	}
}

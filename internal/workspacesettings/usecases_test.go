package workspacesettings

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type fakeReminders struct {
	status    catalogclients.ReminderStatus
	token     identity.APITokenID
	setCalls  int
	statusErr error
	setErr    error
}

func (f *fakeReminders) SetReminderAuthority(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ identity.UserID, token identity.APITokenID) error {
	f.setCalls++
	if f.setErr != nil {
		return f.setErr
	}
	f.token = token
	return nil
}

func (f *fakeReminders) ReminderStatus(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) (catalogclients.ReminderStatus, error) {
	return f.status, f.statusErr
}

type settingsFixture struct {
	auth      *identity.Service
	principal identity.Principal
	workspace identity.WorkspaceID
	reminders *fakeReminders
	registry  *usecases.Registry
	kernel    *usecases.Kernel
}

func newSettingsFixture(t *testing.T) settingsFixture {
	t.Helper()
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
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	home := engagement.NewService(db, config.SQLite, auth)
	reminders := &fakeReminders{status: catalogclients.ReminderStatus{Configured: true, Enabled: true}}
	service := NewService(auth, home, reminders)
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	return settingsFixture{auth: auth, principal: owner, workspace: boot.WorkspaceID, reminders: reminders, registry: registry, kernel: kernel}
}

func (f settingsFixture) execute(t *testing.T, actor identity.Principal, id string, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return f.kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: f.workspace, Input: raw, RequestID: "req-settings",
	})
}

func decodeResponseData[T any](t *testing.T, response usecases.Response) T {
	t.Helper()
	var value T
	raw, err := json.Marshal(response.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestWorkspaceSettingsUseCasesGeneralAuditAndReminders(t *testing.T) {
	ctx := context.Background()
	f := newSettingsFixture(t)
	if len(f.registry.All()) != 9 {
		t.Fatalf("registered use cases = %d, want 9", len(f.registry.All()))
	}
	for _, descriptor := range f.registry.All() {
		if descriptor.Writable() && descriptor.Propose() == nil {
			t.Fatalf("write use case %q has no proposal", descriptor.ID)
		}
		if !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("use case %q is not exposed to the assistant", descriptor.ID)
		}
	}

	home, err := f.execute(t, f.principal, "workspace_home_get_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	var homeView workspaceHomeView
	raw, _ := json.Marshal(home.Data)
	if err := json.Unmarshal(raw, &homeView); err != nil || homeView.WorkspaceID != int64(f.workspace) || homeView.WorkspaceName != "Example" {
		t.Fatalf("home = %+v err=%v", homeView, err)
	}
	if !containsPermission(homeView.Permissions, "workspace:read") || home.Reference == nil {
		t.Fatalf("home permissions = %v ref=%#v", homeView.Permissions, home.Reference)
	}

	landing, err := f.execute(t, f.principal, "workspace_settings_landing_get_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	landingView := decodeResponseData[workspaceSettingsLandingView](t, landing)
	if landingView.WorkspaceName != "Example" || landingView.Role != identity.Owner || !landingView.Features.Clients || !landingView.Features.Transactions || !landingView.Features.Files {
		t.Fatalf("landing = %+v", landingView)
	}

	general, err := f.execute(t, f.principal, "workspace_general_get_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	generalView := decodeResponseData[workspaceGeneralView](t, general)
	if !generalView.CanRead || !generalView.CanManage || !generalView.WorkItemLabelsAvailable || generalView.WorkspaceName != "Example" {
		t.Fatalf("general = %+v", generalView)
	}

	if _, err := f.execute(t, f.principal, "workspace_general_update_v1", map[string]any{"locale": "zz"}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid locale error = %v", err)
	}
	updated, err := f.execute(t, f.principal, "workspace_general_update_v1", map[string]any{"locale": "es"})
	if err != nil {
		t.Fatal(err)
	}
	generalView = decodeResponseData[workspaceGeneralView](t, updated)
	if generalView.Locale != "es" || updated.Reference == nil || updated.Reference.Type != "workspace" {
		t.Fatalf("updated general = %+v ref=%#v", generalView, updated.Reference)
	}

	terminology, err := f.execute(t, f.principal, "workspace_terminology_update_v1", map[string]any{"singularLabel": "Matter", "pluralLabel": "Matters"})
	if err != nil {
		t.Fatal(err)
	}
	generalView = decodeResponseData[workspaceGeneralView](t, terminology)
	if generalView.WorkItemLabelSingular != "Matter" || generalView.WorkItemLabelPlural != "Matters" {
		t.Fatalf("terminology general = %+v", generalView)
	}
	if _, err := f.execute(t, f.principal, "workspace_terminology_update_v1", map[string]any{"singularLabel": "Matter", "pluralLabel": ""}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid terminology error = %v", err)
	}

	if _, err := f.execute(t, f.principal, "workspace_notification_preferences_update_v1", map[string]any{"notificationType": "unknown", "enabled": true}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid notification type error = %v", err)
	}
	pref, err := f.execute(t, f.principal, "workspace_notification_preferences_update_v1", map[string]any{"notificationType": "security", "enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	generalView = decodeResponseData[workspaceGeneralView](t, pref)
	found := false
	for _, preference := range generalView.NotificationPreferences {
		if preference.Scope == "workspace" && preference.NotificationType == "security" && preference.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatalf("notification preferences = %+v", generalView.NotificationPreferences)
	}

	audit, err := f.execute(t, f.principal, "workspace_audit_list_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	auditView := decodeResponseData[auditHistoryView](t, audit)
	foundLocaleEvent := false
	for _, event := range auditView.Events {
		if event.EventType == "workspace.locale.updated" && event.ActorUserID > 0 && event.ActorEmail == "owner@example.com" {
			foundLocaleEvent = true
		}
	}
	if !foundLocaleEvent || auditView.WorkspaceID != int64(f.workspace) {
		t.Fatalf("audit view = %+v", auditView)
	}

	token, err := f.auth.CreateAPIToken(ctx, f.principal, "reminder delivery", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reminderGet, err := f.execute(t, f.principal, "reminder_authority_get_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	reminderJSON, _ := json.Marshal(reminderGet)
	if strings.Contains(string(reminderJSON), token.Secret) {
		t.Fatalf("reminder authority leaked token secret: %s", reminderJSON)
	}
	reminderView := decodeResponseData[reminderAuthorityView](t, reminderGet)
	if reminderView.Status != "enabled" || len(reminderView.Tokens) != 1 || reminderView.Tokens[0].ID != token.ID.String() || reminderView.Tokens[0].Name != "reminder delivery" {
		t.Fatalf("reminder view = %+v", reminderView)
	}
	if _, err := f.execute(t, f.principal, "reminder_authority_update_v1", map[string]any{"action": "invalid"}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid reminder action error = %v", err)
	}
	reminderUpdate, err := f.execute(t, f.principal, "reminder_authority_update_v1", map[string]any{"action": "save", "tokenId": token.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if f.reminders.setCalls != 1 || f.reminders.token != token.ID || reminderUpdate.Reference == nil {
		t.Fatalf("reminder update calls=%d token=%v ref=%#v", f.reminders.setCalls, f.reminders.token, reminderUpdate.Reference)
	}
	if _, err := f.execute(t, f.principal, "reminder_authority_update_v1", map[string]any{"action": "clear", "tokenId": ""}); err != nil {
		t.Fatal(err)
	}
	if f.reminders.token != 0 {
		t.Fatalf("cleared reminder token = %v", f.reminders.token)
	}

	proposals := []struct {
		id    string
		input string
	}{
		{"workspace_general_update_v1", `{"locale":"es"}`},
		{"workspace_terminology_update_v1", `{"singularLabel":"Matter","pluralLabel":"Matters"}`},
		{"workspace_notification_preferences_update_v1", `{"notificationType":"security","enabled":true}`},
		{"reminder_authority_update_v1", `{"action":"save","tokenId":"` + token.ID.String() + `"}`},
	}
	for _, item := range proposals {
		proposal, err := f.kernel.Propose(ctx, usecases.Request{
			UseCase: item.id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
			Actor: f.principal, WorkspaceID: f.workspace, Input: json.RawMessage(item.input),
		})
		if err != nil {
			t.Fatalf("propose %s: %v", item.id, err)
		}
		encoded, _ := json.Marshal(proposal)
		for _, field := range []string{"TargetType", "TargetSummary", "Consequences", "PreconditionHash", "PreconditionSummary", "Arguments"} {
			if !strings.Contains(string(encoded), field) {
				t.Fatalf("proposal %s missing %s: %s", item.id, field, encoded)
			}
		}
	}

	readOnly, err := f.auth.CreateAPIToken(ctx, f.principal, "read only", []identity.Permission{"resources:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	readOnlyPrincipal, err := f.auth.AuthenticateAPIToken(ctx, readOnly.Secret, "resources:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.execute(t, readOnlyPrincipal, "workspace_home_get_v1", map[string]any{}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("read-only home error = %v", err)
	}
	if _, err := f.execute(t, readOnlyPrincipal, "workspace_general_update_v1", map[string]any{"locale": "en"}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("read-only general update error = %v", err)
	}
}

func containsPermission(permissions []string, wanted string) bool {
	for _, permission := range permissions {
		if permission == wanted {
			return true
		}
	}
	return false
}

package identityusecases

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func identityRouteService(t *testing.T) (*ident.Service, ident.BootstrapResult) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "identity-routes.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := ident.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, err := service.BootstrapFirstOwner(ctx, ident.BootstrapInput{
		Email: "route-owner@example.com", Password: "route-owner-password", WorkspaceName: "Route Workspace",
	}, ident.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return service, bootstrap
}

func identityAllDescriptors(t *testing.T, service *ident.Service) ([]*usecases.Descriptor, *usecases.Kernel) {
	t.Helper()
	groups := []func(*ident.Service) ([]*usecases.Descriptor, error){
		UseCases, AccountUseCases, InvitationTokenUseCases,
	}
	registry := usecases.NewRegistry()
	for _, group := range groups {
		descriptors, err := group(service)
		if err != nil {
			t.Fatal(err)
		}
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
	return registry.All(), kernel
}

func findRoute(t *testing.T, descriptors []*usecases.Descriptor, id string, surface usecases.Surface, method, path string) usecases.RouteBinding {
	t.Helper()
	for _, descriptor := range descriptors {
		if descriptor.ID != id {
			continue
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface == surface && binding.Method == method && binding.Path == path {
				return binding
			}
		}
	}
	t.Fatalf("%s has no %s route %s %s", id, surface, method, path)
	return usecases.RouteBinding{}
}

func decodeRoute(t *testing.T, binding usecases.RouteBinding, request *http.Request) map[string]any {
	t.Helper()
	raw, err := binding.DecodeRequest(request)
	if err != nil {
		t.Fatalf("decode %s %s: %v", binding.Method, binding.Path, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decoded input is not JSON: %v (%s)", err, raw)
	}
	return decoded
}

func TestIdentityRouteBindingsCoverLegacySurfacesWithoutConflicts(t *testing.T) {
	service, _ := identityRouteService(t)
	descriptors, _ := identityAllDescriptors(t, service)
	seen := map[string]string{}
	for _, descriptor := range descriptors {
		for _, binding := range descriptor.Routes() {
			if !descriptor.Supports(binding.Surface) {
				t.Errorf("%s declares route %s %s on unsupported surface %s", descriptor.ID, binding.Method, binding.Path, binding.Surface)
			}
			key := string(binding.Surface) + " " + binding.Method + " " + binding.Path
			if previous, exists := seen[key]; exists {
				t.Errorf("duplicate route %s between %s and %s", key, previous, descriptor.ID)
			}
			seen[key] = descriptor.ID
		}
	}

	expected := []struct {
		id      string
		surface usecases.Surface
		method  string
		path    string
	}{
		{"workspace_members_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/members"},
		{"workspace_members_list", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/members"},
		{"workspace_member_role_change", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/members/role"},
		{"workspace_member_role_change", usecases.SurfaceAPI, http.MethodPatch, "/api/v1/workspaces/{workspaceId}/members/{memberId}"},
		{"workspace_member_remove", usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/members/{memberId}"},
		{"workspace_member_tokens_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/member-tokens"},
		{"workspace_member_token_create", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/member-tokens/create"},
		{"workspace_tokens_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/tokens"},
		{"workspace_token_create", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/tokens"},
		{"workspace_token_update", usecases.SurfaceAPI, http.MethodPatch, "/api/v1/workspaces/{workspaceId}/tokens/{tokenId}"},
		{"workspace_roles_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles"},
		{"workspace_role_holders", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/assignments"},
		{"workspace_assignment_preview", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/assignments/preview"},
		{"workspace_assignment_apply", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/assignments/apply"},
		{"workspace_role_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/detail"},
		{"workspace_role_get", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/roles/{roleId}"},
		{"workspace_role_preview", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/detail/preview"},
		{"workspace_role_preview", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/role-changes/preview"},
		{"workspace_role_apply", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/detail/apply"},
		{"workspace_role_apply", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/role-changes/apply"},
		{"workspace_invitations_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/invitations"},
		{"workspace_invitations_list", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/invitations"},
		{"workspace_invitation_check", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/invitations/check"},
		{"workspace_invitation_revoke", usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/invitations/{invitationId}"},
		{"provisioning_credential_create", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/provisioning/create"},
		{"scim_token_create", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/scim-token"},
		{"ownership_context_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/ownership"},
		{"ownership_transfer_propose", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/ownership/propose"},
		{"ownership_transfer_propose", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/ownership"},
		{"workspace_leave", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/ownership/leave"},
		{"account_profile_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/account"},
		{"account_profile_update", usecases.SurfacePrivateUI, http.MethodPatch, "/_internal/ui/v1/account"},
		{"account_locale_set", usecases.SurfacePrivateUI, http.MethodPatch, "/_internal/ui/v1/account/locale"},
		{"account_notification_preferences_update", usecases.SurfacePrivateUI, http.MethodPatch, "/_internal/ui/v1/account/notification-preferences"},
		{"account_security_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/account/security"},
		{"account_totp_start", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/security/totp/start"},
		{"account_totp_complete", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/security/totp/complete"},
		{"account_totp_remove", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/security/totp/remove"},
		{"account_passkey_start", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/security/passkey/start"},
		{"account_passkey_complete", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/security/passkey/complete"},
		{"account_passkey_remove", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/security/passkey/remove"},
		{"account_sessions_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/account/sessions"},
		{"account_session_revoke", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/account/sessions/{sessionId}/revoke"},
		{"invitation_proof_check", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/proof/check"},
		{"invitation_proof_complete", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/proof/complete"},
		{"invitation_landing_check", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/landing/check"},
		{"invitation_continue_begin", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/continue/begin"},
		{"invitation_continue_check", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/continue/check"},
		{"invitation_continue_accept", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/continue/accept"},
	}
	for _, item := range expected {
		findRoute(t, descriptors, item.id, item.surface, item.method, item.path)
	}
}

func TestIdentityRouteDecodersMatchLegacyPayloads(t *testing.T) {
	service, _ := identityRouteService(t)
	descriptors, _ := identityAllDescriptors(t, service)

	// Private UI member role change: numeric body IDs plus confirmation.
	uiRole := findRoute(t, descriptors, "workspace_member_role_change", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/members/role")
	decoded := decodeRoute(t, uiRole, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"memberId":7,"role":"admin","confirm":true}`)))
	if decoded["memberId"] != float64(7) || decoded["role"] != "admin" {
		t.Fatalf("ui member role decode = %#v", decoded)
	}

	// Public API member role change: short ID in the path, role-only body.
	memberID := ident.MemberID(7)
	apiRole := findRoute(t, descriptors, "workspace_member_role_change", usecases.SurfaceAPI, http.MethodPatch, "/api/v1/workspaces/{workspaceId}/members/{memberId}")
	request := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"role":"member"}`))
	request.SetPathValue("memberId", memberID.String())
	decoded = decodeRoute(t, apiRole, request)
	if decoded["memberId"] != float64(7) || decoded["role"] != "member" {
		t.Fatalf("api member role decode = %#v", decoded)
	}

	// Private UI role preview: flat editor body pinned to the path mode.
	uiPreview := findRoute(t, descriptors, "workspace_role_preview", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/detail/preview")
	request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"kind":"create","expectedVersion":0,"name":"Ops","parentIds":[],"grants":[{"permission":"clients:read","conditions":[]}],"search":"ann","page":2,"previewToken":"pt-1"}`))
	request.SetPathValue("roleId", "new")
	decoded = decodeRoute(t, uiPreview, request)
	if decoded["kind"] != "create" || decoded["page"] != float64(2) || decoded["limit"] != float64(20) {
		t.Fatalf("ui role preview decode = %#v", decoded)
	}
	draft, _ := decoded["draft"].(map[string]any)
	if draft["name"] != "Ops" {
		t.Fatalf("ui role preview draft = %#v", draft)
	}

	// Public API role preview: change body directly plus query pagination.
	apiPreview := findRoute(t, descriptors, "workspace_role_preview", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/role-changes/preview")
	request = httptest.NewRequest(http.MethodPost, "/?search=ann&page=2&limit=10", strings.NewReader(`{"kind":"update","roleId":"role-1","expectedVersion":3,"draft":{"name":"Ops","parentIds":[],"grants":[]}}`))
	decoded = decodeRoute(t, apiPreview, request)
	if decoded["kind"] != "update" || decoded["roleId"] != "role-1" || decoded["search"] != "ann" || decoded["limit"] != float64(10) {
		t.Fatalf("api role preview decode = %#v", decoded)
	}

	// Private UI role apply requires confirmation.
	uiApply := findRoute(t, descriptors, "workspace_role_apply", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/detail/apply")
	request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"kind":"delete","expectedVersion":3,"name":"Ops","parentIds":[],"grants":[],"previewToken":"pt-1","confirm":true}`))
	request.SetPathValue("roleId", "role-1")
	decoded = decodeRoute(t, uiApply, request)
	if decoded["kind"] != "delete" || decoded["roleId"] != "role-1" || decoded["confirm"] != true {
		t.Fatalf("ui role apply decode = %#v", decoded)
	}

	// Private UI member token create uses space-separated scopes and a date.
	uiMemberToken := findRoute(t, descriptors, "workspace_member_token_create", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/member-tokens/create")
	decoded = decodeRoute(t, uiMemberToken, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"memberId":7,"name":"ci","scopes":"clients:read transactions:read","expiresAt":"2030-01-02"}`)))
	wantScopes := []any{"clients:read", "transactions:read"}
	if decoded["memberId"] != float64(7) || !reflect.DeepEqual(decoded["scopes"], wantScopes) || decoded["expiresAt"] != "2030-01-02" {
		t.Fatalf("ui member token create decode = %#v", decoded)
	}

	// Private UI account notification preference keeps the boolean discriminator.
	uiNotification := findRoute(t, descriptors, "account_notification_preferences_update", usecases.SurfacePrivateUI, http.MethodPatch, "/_internal/ui/v1/account/notification-preferences")
	decoded = decodeRoute(t, uiNotification, httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"notificationType":"security","enabled":false}`)))
	if decoded["notificationType"] != "security" || decoded["enabled"] != false {
		t.Fatalf("ui notification decode = %#v", decoded)
	}

	// Invitation continuation accept injects the forwarded session cookie and CSRF header.
	uiAccept := findRoute(t, descriptors, "invitation_continue_accept", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/continue/accept")
	request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"handoffToken":"handoff-1","handoffBinding":"binding-1"}`))
	request.Header.Set("X-CSRF-Token", "csrf-1")
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-secret"})
	decoded = decodeRoute(t, uiAccept, request)
	if decoded["sessionSecret"] != "session-secret" || decoded["csrfSecret"] != "csrf-1" || decoded["handoffToken"] != "handoff-1" {
		t.Fatalf("invitation continue accept decode = %#v", decoded)
	}

	// Invitation proof check stays token-scoped and decodes the legacy body.
	uiProof := findRoute(t, descriptors, "invitation_proof_check", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/invitations/proof/check")
	decoded = decodeRoute(t, uiProof, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"token":"proof-secret"}`)))
	if decoded["token"] != "proof-secret" {
		t.Fatalf("invitation proof check decode = %#v", decoded)
	}
}

func TestIdentityRouteResponsesUseLegacyRawShapes(t *testing.T) {
	service, bootstrap := identityRouteService(t)
	ctx := context.Background()
	descriptors, kernel := identityAllDescriptors(t, service)
	session, err := service.CreateSession(ctx, bootstrap.UserID, "local", "", 0, ident.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, ident.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := service.ListMembers(ctx, actor)
	if err != nil || len(members) != 1 {
		t.Fatalf("list members: %v (%d)", err, len(members))
	}
	memberShortID := members[0].ID.String()

	// Private UI members list returns the full legacy context with numeric IDs.
	uiMembers := findRoute(t, descriptors, "workspace_members_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/members")
	raw := json.RawMessage(`{}`)
	response, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_members_list", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID,
		Input: raw, RequestID: "route-members-ui",
	})
	if err != nil {
		t.Fatalf("ui members: %v", err)
	}
	if uiMembers.DecodeRequest == nil {
		t.Fatal("members list UI route has no decoder")
	}
	uiData := marshalJSONMap(t, response.Data)
	if uiData["workspaceId"] != float64(bootstrap.WorkspaceID) || uiData["currentRole"] != string(ident.Owner) {
		t.Fatalf("ui members shape = %#v", uiData)
	}
	uiMembersList, _ := uiData["members"].([]any)
	if len(uiMembersList) != 1 {
		t.Fatalf("ui members len = %d", len(uiMembersList))
	}
	firstUI := uiMembersList[0].(map[string]any)
	if _, ok := firstUI["id"].(float64); !ok || firstUI["shortId"] != memberShortID {
		t.Fatalf("ui member entry = %#v", firstUI)
	}
	if _, ok := firstUI["workspaceRoles"].([]any); !ok {
		t.Fatalf("ui member workspaceRoles = %#v", firstUI["workspaceRoles"])
	}

	// Public API members list returns short string IDs with total/page.
	response, err = kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_members_list", Surface: usecases.SurfaceAPI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID,
		Input: raw, RequestID: "route-members-api",
	})
	if err != nil {
		t.Fatalf("api members: %v", err)
	}
	apiData := marshalJSONMap(t, response.Data)
	apiMembersList, _ := apiData["members"].([]any)
	if len(apiMembersList) != 1 || apiData["total"] != float64(1) || apiData["page"] != float64(1) {
		t.Fatalf("api members shape = %#v", apiData)
	}
	firstAPI := apiMembersList[0].(map[string]any)
	if firstAPI["id"] != memberShortID {
		t.Fatalf("api member id = %#v, want short string", firstAPI["id"])
	}
	if _, exists := firstAPI["workspaceRoles"]; exists {
		t.Fatalf("api member leaked ui field: %#v", firstAPI)
	}

	// Account profile GET keeps the legacy user envelope and preference fields.
	profileActor := ident.Principal{UserID: bootstrap.UserID}
	response, err = kernel.Execute(ctx, usecases.Request{
		UseCase: "account_profile_get", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: profileActor,
		Input: raw, RequestID: "route-account-profile",
	})
	if err != nil {
		t.Fatalf("account profile: %v", err)
	}
	profileData := marshalJSONMap(t, response.Data)
	user, _ := profileData["user"].(map[string]any)
	if user["id"] != float64(bootstrap.UserID) || user["email"] != "route-owner@example.com" {
		t.Fatalf("account profile shape = %#v", profileData)
	}
	if _, ok := profileData["notificationPreferences"].([]any); !ok {
		t.Fatalf("account preferences shape = %#v", profileData["notificationPreferences"])
	}

	// Account sessions list injects the session ID and returns the legacy shape.
	sessionList := findRoute(t, descriptors, "account_sessions_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/account/sessions")
	request := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/account/sessions", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	sessionInput := decodeRoute(t, sessionList, request)
	rawSessionInput, _ := json.Marshal(sessionInput)
	response, err = kernel.Execute(ctx, usecases.Request{
		UseCase: "account_sessions_list", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: profileActor,
		Input: rawSessionInput, RequestID: "route-account-sessions",
	})
	if err != nil {
		t.Fatalf("account sessions: %v", err)
	}
	sessionsData := marshalJSONMap(t, response.Data)
	if sessionsData["currentSessionId"] != session.ID {
		t.Fatalf("account sessions currentSessionId = %#v", sessionsData["currentSessionId"])
	}
	sessionsList, _ := sessionsData["sessions"].([]any)
	if len(sessionsList) == 0 {
		t.Fatalf("account sessions empty")
	}
	firstSession := sessionsList[0].(map[string]any)
	provider, exists := firstSession["oidcProviderId"]
	if !exists || provider != nil {
		t.Fatalf("account session oidcProviderId = %#v (exists %t)", provider, exists)
	}

	// Role detail new mode keeps the legacy editor context and catalog.
	uiRole := findRoute(t, descriptors, "workspace_role_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/roles/{roleId}/detail")
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.SetPathValue("roleId", "new")
	roleInput := decodeRoute(t, uiRole, request)
	rawRoleInput, _ := json.Marshal(roleInput)
	response, err = kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_role_get", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: ownerActor(t, service, bootstrap),
		WorkspaceID: bootstrap.WorkspaceID, Input: rawRoleInput, RequestID: "route-role-detail",
	})
	if err != nil {
		t.Fatalf("role detail ui: %v", err)
	}
	roleData := marshalJSONMap(t, response.Data)
	if roleData["roleId"] != "new" || roleData["role"] != nil {
		t.Fatalf("role detail ui shape = %#v", roleData)
	}
	catalog, _ := roleData["catalog"].([]any)
	if len(catalog) == 0 {
		t.Fatalf("role detail catalog empty")
	}
	if _, ok := catalog[0].(map[string]any)["conditions"].([]any); !ok {
		t.Fatalf("role catalog conditions = %#v", catalog[0])
	}

	request.SetPathValue("roleId", "missing")
	rawRoleInput, _ = json.Marshal(decodeRoute(t, uiRole, request))
	_, err = kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_role_get", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: ownerActor(t, service, bootstrap),
		WorkspaceID: bootstrap.WorkspaceID, Input: rawRoleInput, RequestID: "route-role-missing",
	})
	if status, code, _ := httpadapter.ClassifyError(err); status != http.StatusNotFound || code != "role-not-found" {
		t.Fatalf("missing role returned %d %s, want 404 role-not-found", status, code)
	}
}

func ownerActor(t *testing.T, service *ident.Service, bootstrap ident.BootstrapResult) ident.Principal {
	t.Helper()
	actor, err := service.Authorize(context.Background(), bootstrap.UserID, bootstrap.WorkspaceID, ident.OwnershipTransfer)
	if err != nil {
		t.Fatal(err)
	}
	return actor
}

func marshalJSONMap(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		t.Fatalf("decode response data %s: %v", encoded, err)
	}
	return out
}

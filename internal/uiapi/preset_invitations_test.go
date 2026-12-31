package uiapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type presetInviteFixture struct {
	handler http.Handler
	service *identity.Service
	db      *sql.DB
	owner   identity.BootstrapResult
	secret  string
	csrf    string
	mailer  *recordingMailer
}

func newPresetInviteFixture(t *testing.T) presetInviteFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	handler := New(service, "service-secret", "https://app.example",
		WithPresetInvitationDelivery(mailer, catalog, "https://app.example", true))
	return presetInviteFixture{handler: handler, service: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret, mailer: mailer}
}

func (f presetInviteFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/preset-invitations%s", f.owner.WorkspaceID, suffix)
}

func (f presetInviteFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f presetInviteFixture) actor(t *testing.T) identity.Principal {
	t.Helper()
	principal, err := f.service.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func TestPresetInvitationContextListsPresetsAndFeatures(t *testing.T) {
	f := newPresetInviteFixture(t)
	grants := identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}}
	controls := identity.ManagementPresetControls{Grants: &grants, Memberships: &identity.PresetLimit{Action: identity.PresetSet, Value: 4}}
	preset, err := f.service.SaveManagementPreset(context.Background(), f.actor(t),
		identity.ManagementPreset{Name: "Initial", Controls: controls}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	response := f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("context status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["workspaceName"] != "Alpha" || body["role"] != "owner" || body["modeEnabled"] != true {
		t.Fatalf("context facts: %v", body)
	}
	presets, _ := body["presets"].([]any)
	if len(presets) != 1 {
		t.Fatalf("presets = %v, want one saved preset", body["presets"])
	}
	saved, _ := presets[0].(map[string]any)
	if saved["name"] != "Initial" || saved["id"] != id.EncodeKey(id.TypeManagementPreset, preset.ID) {
		t.Fatalf("saved preset: %v", saved)
	}
}

type presetWorkspaceMailer struct {
	recordingMailer
	workspace string
}

func (*presetWorkspaceMailer) Available() bool { return false }

func (m *presetWorkspaceMailer) SendFor(ctx context.Context, workspace, to, subject, body string) error {
	m.workspace = workspace
	return m.Send(ctx, to, subject, body)
}

func TestPresetInvitationUsesWorkspaceWithoutInstanceMail(t *testing.T) {
	f := newPresetInviteFixture(t)
	mailer := &presetWorkspaceMailer{}
	h := &Handler{identity: f.service, presetMailer: mailer, presetDeliveryEnabled: true, presetPublicURL: "https://app.example"}
	warning := h.deliverPresetInvitation(t.Context(), f.owner.WorkspaceID, "recipient@example.com", "link", "secret")
	if warning != "" || mailer.workspace != f.owner.WorkspaceID.String() || len(mailer.sends) != 1 {
		t.Fatalf("warning=%q workspace=%q sends=%d", warning, mailer.workspace, len(mailer.sends))
	}
}

func TestPresetInvitationReviewSendAndStale(t *testing.T) {
	f := newPresetInviteFixture(t)
	controls := `{"grants":{"limits":{"exercise":true,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}},"memberships":{"action":"set","value":4}}`
	reviewBody := fmt.Sprintf(`{"email":"recipient@example.com","controls":%s}`, controls)

	response := f.request(http.MethodPost, f.path("/review"), reviewBody, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("review status = %d, want 200: %s", response.Code, response.Body.String())
	}
	token, _ := decodeJSON(t, response)["reviewToken"].(string)
	if token == "" {
		t.Fatalf("review token missing: %s", response.Body.String())
	}

	sendBody := fmt.Sprintf(`{"email":"recipient@example.com","controls":%s,"reviewToken":%q}`, controls, token)
	response = f.request(http.MethodPost, f.path("/send"), sendBody, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("send status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	link, _ := body["link"].(string)
	if !strings.HasPrefix(link, "https://app.example/managed-invitations/") {
		t.Fatalf("send link = %q, want managed-invitation link", link)
	}
	if body["deliveryWarning"] != nil {
		t.Fatalf("deliveryWarning = %v, want null with recording mailer", body["deliveryWarning"])
	}
	if len(f.mailer.sends) != 1 {
		t.Fatalf("mailer sends = %d, want 1", len(f.mailer.sends))
	}
	// Tokens are single-use: replaying the send is the stale-review state.
	response = f.request(http.MethodPost, f.path("/send"), sendBody, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("replayed send status = %d, want 409: %s", response.Code, response.Body.String())
	}
	problem := decodeJSON(t, response)
	if problem["code"] != "review-stale" {
		t.Fatalf("replayed send problem = %v, want review-stale", problem)
	}
}

func TestPresetInvitationValidationFields(t *testing.T) {
	f := newPresetInviteFixture(t)
	body := `{"email":"not-an-email","controls":{"memberships":{"action":"set","value":-1},"connection":"bogus","features":{"bogus":"set"}}}`
	response := f.request(http.MethodPost, f.path("/review"), body, f.secret, f.csrf)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("review status = %d, want 422: %s", response.Code, response.Body.String())
	}
	problem := decodeJSON(t, response)
	fields, _ := problem["fields"].(map[string]any)
	for _, key := range []string{"email", "memberships", "connection", "features"} {
		if fields[key] == nil {
			t.Fatalf("fields missing %q: %v", key, problem)
		}
	}
}

func TestPresetInvitationDeniedForNonManager(t *testing.T) {
	f := newPresetInviteFixture(t)
	viewerID := insertHomeViewer(t, f.db, f.owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := f.service.CreateSession(context.Background(), viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, suffix, body string }{
		{http.MethodGet, "", ""},
		{http.MethodPost, "/review", `{"email":"a@example.com","controls":{}}`},
		{http.MethodPost, "/send", `{"email":"a@example.com","controls":{},"reviewToken":"x"}`},
	} {
		response := f.request(tc.method, f.path(tc.suffix), tc.body, viewerSession.Secret, viewerSession.CSRFSecret)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s %s status = %d, want 403: %s", tc.method, tc.suffix, response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), `"presets"`) {
			t.Fatalf("%s %s leaked facts: %s", tc.method, tc.suffix, response.Body.String())
		}
	}
	if response := f.request(http.MethodGet, f.path(""), "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	if response := f.request(http.MethodPost, f.path("/review"), `{"email":"a@example.com","controls":{}}`, f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("no-CSRF status = %d, want 403", response.Code)
	}
}

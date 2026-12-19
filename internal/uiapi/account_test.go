package uiapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type accountFixture struct {
	handler http.Handler
	service *identity.Service
	session identity.NewSession
}

func newAccountFixture(t *testing.T) accountFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	var userID identity.UserID
	// Account routes need a live session, not a password or workspace.
	if err := db.QueryRowContext(ctx, `
		INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id
	`, "account@example.com").Scan(&userID); err != nil {
		t.Fatalf("seed account user: %v", err)
	}
	session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return accountFixture{handler: New(service, "service-secret", "https://app.example"), service: service, session: session}
}

func (f accountFixture) request(method, path, body string, csrf string, signedIn bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if signedIn {
		request.AddCookie(&http.Cookie{Name: "session", Value: f.session.Secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func TestAccountReturnsProfileAndNotificationPreferences(t *testing.T) {
	f := newAccountFixture(t)
	ctx := context.Background()
	if err := f.service.SetNotificationPreference(ctx, f.session.UserID, "security", false, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if response := f.request(http.MethodGet, "/account", "", "", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	response := f.request(http.MethodGet, "/account", "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	user, _ := body["user"].(map[string]any)
	if user["email"] != "account@example.com" || user["timezone"] != "UTC" || user["theme"] != "system" {
		t.Fatalf("user = %v, want seeded profile", user)
	}
	prefs, _ := body["notificationPreferences"].([]any)
	if len(prefs) != 1 {
		t.Fatalf("preferences = %v, want one stored preference", prefs)
	}
	pref, _ := prefs[0].(map[string]any)
	if pref["notificationType"] != "security" || pref["enabled"] != false || pref["scope"] != "user" {
		t.Fatalf("preference = %v, want security disabled user-scoped", pref)
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestAccountProfileUpdatePersistsAndValidates(t *testing.T) {
	f := newAccountFixture(t)
	ctx := context.Background()
	body := `{"displayName":"New Name","locale":"es","timezone":"America/Bogota","theme":"dark"}`
	if response := f.request(http.MethodPatch, "/account", body, "", true); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", response.Code)
	}
	if response := f.request(http.MethodPatch, "/account", body, f.session.CSRFSecret, false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	response := f.request(http.MethodPatch, "/account", body, f.session.CSRFSecret, true)
	if response.Code != http.StatusOK {
		t.Fatalf("valid update status = %d, want 200: %s", response.Code, response.Body.String())
	}
	updated := decodeJSON(t, response)
	if updated["displayName"] != "New Name" || updated["locale"] != "es" || updated["timezone"] != "America/Bogota" || updated["theme"] != "dark" {
		t.Fatalf("updated = %v, want submitted profile", updated)
	}
	profile, err := f.service.GetUserProfile(ctx, f.session.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.DisplayName != "New Name" || profile.Locale != "es" || profile.Timezone != "America/Bogota" || profile.Theme != "dark" {
		t.Fatalf("stored profile = %+v, want updated values", profile)
	}

	cases := []struct{ name, body, code string }{
		{"timezone", `{"displayName":"New Name","locale":"es","timezone":"Nowhere/Nope","theme":"dark"}`, "timezone-invalid"},
		{"locale", `{"displayName":"New Name","locale":"fr","timezone":"America/Bogota","theme":"dark"}`, "invalid-locale"},
		{"theme", `{"displayName":"New Name","locale":"es","timezone":"America/Bogota","theme":"neon"}`, "profile-invalid"},
		{"name", `{"displayName":"` + strings.Repeat("x", 121) + `","locale":"es","timezone":"America/Bogota","theme":"dark"}`, "profile-invalid"},
	}
	for _, tc := range cases {
		response := f.request(http.MethodPatch, "/account", tc.body, f.session.CSRFSecret, true)
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s status = %d, want 422: %s", tc.name, response.Code, response.Body.String())
		}
		if problem := decodeJSON(t, response); problem["code"] != tc.code {
			t.Fatalf("%s code = %v, want %s", tc.name, problem["code"], tc.code)
		}
	}
	profile, _ = f.service.GetUserProfile(ctx, f.session.UserID)
	if profile.Timezone != "America/Bogota" || profile.Theme != "dark" {
		t.Fatalf("profile after rejected updates = %+v, want unchanged valid values", profile)
	}
}

func TestAccountNotificationPreferenceUpdatePersistsAndValidates(t *testing.T) {
	f := newAccountFixture(t)
	ctx := context.Background()
	body := `{"notificationType":"system","enabled":false}`
	if response := f.request(http.MethodPatch, "/account/notification-preferences", body, "", true); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", response.Code)
	}
	response := f.request(http.MethodPatch, "/account/notification-preferences", body, f.session.CSRFSecret, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("valid update status = %d, want 204: %s", response.Code, response.Body.String())
	}
	prefs, err := f.service.GetNotificationPreferences(ctx, f.session.UserID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(prefs) != 1 || prefs[0].NotificationType != "system" || prefs[0].Enabled {
		t.Fatalf("stored preferences = %+v, want system disabled", prefs)
	}
	response = f.request(http.MethodPatch, "/account/notification-preferences", `{"notificationType":"bogus","enabled":true}`, f.session.CSRFSecret, true)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid type status = %d, want 422: %s", response.Code, response.Body.String())
	}
	if problem := decodeJSON(t, response); problem["code"] != "notification-preference-invalid" {
		t.Fatalf("code = %v, want notification-preference-invalid", problem["code"])
	}
}

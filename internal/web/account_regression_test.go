package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestAccountProfileFailurePreservesDraft(t *testing.T) {
	raw, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	form := url.Values{"csrf": {csrf}, "display_name": {"Draft name"}, "timezone": {"Not/A_Timezone"}, "theme": {"dark"}, "locale": {"es"}}
	invalid := request(raw.Routes(), http.MethodPost, "/account/profile", form, cookies, nil)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), `value="Draft name"`) || !strings.Contains(invalid.Body.String(), `value="Not/A_Timezone"`) || !strings.Contains(invalid.Body.String(), "Enter a valid time zone") {
		t.Fatalf("invalid profile did not retain draft or explain time zone: status %d", invalid.Code)
	}
	invalidSpanish := request(raw.Routes(), http.MethodPost, "/account/profile", form, cookies, map[string]string{"Accept-Language": "es"})
	if invalidSpanish.Code != http.StatusUnprocessableEntity || !strings.Contains(invalidSpanish.Body.String(), "Ingresa una zona horaria válida") {
		t.Fatalf("invalid time zone Spanish feedback: status %d", invalidSpanish.Code)
	}
	for _, tc := range []struct{ field, value string }{
		{"theme", "invalid"},
		{"locale", "invalid"},
		{"display_name", strings.Repeat("x", 121)},
	} {
		other := url.Values{"csrf": {csrf}, "display_name": {"Draft name"}, "timezone": {"UTC"}, "theme": {"dark"}, "locale": {""}}
		other.Set(tc.field, tc.value)
		response := request(raw.Routes(), http.MethodPost, "/account/profile", other, cookies, nil)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "The account settings are invalid.") || strings.Contains(response.Body.String(), "Enter a valid time zone") {
			t.Fatalf("invalid %s feedback: status %d", tc.field, response.Code)
		}
	}
	valid := url.Values{"csrf": {csrf}, "display_name": {"Valid name"}, "timezone": {"America/Bogota"}, "theme": {"dark"}, "locale": {""}}
	saved := request(raw.Routes(), http.MethodPost, "/account/profile", valid, cookies, nil)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("valid time zone status = %d", saved.Code)
	}
	profile, err := auth.GetUserProfile(context.Background(), owner.UserID)
	if err != nil || profile.Timezone != "America/Bogota" {
		t.Fatalf("valid time zone not saved: %+v, %v", profile, err)
	}
	if _, err := db.Exec(`CREATE TRIGGER account_profile_failure BEFORE UPDATE OF display_name ON users BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	form.Set("timezone", "America/Bogota")
	failed := request(raw.Routes(), http.MethodPost, "/account/profile", form, cookies, nil)
	body := failed.Body.String()
	if failed.Code != http.StatusInternalServerError || !strings.Contains(body, `value="Draft name"`) || !strings.Contains(body, `value="America/Bogota"`) || strings.Contains(body, "private storage failure") || strings.Contains(body, "The account settings are invalid.") {
		t.Fatalf("profile storage failure lost draft or exposed incorrect error: status %d", failed.Code)
	}
	profile, err = auth.GetUserProfile(context.Background(), owner.UserID)
	if err != nil || profile.DisplayName == "Draft name" || profile.DisplayName != "Valid name" || profile.Timezone != "America/Bogota" {
		t.Fatalf("failed profile save changed data: %+v, %v", profile, err)
	}
}

func TestAccountNotificationValidationAndSaveFailure(t *testing.T) {
	raw, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	for _, form := range []url.Values{
		{"csrf": {csrf}, "notification_type": {"system"}, "enabled": {"invalid"}},
		{"csrf": {csrf}, "notification_type": {"unknown"}, "enabled": {"true"}},
	} {
		response := request(raw.Routes(), http.MethodPost, "/account/notifications", form, cookies, nil)
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid preference status = %d", response.Code)
		}
	}
	if _, err := db.Exec(`CREATE TRIGGER account_notification_failure BEFORE INSERT ON user_notification_preferences BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	failed := request(raw.Routes(), http.MethodPost, "/account/notifications", url.Values{"csrf": {csrf}, "notification_type": {"system"}, "enabled": {"false"}}, cookies, nil)
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "private storage failure") || strings.Contains(failed.Body.String(), "The notification preference is invalid.") ||
		!strings.Contains(failed.Body.String(), `<option selected value="system">`) || !strings.Contains(failed.Body.String(), `<option selected value="false">`) {
		t.Fatalf("notification storage failure status = %d", failed.Code)
	}
	preferences, err := auth.GetNotificationPreferences(context.Background(), owner.UserID, 0)
	if err != nil || len(preferences) != 0 {
		t.Fatalf("invalid or failed preference changed data: %+v, %v", preferences, err)
	}
}

func TestAccountPasswordRequiresLocalSessionAndNeverEchoesSecrets(t *testing.T) {
	handler, auth, _, owner := testWeb(t, 10)
	ctx := context.Background()
	session, err := auth.CreateSession(ctx, owner.UserID, "oidc", "company", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	form := url.Values{"csrf": {session.CSRFSecret}, "current_password": {"long-enough-password"}, "new_password": {"replacement-password"}, "password_confirmation": {"replacement-password"}}
	page := request(handler, http.MethodGet, "/account", nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), `action="/account/password"`) {
		t.Fatalf("OIDC account exposes password form: status %d", page.Code)
	}
	response := request(handler, http.MethodPost, "/account/password", form, cookies, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("OIDC password change status = %d", response.Code)
	}
	if _, err := auth.AuthenticateLocal(ctx, "owner@example.com", "long-enough-password"); err != nil {
		t.Fatal("OIDC request changed the local password", err)
	}
	localCookies, csrf := noJSSession(t, auth, owner.UserID)
	form.Set("csrf", csrf)
	form.Set("password_confirmation", "different-secret")
	failed := request(handler, http.MethodPost, "/account/password", form, localCookies, nil)
	if failed.Code != http.StatusUnprocessableEntity || strings.Contains(failed.Body.String(), "long-enough-password") || strings.Contains(failed.Body.String(), "replacement-password") || strings.Contains(failed.Body.String(), "different-secret") {
		t.Fatalf("password validation exposed a secret: status %d", failed.Code)
	}
}

func TestAccountPasswordSaveFailureDoesNotExposeSecrets(t *testing.T) {
	raw, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	if _, err := db.Exec(`CREATE TRIGGER account_password_failure BEFORE UPDATE OF password_hash ON users BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	response := request(raw.Routes(), http.MethodPost, "/account/password", url.Values{
		"csrf": {csrf}, "current_password": {"long-enough-password"},
		"new_password": {"replacement-password"}, "password_confirmation": {"replacement-password"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusInternalServerError || strings.Contains(body, "private storage failure") ||
		strings.Contains(body, "long-enough-password") || strings.Contains(body, "replacement-password") ||
		strings.Contains(body, "Check your current password and password requirements") {
		t.Fatalf("password save failure status = %d", response.Code)
	}
	if _, err := auth.AuthenticateLocal(context.Background(), "owner@example.com", "long-enough-password"); err != nil {
		t.Fatal("failed save changed the password", err)
	}
}

package web

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func TestSessionsStaleRevocationAndSensitiveValues(t *testing.T) {
	h, auth, _, owner := testWeb(t, 10)
	ctx := context.Background()
	current, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: current.Secret}, {Name: "csrf", Value: current.CSRFSecret}}
	page := request(h, http.MethodGet, "/sessions", nil, cookies, nil)
	for _, secret := range []string{current.Secret, other.Secret, other.CSRFSecret} {
		if strings.Contains(page.Body.String(), secret) {
			t.Fatal("session page exposed a session or another session's CSRF secret")
		}
	}
	form := url.Values{"csrf": {current.CSRFSecret}}
	first := request(h, http.MethodPost, "/sessions/"+other.ID, form, cookies, nil)
	if first.Code != http.StatusSeeOther {
		t.Fatalf("first revoke status = %d", first.Code)
	}
	for _, tc := range []struct {
		locale  string
		message string
		link    string
	}{
		{"en", "This session is no longer available.", "Return to sessions"},
		{"es", "Esta sesión ya no está disponible.", "Volver a sesiones"},
	} {
		var firstBody string
		for _, id := range []string{other.ID, "missing-session"} {
			localeCookies := append(append([]*http.Cookie(nil), cookies...), &http.Cookie{Name: "locale", Value: tc.locale})
			response := request(h, http.MethodPost, "/sessions/"+id, form, localeCookies, nil)
			if response.Code != http.StatusConflict {
				t.Fatalf("%s stale revoke status = %d, want 409", tc.locale, response.Code)
			}
			body := response.Body.String()
			if !strings.Contains(body, tc.message) || !strings.Contains(body, tc.link) || !strings.Contains(body, `href="/sessions"`) {
				t.Fatalf("%s stale revoke missing localized recovery", tc.locale)
			}
			for _, sensitive := range []string{id, current.ID, current.Secret, current.CSRFSecret, other.Secret, other.CSRFSecret} {
				if strings.Contains(body, sensitive) {
					t.Fatal("stale revoke response exposed a session ID or secret")
				}
			}
			if firstBody != "" && body != firstBody {
				t.Fatal("missing and revoked sessions produced different responses")
			}
			firstBody = body
		}
	}
	if _, err := auth.AuthenticateSession(ctx, current.Secret); err != nil {
		t.Fatalf("stale revoke invalidated current session: %v", err)
	}
	if _, err := auth.AuthenticateSession(ctx, other.Secret); !errors.Is(err, identity.ErrInvalidSession) {
		t.Fatalf("revoked session authentication = %v", err)
	}
}

func TestSessionsListServiceFailure(t *testing.T) {
	h, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	current, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE sessions SET created_at = ? WHERE id = ?", "private-invalid-timestamp", other.ID); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: current.Secret}, {Name: "csrf", Value: current.CSRFSecret}}
	response := request(h.Routes(), http.MethodGet, "/sessions", nil, cookies, nil)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("list service failure status = %d, want 500", response.Code)
	}
	for _, sensitive := range []string{"private-invalid-timestamp", current.Secret, other.Secret} {
		if strings.Contains(response.Body.String(), sensitive) {
			t.Fatal("list service failure exposed sensitive data")
		}
	}
}

func TestSessionsRevokeServiceFailure(t *testing.T) {
	h, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	current, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_session_revoke BEFORE UPDATE OF revoked_at ON sessions BEGIN SELECT RAISE(ABORT, 'private-storage-error'); END`); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: current.Secret}, {Name: "csrf", Value: current.CSRFSecret}}
	response := request(h.Routes(), http.MethodPost, "/sessions/"+other.ID, url.Values{"csrf": {current.CSRFSecret}}, cookies, nil)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("revoke service failure status = %d, want 500", response.Code)
	}
	for _, sensitive := range []string{"private-storage-error", current.Secret, other.Secret} {
		if strings.Contains(response.Body.String(), sensitive) {
			t.Fatal("revoke service failure exposed sensitive data")
		}
	}
	if _, err := auth.AuthenticateSession(ctx, other.Secret); err != nil {
		t.Fatalf("failed revocation invalidated session: %v", err)
	}
}

func TestSessionsLookupServiceFailureIsNotAnInvalidSession(t *testing.T) {
	_, auth, _, owner, db := testWebWithMFARawDB(t, 10, false)
	ctx := context.Background()
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE sessions RENAME COLUMN oidc_provider_id TO unavailable_provider`); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.RevokeSession(ctx, owner.UserID, session.ID, identity.AuditContext{}); err == nil || errors.Is(err, identity.ErrInvalidSession) {
		t.Fatalf("session lookup failure was reported as invalid: %v", err)
	}
}

func TestSessionsExpirationBoundary(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.January, 2, 12, 0, 0, 0, time.UTC)
	data := viewmodel.PageData{Locale: "en", Catalog: catalog, Sessions: []identity.Session{{
		ID: "at-expiration", AuthMethod: "local", CreatedAt: now.Add(-time.Hour), ExpiresAt: now,
	}}}
	var body bytes.Buffer
	if err := sessionsPage(data, "", now).Render(context.Background(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "Expired") || strings.Contains(body.String(), `action="/sessions/at-expiration"`) {
		t.Fatal("session at expiration must be expired and not revocable")
	}
}

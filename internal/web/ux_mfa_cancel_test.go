package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestMFACancelRevokesOnlyCurrentChallenge(t *testing.T) {
	ctx := t.Context()
	handler, auth, _, owner := testWebWithMFA(t, 10, true)
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := auth.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, webTOTPCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	challenge, err := auth.BeginMFALogin(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.BeginMFALogin(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	challengeCookie := &http.Cookie{Name: "mfa_challenge", Value: challenge.Token}
	page := request(handler, http.MethodGet, "/mfa", nil, []*http.Cookie{challengeCookie}, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `action="/mfa/cancel"`) {
		t.Fatalf("MFA page status = %d or cancel form missing", page.Code)
	}
	csrf := responseCookie(page, "mfa_csrf")
	cookies := []*http.Cookie{challengeCookie, csrf, {Name: "mfa_return_to", Value: "/account"}}
	denied := request(handler, http.MethodPost, "/mfa/cancel", url.Values{"csrf": {"incorrect"}}, cookies, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF status = %d", denied.Code)
	}
	if _, err := auth.MFALoginOptions(ctx, challenge.Token); err != nil {
		t.Fatalf("invalid CSRF canceled challenge: %v", err)
	}
	cancel := request(handler, http.MethodPost, "/mfa/cancel", url.Values{"csrf": {csrf.Value}}, cookies, nil)
	if cancel.Code != http.StatusSeeOther || cancel.Header().Get("Location") != "/login" {
		t.Fatalf("cancel status = %d, location = %q", cancel.Code, cancel.Header().Get("Location"))
	}
	login := request(handler, http.MethodGet, cancel.Header().Get("Location"), nil, nil, nil)
	if login.Code != http.StatusOK || strings.Contains(login.Body.String(), "The verification attempt ended.") {
		t.Fatal("cancel did not return to login without an expiration notice")
	}
	for _, name := range []string{"mfa_challenge", "mfa_csrf", "mfa_return_to"} {
		if cookie := responseCookie(cancel, name); cookie.MaxAge != -1 {
			t.Errorf("%s cookie was not cleared", name)
		}
	}
	if responseCookie(cancel, "session").Value != "" {
		t.Fatal("cancel issued a session")
	}
	replay := request(handler, http.MethodPost, "/mfa/totp", url.Values{
		"csrf": {csrf.Value}, "code": {webTOTPCode(enrollment.Secret, time.Now())},
	}, cookies, nil)
	if replay.Code != http.StatusSeeOther || replay.Header().Get("Location") != "/login?mfa=ended" || responseCookie(replay, "session").Value != "" {
		t.Fatalf("canceled challenge replay status = %d, location = %q", replay.Code, replay.Header().Get("Location"))
	}
	if _, err := auth.MFALoginOptions(ctx, other.Token); err != nil {
		t.Fatalf("cancel affected another challenge: %v", err)
	}
}

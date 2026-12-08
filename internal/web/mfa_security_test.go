package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestExpiredMFAChallengeReturnsToLogin(t *testing.T) {
	handler, _, _, _ := testWebWithMFA(t, 10, true)
	cookies := []*http.Cookie{
		{Name: "mfa_challenge", Value: "invalid-challenge"},
		{Name: "mfa_csrf", Value: "csrf-token"},
		{Name: "mfa_return_to", Value: "/security"},
	}
	for _, path := range []string{"/mfa/totp", "/mfa/recovery"} {
		t.Run(path, func(t *testing.T) {
			response := request(handler, http.MethodPost, path, url.Values{"csrf": {"csrf-token"}, "code": {"invalid"}}, cookies, nil)
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login?mfa=ended" {
				t.Fatalf("expired challenge: status %d, location %q", response.Code, response.Header().Get("Location"))
			}
			for _, name := range []string{"mfa_challenge", "mfa_csrf", "mfa_return_to"} {
				cookie := responseCookie(response, name)
				if cookie == nil || cookie.MaxAge >= 0 {
					t.Errorf("challenge cookie %q was not cleared", name)
				}
			}
			for _, tc := range []struct{ locale, notice string }{
				{"en", "The verification attempt ended."},
				{"es", "El intento de verificación terminó."},
			} {
				login := request(handler, http.MethodGet, response.Header().Get("Location"), nil, nil, map[string]string{"Accept-Language": tc.locale})
				if login.Code != http.StatusOK || !strings.Contains(login.Body.String(), tc.notice) || !strings.Contains(login.Body.String(), `action="/login"`) {
					t.Errorf("%s login missing notice or retry form: %d", tc.locale, login.Code)
				}
			}
		})
	}
}

func TestMFALockoutOffersLoginRetry(t *testing.T) {
	ctx := t.Context()
	webHandler, auth, _, owner, db := testWebWithMFARawDB(t, 10, true)
	handler := webHandler.Routes()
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
	expired, err := auth.BeginMFALogin(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE mfa_challenges SET expires_at = ? WHERE purpose = ?", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), "login"); err != nil {
		t.Fatal(err)
	}
	expiredPage := request(handler, http.MethodGet, "/mfa", nil, []*http.Cookie{{Name: "mfa_challenge", Value: expired.Token}}, nil)
	if expiredPage.Code != http.StatusSeeOther || expiredPage.Header().Get("Location") != "/login?mfa=ended" {
		t.Fatalf("expired challenge: status %d, location %q", expiredPage.Code, expiredPage.Header().Get("Location"))
	}
	challenge, err := auth.BeginMFALogin(ctx, owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	challengeCookie := &http.Cookie{Name: "mfa_challenge", Value: challenge.Token}
	page := request(handler, http.MethodGet, "/mfa", nil, []*http.Cookie{challengeCookie}, nil)
	csrf := responseCookie(page, "mfa_csrf")
	cookies := []*http.Cookie{challengeCookie, csrf, {Name: "mfa_return_to", Value: "/security"}}
	for attempt := 1; attempt <= 5; attempt++ {
		response := request(handler, http.MethodPost, "/mfa/totp", url.Values{"csrf": {csrf.Value}, "code": {"invalid"}}, cookies, nil)
		if attempt < 5 {
			if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "The verification code is invalid.") {
				t.Fatalf("attempt %d: status %d, missing invalid-code notice", attempt, response.Code)
			}
			continue
		}
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login?mfa=ended" {
			t.Fatalf("lockout: status %d, location %q", response.Code, response.Header().Get("Location"))
		}
		for _, name := range []string{"mfa_challenge", "mfa_csrf", "mfa_return_to"} {
			if responseCookie(response, name).MaxAge != -1 {
				t.Errorf("lockout did not clear %s", name)
			}
		}
		if responseCookie(response, "session").Value != "" {
			t.Fatal("lockout issued a session")
		}
		login := request(handler, http.MethodGet, response.Header().Get("Location"), nil, nil, nil)
		if !strings.Contains(login.Body.String(), "The verification attempt ended.") || !strings.Contains(login.Body.String(), "Sign in again to retry.") {
			t.Fatal("login did not explain how to retry")
		}
		loginCSRF := responseCookie(login, "login_csrf")
		retry := request(handler, http.MethodPost, "/login", url.Values{
			"csrf": {loginCSRF.Value}, "email": {"owner@example.com"}, "password": {"long-enough-password"},
		}, []*http.Cookie{loginCSRF}, nil)
		if retry.Code != http.StatusSeeOther || retry.Header().Get("Location") != "/mfa" {
			t.Fatalf("retry: status %d, location %q", retry.Code, retry.Header().Get("Location"))
		}
		retryChallenge := responseCookie(retry, "mfa_challenge")
		retryPage := request(handler, http.MethodGet, "/mfa", nil, []*http.Cookie{retryChallenge}, nil)
		retryCSRF := responseCookie(retryPage, "mfa_csrf")
		verified := request(handler, http.MethodPost, "/mfa/totp", url.Values{
			"csrf": {retryCSRF.Value}, "code": {webTOTPCode(enrollment.Secret, time.Now().Add(30*time.Second))},
		}, []*http.Cookie{retryChallenge, retryCSRF, responseCookie(retry, "mfa_return_to")}, nil)
		if verified.Code != http.StatusSeeOther || responseCookie(verified, "session").Value == "" {
			t.Fatalf("valid retry: status %d, session issued %v", verified.Code, responseCookie(verified, "session").Value != "")
		}
	}
}

func TestMFAOptionsFailurePreservesChallenge(t *testing.T) {
	webHandler, auth, _, owner, db := testWebWithMFARawDB(t, 10, true)
	handler := webHandler.Routes()
	session, err := auth.CreateSession(t.Context(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := auth.BeginTOTPEnrollment(t.Context(), owner.UserID, session.ID, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CompleteTOTPEnrollment(t.Context(), session.ID, enrollment.Challenge, webTOTPCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	challenge, err := auth.BeginMFALogin(t.Context(), owner.UserID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "DROP TABLE mfa_passkeys"); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{
		{Name: "mfa_challenge", Value: challenge.Token},
		{Name: "mfa_csrf", Value: "csrf-token"},
		{Name: "mfa_return_to", Value: "/security"},
	}
	for _, tc := range []struct {
		method string
		path   string
		form   url.Values
	}{
		{http.MethodGet, "/mfa", nil},
		{http.MethodPost, "/mfa/totp", url.Values{"csrf": {"csrf-token"}, "code": {"invalid"}}},
		{http.MethodPost, "/mfa/recovery", url.Values{"csrf": {"csrf-token"}, "code": {"invalid"}}},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			response := request(handler, tc.method, tc.path, tc.form, cookies, nil)
			if response.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
			}
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == "mfa_challenge" || cookie.Name == "mfa_csrf" || cookie.Name == "mfa_return_to" {
					t.Errorf("transient failure changed %q cookie", cookie.Name)
				}
			}
		})
	}
}

func TestMFAChallengeStorageFailurePreservesCookies(t *testing.T) {
	webHandler, _, _, _, db := testWebWithMFARawDB(t, 10, true)
	handler := webHandler.Routes()
	if _, err := db.ExecContext(t.Context(), "DROP TABLE mfa_challenges"); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{
		{Name: "mfa_challenge", Value: "challenge-token"},
		{Name: "mfa_csrf", Value: "csrf-token"},
		{Name: "mfa_return_to", Value: "/security"},
	}
	for _, tc := range []struct {
		method string
		path   string
		form   url.Values
	}{
		{http.MethodGet, "/mfa", nil},
		{http.MethodPost, "/mfa/totp", url.Values{"csrf": {"csrf-token"}, "code": {"invalid"}}},
		{http.MethodPost, "/mfa/recovery", url.Values{"csrf": {"csrf-token"}, "code": {"invalid"}}},
		{http.MethodPost, "/mfa/passkey", nil},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			response := request(handler, tc.method, tc.path, tc.form, cookies, map[string]string{"X-MFA-CSRF": "csrf-token"})
			if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "mfa_challenges") {
				t.Fatalf("storage failure returned status %d or exposed storage details", response.Code)
			}
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == "mfa_challenge" || cookie.Name == "mfa_csrf" || cookie.Name == "mfa_return_to" {
					t.Errorf("storage failure changed %q cookie", cookie.Name)
				}
			}
		})
	}
}

func TestEnrollmentKeepsOneTimeSecretsWhenSecurityDetailsFail(t *testing.T) {
	webHandler, auth, _, owner, db := testWebWithMFARawDB(t, 10, true)
	handler := webHandler.Routes()
	session, err := auth.CreateSession(t.Context(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	if _, err := db.ExecContext(t.Context(), "DROP TABLE mfa_passkeys"); err != nil {
		t.Fatal(err)
	}
	start := request(handler, http.MethodPost, "/security/totp/start", url.Values{
		"csrf": {session.CSRFSecret}, "password": {"long-enough-password"},
	}, cookies, nil)
	if start.Code != http.StatusOK || start.Header().Get("Cache-Control") != "no-store" || !strings.Contains(start.Body.String(), "Security details could not be loaded.") {
		t.Fatalf("enrollment start: status %d, cache %q", start.Code, start.Header().Get("Cache-Control"))
	}
	secret := regexp.MustCompile(`<code class="break-all">([^<]+)</code>`).FindStringSubmatch(start.Body.String())
	challenge := regexp.MustCompile(`name="challenge" value="([^"]+)"`).FindStringSubmatch(start.Body.String())
	if len(secret) != 2 || len(challenge) != 2 {
		t.Fatal("enrollment secret or completion form missing after status failure")
	}
	complete := request(handler, http.MethodPost, "/security/totp/complete", url.Values{
		"csrf": {session.CSRFSecret}, "challenge": {challenge[1]}, "code": {webTOTPCode(secret[1], time.Now())},
	}, cookies, nil)
	codes := regexp.MustCompile(`[A-Z0-9_-]{5}-[A-Z0-9_-]{5}`).FindAllString(complete.Body.String(), -1)
	if complete.Code != http.StatusOK || complete.Header().Get("Cache-Control") != "no-store" || len(codes) == 0 || !strings.Contains(complete.Body.String(), "Security details could not be loaded.") {
		t.Fatalf("enrollment completion: status %d, cache %q, recovery codes %d", complete.Code, complete.Header().Get("Cache-Control"), len(codes))
	}
	if strings.Contains(complete.Body.String(), secret[1]) || strings.Contains(complete.Body.String(), session.Secret) {
		t.Fatal("enrollment completion exposed the authenticator or session secret")
	}
	replay := request(handler, http.MethodPost, "/security/totp/complete", url.Values{
		"csrf": {session.CSRFSecret}, "challenge": {challenge[1]}, "code": {webTOTPCode(secret[1], time.Now())},
	}, cookies, nil)
	page := request(handler, http.MethodGet, "/security", nil, cookies, nil)
	if replay.Code != http.StatusUnauthorized || strings.Contains(replay.Body.String(), codes[0]) || strings.Contains(page.Body.String(), codes[0]) || strings.Contains(page.Body.String(), secret[1]) {
		t.Fatal("one-time enrollment material was shown again")
	}
}

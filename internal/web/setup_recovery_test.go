package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSetupFailurePreservesNonSecretFieldsAndAllowsRetry(t *testing.T) {
	for _, failure := range []string{"expired", "invalid token"} {
		t.Run(failure, func(t *testing.T) {
			handler, _ := testUnbootstrappedWeb(t, "correct-setup-token")
			page := request(handler, http.MethodGet, "/setup", nil, nil, nil)
			csrf := responseCookie(page, "setup_csrf")
			if page.Code != http.StatusOK || csrf == nil {
				t.Fatalf("setup page status = %d, csrf = %v", page.Code, csrf)
			}
			if !strings.Contains(page.Body.String(), `<form action="/setup" method="post"`) ||
				strings.Count(page.Body.String(), `<fieldset data-step>`) != 2 ||
				!strings.Contains(page.Body.String(), `type="submit"`) {
				t.Fatal("setup form is not usable before JavaScript enhancement")
			}
			values := url.Values{
				"csrf": {csrf.Value}, "setup_token": {"wrong-secret-token"},
				"email": {"owner@example.com"}, "workspace": {"Retained workspace"},
				"workspace_locale": {"es"}, "password": {"secret-password-value"},
				"password_confirmation": {"secret-password-value"},
			}
			cookies := []*http.Cookie{csrf}
			if failure == "expired" {
				values.Set("csrf", "expired")
			}
			response := request(handler, http.MethodPost, "/setup", values, cookies, nil)
			body := response.Body.String()
			if response.Code != http.StatusForbidden {
				t.Fatalf("failure status = %d", response.Code)
			}
			for _, expected := range []string{`value="owner@example.com"`, `value="Retained workspace"`, `<option selected value="es"`} {
				if !strings.Contains(body, expected) {
					t.Errorf("failure response missing %q", expected)
				}
			}
			for _, secret := range []string{"wrong-secret-token", "secret-password-value"} {
				if strings.Contains(body, secret) {
					t.Errorf("failure response exposed %q", secret)
				}
			}
			csrf = responseCookie(response, "setup_csrf")
			if csrf == nil || !strings.Contains(body, `name="csrf" value="`+csrf.Value+`"`) {
				t.Fatal("failure response did not provide a usable form token")
			}
			values.Set("csrf", csrf.Value)
			values.Set("setup_token", "correct-setup-token")
			created := request(handler, http.MethodPost, "/setup", values, []*http.Cookie{csrf}, nil)
			if created.Code != http.StatusSeeOther || created.Header().Get("Location") != "/login" {
				t.Fatalf("retry status = %d, location = %q", created.Code, created.Header().Get("Location"))
			}
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				unavailable := request(handler, method, "/setup", values, []*http.Cookie{csrf}, nil)
				if unavailable.Code != http.StatusNotFound {
					t.Errorf("%s setup after completion status = %d", method, unavailable.Code)
				}
			}
		})
	}
}

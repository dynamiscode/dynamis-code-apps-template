//go:build browser

package ssrtest

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func TestSSRSettingsIdentityNative(t *testing.T) {
	origin, _, _ := startInvitationProofApp(t, "generated")
	fixture := newFixture(t, fixtureNone)
	tab := fixture.newTab(t, 1280, 900, "")
	call(t, tab, network.Enable, network.EnableParams{})
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	var mu sync.Mutex
	var addresses []string
	var recoveryPolicies []string
	_ = chromedp.Listen(tab, func(event any) {
		if request, ok := event.(*network.EventRequestWillBeSent); ok {
			mu.Lock()
			addresses = append(addresses, request.Request.URL)
			mu.Unlock()
		}
		if response, ok := event.(*network.EventResponseReceived); ok && response.Type == network.ResourceTypeDocument && response.Response.Status == 422 {
			for key, value := range response.Response.Headers {
				if strings.EqualFold(key, "referrer-policy") {
					if policy, ok := value.(string); ok {
						mu.Lock()
						recoveryPolicies = append(recoveryPolicies, policy)
						mu.Unlock()
					}
				}
			}
		}
	})
	run(t, tab, chromedp.Navigate(origin+"/login"))
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "sign-in did not complete")

	invitations := origin + "/workspaces/1/settings/invitations"
	run(t, tab, chromedp.Navigate(invitations))
	fill(t, tab, "#invite-email", "native-retry@example.com")
	click(t, tab, `form:has(#invite-email) button[type="submit"]`)
	waitVisible(t, tab, `[role="alert"]`)
	if got := eval[string](t, tab, `document.querySelector('input[name="email"]').value`); got != "native-retry@example.com" {
		t.Fatalf("invitation retry email = %q", got)
	}
	run(t, tab, chromedp.SetValue(`select[name="role"]`, "admin"))
	if got := eval[string](t, tab, `document.querySelector('select[name="role"]').value`); got != "admin" {
		t.Fatalf("selected invitation role = %q", got)
	}
	click(t, tab, `form button[type="submit"]`)
	eventually(t, tab, `document.body.textContent.includes('Copy this invitation link')`, "invitation retry did not succeed")
	invitationLink := eval[string](t, tab, `document.querySelector('input[readonly]').value`)
	invitationURL, err := url.Parse(invitationLink)
	if err != nil || invitationURL.Path == "" {
		t.Fatal("invitation link missing or invalid")
	}
	invitationSecret := invitationURL.Path[strings.LastIndex(invitationURL.Path, "/")+1:]
	if invitationSecret == "" {
		t.Fatal("invitation secret missing")
	}

	tokens := origin + "/workspaces/1/settings/tokens"
	run(t, tab, chromedp.Navigate(tokens))
	csrf := eval[string](t, tab, `document.querySelector('form:has(#token-name) input[name="csrf"]').value`)
	cookies := call(t, tab, network.GetCookies, network.GetCookiesParams{URLs: []string{origin}})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, endpoint := range []string{"invitations", "members", "tokens", "member-tokens", "provisioning"} {
		for _, test := range []struct {
			name, origin, csrf string
			anonymous          bool
		}{
			{"cross-origin", "https://evil.example", csrf, false},
			{"null-origin", "null", csrf, false},
			{"missing-origin", "", csrf, false},
			{"invalid-csrf", origin, "invalid", false},
			{"anonymous", origin, csrf, true},
		} {
			t.Run(endpoint+"/"+test.name, func(t *testing.T) {
				body := url.Values{"action": {"create"}, "operation": {"create"}, "name": {"rejected"}, "scope": {"workspace:read"}, "csrf": {test.csrf}}
				req, err := http.NewRequest(http.MethodPost, origin+"/workspaces/1/settings/"+endpoint, strings.NewReader(body.Encode()))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				if test.origin != "" {
					req.Header.Set("Origin", test.origin)
				}
				if !test.anonymous {
					for _, cookie := range cookies.Cookies {
						req.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
					}
				}
				response, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				response.Body.Close()
				want := http.StatusForbidden
				if test.anonymous && endpoint != "provisioning" {
					want = http.StatusSeeOther
				}
				if response.StatusCode != want {
					t.Fatalf("status = %d, want %d", response.StatusCode, want)
				}
			})
		}
	}
	fill(t, tab, "#token-name", "native-retry-token")
	click(t, tab, `form:has(#token-name) button[type="submit"]`)
	waitVisible(t, tab, `[role="alert"]`)
	if got := eval[string](t, tab, `document.querySelector('input[name="name"]').value`); got != "native-retry-token" {
		t.Fatalf("token retry name = %q", got)
	}
	click(t, tab, `input[name="scope"][value="workspace:read"]`)
	click(t, tab, `form button[type="submit"]`)
	eventually(t, tab, `document.body.textContent.includes('Copy this token now')`, "token retry did not succeed")
	secret := eval[string](t, tab, `document.querySelector('code').textContent`)
	if secret == "" {
		t.Fatal("token secret missing")
	}
	run(t, tab, chromedp.Navigate(tokens))
	eventually(t, tab, `document.body.textContent.includes('native-retry-token')`, "created token missing from list")
	if eval[bool](t, tab, `document.documentElement.outerHTML.includes(`+jsString(secret)+`)`) {
		t.Fatal("token secret appeared in token list")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(recoveryPolicies) != 2 || recoveryPolicies[0] != "same-origin" || recoveryPolicies[1] != "same-origin" {
		t.Errorf("recovery referrer policies = %v, want same-origin for both forms", recoveryPolicies)
	}
	for _, address := range addresses {
		if strings.Contains(address, secret) {
			t.Error("token secret appeared in request URL")
		}
		if strings.Contains(address, invitationSecret) {
			t.Error("invitation secret appeared in request URL")
		}
	}
}

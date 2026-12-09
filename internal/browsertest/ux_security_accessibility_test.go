//go:build browser

package browsertest

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
)

func TestUXSecurityEnrollmentAndLockedChallengeRecovery(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "security.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewServiceWithMFA(db, cfg.Database.Driver, identity.MFAConfig{
		Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"),
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"}, DisplayName: "Test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Test"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	tab := fixture.newTab(t, 320, 800, "")
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	navigate(t, tab, "/security")
	fill(t, tab, "#totp-password", fixturePassword)
	click(t, tab, `form[action="/security/totp/start"] button[type="submit"]`)
	waitVisible(t, tab, `form[action="/security/totp/complete"]`)
	if !eval[bool](t, tab, `(() => { const input = document.querySelector('#totp-enrollment-code'); return input && [...input.labels].some(label => label.innerText.trim()) && input.autocomplete === 'one-time-code'; })()`) {
		t.Fatal("authenticator enrollment code has no visible label or one-time-code semantics")
	}
	secret := eval[string](t, tab, `document.querySelector('section[aria-labelledby="security-mfa-heading"] p code').textContent.trim()`)
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal("authenticator setup value is invalid")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 15
	code := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1000000
	fill(t, tab, "#totp-enrollment-code", fmt.Sprintf("%06d", code))
	enrollmentCtx, cancel := context.WithTimeout(tab, actionWait)
	defer cancel()
	if err := chromedp.Do(enrollmentCtx, chromedp.Click(`form[action="/security/totp/complete"] button[type="submit"]`), chromedp.WaitVisible(".mockup-code")); err != nil {
		t.Fatal("authenticator enrollment did not display recovery codes")
	}
	if !eval[bool](t, tab, `(() => {
		const block = document.querySelector('.mockup-code');
		const heading = block?.previousElementSibling?.previousElementSibling;
		const lines = [...block.querySelectorAll('pre code')];
		return heading?.tagName === 'H3' && /recovery codes/i.test(heading.innerText) &&
			/store.*securely/i.test(block.previousElementSibling.innerText) && lines.length > 1 &&
			lines.every(line => { const r = line.getBoundingClientRect(); const style = getComputedStyle(line); return line.innerText.trim() && r.width > 0 && r.height > 0 && r.left >= 0 && r.right <= innerWidth && style.visibility === 'visible'; });
	})()`) {
		t.Fatal("recovery codes lack readable visible lines, a heading, or secure-storage instructions")
	}
	expectNoOverflow(t, tab, 320)
	// Keep the one-time code only in test memory; never include it in failure output.
	recoveryCode := eval[string](t, tab, `document.querySelector('.mockup-code pre code').textContent.trim()`)
	if err := chromedp.Do(enrollmentCtx, chromedp.Navigate(fixture.baseURL+"/security")); err != nil {
		t.Fatal("could not leave the recovery-code page")
	}
	if eval[bool](t, tab, `!!document.querySelector('.mockup-code')`) {
		t.Fatal("recovery codes were shown again after leaving the enrollment result")
	}
	click(t, tab, `header details:has(form[action="/logout"]) > summary`)
	click(t, tab, `header form[action="/logout"] button`)
	eventually(t, tab, `location.pathname === '/login'`, "sign-out did not reach login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form[action="/login"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === '/mfa'`, "sign-in did not reach the MFA challenge")
	if !eval[bool](t, tab, `['#totp-code', '#recovery-code'].every(selector => { const input = document.querySelector(selector); return input && [...input.labels].some(label => label.innerText.trim()); })`) {
		t.Fatal("MFA challenge inputs lack visible labels")
	}
	for i := range 5 {
		fill(t, tab, "#recovery-code", "invalid-code")
		click(t, tab, `form[action="/mfa/recovery"] button[type="submit"]`)
		if i < 4 {
			waitVisible(t, tab, `[role="alert"]`)
		}
	}
	eventually(t, tab, `location.pathname === '/login'`, "locked challenge did not return to sign-in")
	navigate(t, tab, "/security")
	eventually(t, tab, `location.pathname === '/login'`, "locked challenge granted an authenticated session")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form[action="/login"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === '/mfa'`, "fresh sign-in did not start a new challenge")
	fill(t, tab, "#recovery-code", recoveryCode)
	click(t, tab, `form[action="/mfa/recovery"] button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/mfa' && location.pathname !== '/login'`, "recovery code did not complete the new challenge")
}

//go:build browser

package browsertest

import (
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
	"github.com/chromedp/chromedp/kb"
)

func TestAuthenticatorRemovalKeyboardCancellationAndServerConfirmation(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := t.Context()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "security-confirm.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Confirmation"}, identity.AuditContext{})
	if err != nil {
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
	secret := eval[string](t, tab, `document.querySelector('section[aria-labelledby="security-mfa-heading"] p code').textContent.trim()`)
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal("invalid authenticator setup value")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 15
	code := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1000000
	fill(t, tab, "#totp-enrollment-code", fmt.Sprintf("%06d", code))
	click(t, tab, `form[action="/security/totp/complete"] button[type="submit"]`)
	waitVisible(t, tab, ".mockup-code")
	navigate(t, tab, "/security")

	const form = `form[action="/security/totp/remove"]`
	const checkbox = `#confirm-remove-totp`
	waitVisible(t, tab, checkbox)
	run(t, tab, chromedp.Focus(checkbox), chromedp.KeyEvent(" "))
	if !eval[bool](t, tab, `document.querySelector('`+checkbox+`').checked`) {
		t.Fatal("keyboard did not select authenticator removal confirmation")
	}
	run(t, tab, chromedp.KeyEvent(" "), chromedp.Focus(form+` button[type="submit"]`), chromedp.KeyEvent(kb.Enter))
	eventually(t, tab, `!document.querySelector('`+checkbox+`').checked && !document.querySelector('`+checkbox+`').validity.valid`, "keyboard cancellation did not prevent removal")
	status, err := auth.MFAStatus(ctx, owner.UserID)
	if err != nil || !status.TOTPEnabled {
		t.Fatal("keyboard cancellation changed authenticator security")
	}

	csrf := inputValue(t, tab, form+` input[name="csrf"]`)
	if status := postStatus(t, tab, "/security/totp/remove", map[string]string{"csrf": csrf, "password": fixturePassword}); status != 422 {
		t.Fatalf("unconfirmed authenticator removal status = %d, want 422", status)
	}
	status, err = auth.MFAStatus(ctx, owner.UserID)
	if err != nil || !status.TOTPEnabled {
		t.Fatal("unconfirmed request changed authenticator security")
	}
	navigate(t, tab, "/security")
	waitVisible(t, tab, form)
}

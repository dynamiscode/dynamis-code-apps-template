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
)

func TestAuthenticatorSetupAbandonmentAllowsRestart(t *testing.T) {
	fixture := newFixture(t)
	ctx := t.Context()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "mfa.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Test",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	tab := fixture.newTab(t, 320, 800, "")
	run(t, tab, chromedp.Navigate(server.URL+"/login"))
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form[action="/login"] button[type="submit"]`)
	eventually(t, tab, `location.pathname !== "/login"`, "login did not finish")
	run(t, tab, chromedp.Navigate(server.URL+"/security"))
	fill(t, tab, "#totp-password", fixturePassword)
	click(t, tab, `form[action="/security/totp/start"] button[type="submit"]`)
	waitVisible(t, tab, `form[action="/security/totp/complete"]`)

	// Leave the unfinished setup without retaining its secret or challenge.
	run(t, tab, chromedp.Navigate(server.URL+"/security"))
	waitVisible(t, tab, `form[action="/security/totp/start"]`)
	if eval[bool](t, tab, `!!document.querySelector('form[action="/security/totp/complete"], #mfa-recovery-values:not(:empty)')`) {
		t.Fatal("unfinished setup material remained visible after leaving")
	}
	status, err := auth.MFAStatus(ctx, owner.UserID)
	if err != nil || status.TOTPEnabled {
		t.Fatal("leaving unfinished setup enabled the authenticator")
	}
	fill(t, tab, "#totp-password", fixturePassword)
	click(t, tab, `form[action="/security/totp/start"] button[type="submit"]`)
	waitVisible(t, tab, `form[action="/security/totp/complete"]`)
	expectNoOverflow(t, tab, 320)
}

func TestMFACancelReturnsToLogin(t *testing.T) {
	fixture := newFixture(t)
	ctx := t.Context()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "mfa.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Test",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := auth.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, fixturePassword, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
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
	if _, err := auth.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, fmt.Sprintf("%06d", code), identity.AuditContext{}); err != nil {
		t.Fatal("authenticator enrollment failed")
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	tab := fixture.newTab(t, 320, 800, "")
	run(t, tab, chromedp.Navigate(server.URL+"/login"))
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form[action="/login"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/mfa"`, "sign-in did not reach MFA")
	click(t, tab, `form[action="/mfa/cancel"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === "/login"`, "cancel did not return to login")
	run(t, tab, chromedp.Navigate(server.URL+"/mfa"))
	eventually(t, tab, `location.pathname === "/login"`, "canceled challenge could be resumed")
	run(t, tab, chromedp.Navigate(server.URL+"/security"))
	eventually(t, tab, `location.pathname === "/login"`, "canceled challenge granted a session")
}

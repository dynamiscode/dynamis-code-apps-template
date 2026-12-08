package identity

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestMFAChallengeLookupPropagatesStorageErrors(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithMFA(db, config.SQLite, MFAConfig{Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"), RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"}, DisplayName: "Dynamis Code"})
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]func(context.Context) error{
		"options": func(ctx context.Context) error { _, err := service.MFALoginOptions(ctx, "missing"); return err },
		"totp enrollment": func(ctx context.Context) error {
			_, err := service.CompleteTOTPEnrollment(ctx, "session", "missing", "123456", AuditContext{})
			return err
		},
		"passkey enrollment": func(ctx context.Context) error {
			_, err := service.CompletePasskeyEnrollment(ctx, 0, "session", "missing", "key", nil, AuditContext{})
			return err
		},
		"totp login": func(ctx context.Context) error {
			_, err := service.CompleteTOTPLogin(ctx, "missing", "123456", AuditContext{})
			return err
		},
		"recovery login": func(ctx context.Context) error {
			_, err := service.CompleteRecoveryLogin(ctx, "missing", "code", AuditContext{})
			return err
		},
		"passkey login": func(ctx context.Context) error {
			_, err := service.CompletePasskeyLogin(ctx, "missing", (*http.Request)(nil), AuditContext{})
			return err
		},
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(ctx); !errors.Is(err, ErrInvalidMFAChallenge) {
				t.Fatalf("missing challenge = %v", err)
			}
			if err := call(canceled); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled lookup = %v", err)
			}
		})
	}
}

func TestMFALoginPropagatesAuthenticatorLookupFailure(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithMFA(db, config.SQLite, MFAConfig{Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"), RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"}, DisplayName: "Dynamis Code"})
	if err != nil {
		t.Fatal(err)
	}
	service.passwordParams = passwordParams{memory: 64, iterations: 1, parallelism: 1, saltLength: 16, keyLength: 32}
	now := time.Date(2026, 8, 28, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	owner := bootstrapOwner(t, service)
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := service.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, "owner-long-password", AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, totpTestCode(enrollment.Secret, now), AuditContext{}); err != nil {
		t.Fatal(err)
	}
	challenge, err := service.BeginMFALogin(ctx, owner.UserID, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DROP TABLE mfa_totp"); err != nil {
		t.Fatal(err)
	}
	calls := map[string]func() error{
		"options": func() error { _, err := service.MFALoginOptions(ctx, challenge.Token); return err },
		"totp": func() error {
			_, err := service.CompleteTOTPLogin(ctx, challenge.Token, "123456", AuditContext{})
			return err
		},
		"recovery": func() error {
			_, err := service.CompleteRecoveryLogin(ctx, challenge.Token, "code", AuditContext{})
			return err
		},
		"passkey": func() error {
			_, err := service.CompletePasskeyLogin(ctx, challenge.Token, nil, AuditContext{})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); err == nil || errors.Is(err, ErrInvalidMFAChallenge) || errors.Is(err, ErrInvalidMFACode) {
				t.Fatalf("authenticator lookup failure = %v", err)
			}
		})
	}
}

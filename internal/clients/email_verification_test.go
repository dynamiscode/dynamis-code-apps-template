package clients

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
)

type verificationSender struct {
	recipient, body string
	calls           int
}

func (s *verificationSender) Send(_ context.Context, recipient, _, body string) error {
	s.recipient, s.body = recipient, body
	s.calls++
	return nil
}

func (s *verificationSender) code(t *testing.T) string {
	t.Helper()
	parts := strings.SplitN(s.body, "\n", 2)
	const prefix = "Your email verification code is: "
	if !strings.HasPrefix(parts[0], prefix) {
		t.Fatal("missing verification code")
	}
	return strings.TrimPrefix(parts[0], prefix)
}

func TestClientEmailVerificationPostgresRace(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Test"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := principalFor(t, auth, boot.UserID, boot.WorkspaceID, identity.ResourcesWrite)
	s := NewService(db, config.Postgres, auth, 50)
	client, err := s.Create(ctx, actor, boot.WorkspaceID, Input{DisplayName: "Client", Email: "client@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	sender := &verificationSender{}
	if err := s.SendEmailVerification(ctx, actor, boot.WorkspaceID, client.ID, sender); err != nil {
		t.Fatal(err)
	}
	code := sender.code(t)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- s.CompleteEmailVerification(ctx, boot.WorkspaceID, code) }()
	}
	close(start)
	successes := 0
	for range 2 {
		if <-results == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful redemptions = %d, want 1", successes)
	}
	status, err := s.EmailVerification(ctx, actor, boot.WorkspaceID, client.ID)
	if err != nil || !status.Verified {
		t.Fatalf("status: %+v %v", status, err)
	}
}

func TestClientEmailVerificationLifecycle(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Client", Email: "first@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	sender := &verificationSender{}
	if err := f.service.SendEmailVerification(f.ctx, f.viewer, f.workspaceID, client.ID, sender); err == nil || sender.calls != 0 {
		t.Fatal("viewer issued a challenge")
	}
	if err := f.service.SendEmailVerification(f.ctx, f.owner, f.workspaceID, client.ID, sender); err != nil {
		t.Fatal(err)
	}
	code := sender.code(t)
	if sender.recipient != client.Email {
		t.Fatal("wrong recipient")
	}
	if err := f.service.CompleteEmailVerification(f.ctx, f.workspaceID+100, code); !errors.Is(err, ErrEmailVerification) {
		t.Fatalf("foreign workspace: %v", err)
	}
	if err := f.service.CompleteEmailVerification(f.ctx, f.workspaceID, code); err != nil {
		t.Fatal(err)
	}
	if err := f.service.CompleteEmailVerification(f.ctx, f.workspaceID, code); !errors.Is(err, ErrEmailVerification) {
		t.Fatalf("replay: %v", err)
	}
	status, err := f.service.EmailVerification(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || !status.Verified || status.Method != "challenge" {
		t.Fatalf("status: %+v %v", status, err)
	}
	if err := f.service.SendEmailVerification(f.ctx, f.owner, f.workspaceID, client.ID, sender); err != nil {
		t.Fatal(err)
	}
	stale := sender.code(t)
	address := "second@example.com"
	client, err = f.service.Update(f.ctx, f.owner, f.workspaceID, client.ID, client.Version, UpdateInput{Email: &address}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	address = "first@example.com"
	client, err = f.service.Update(f.ctx, f.owner, f.workspaceID, client.ID, client.Version, UpdateInput{Email: &address}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.CompleteEmailVerification(f.ctx, f.workspaceID, stale); !errors.Is(err, ErrEmailVerification) {
		t.Fatalf("stale code: %v", err)
	}
	status, err = f.service.EmailVerification(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || status.Verified {
		t.Fatalf("address-change status: %+v %v", status, err)
	}
	if err := f.service.AttestEmail(f.ctx, f.viewer, f.workspaceID, client.ID, "evidence"); err == nil {
		t.Fatal("viewer attested email")
	}
	if err := f.service.AttestEmail(f.ctx, f.owner, f.workspaceID, client.ID, "reviewed identification"); err != nil {
		t.Fatal(err)
	}
	status, err = f.service.EmailVerification(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || !status.Verified || status.Method != "attestation" {
		t.Fatalf("attested status: %+v %v", status, err)
	}
}

func TestClientEmailVerificationExportExcludesSecrets(t *testing.T) {
	f := newFixture(t)
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Client", Email: "client@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	sender := &verificationSender{}
	if err := f.service.SendEmailVerification(f.ctx, f.owner, f.workspaceID, client.ID, sender); err != nil {
		t.Fatal(err)
	}
	code := sender.code(t)
	if err := f.service.CompleteEmailVerification(f.ctx, f.workspaceID, code); err != nil {
		t.Fatal(err)
	}
	export := portability.NewService(f.db, config.SQLite, f.auth, 1000, 4<<20, f.service)
	export.AddSource(f.service)
	data, err := export.Export(f.ctx, f.owner, f.workspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, code) || strings.Contains(text, identity.SecretHash(code)) || !strings.Contains(text, `"clientEmailVerificationHistory"`) || !strings.Contains(text, `"method":"challenge"`) {
		t.Fatal("verification history or secret exclusion incorrect")
	}
}

func TestClientEmailVerificationExpiryAndRate(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Client", Email: "client@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	sender := &verificationSender{}
	for range 3 {
		if err := f.service.SendEmailVerification(f.ctx, f.owner, f.workspaceID, client.ID, sender); err != nil {
			t.Fatal(err)
		}
	}
	code := sender.code(t)
	if err := f.service.SendEmailVerification(f.ctx, f.owner, f.workspaceID, client.ID, sender); !errors.Is(err, ErrEmailVerification) || sender.calls != 3 {
		t.Fatalf("rate limit: %v calls=%d", err, sender.calls)
	}
	now = now.Add(24 * time.Hour)
	if err := f.service.CompleteEmailVerification(f.ctx, f.workspaceID, code); !errors.Is(err, ErrEmailVerification) {
		t.Fatalf("expired code: %v", err)
	}
}

package clients

import (
	"bytes"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestPromotionalWithdrawalSQLite(t *testing.T) { exercisePromotionalWithdrawal(t, newFixture(t)) }

func TestPromotionalWithdrawalPostgres(t *testing.T) {
	exercisePromotionalWithdrawal(t, newPostgresFixture(t))
}

func exercisePromotionalWithdrawal(t *testing.T, f fixture) {
	t.Helper()
	ctx, ws := f.ctx, f.workspaceID
	client, err := f.service.Create(ctx, f.owner, ws, Input{DisplayName: "Recipient", Email: "recipient@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	grant := CommunicationPreferenceInput{Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff attestation", PolicyVersion: "v1", Wording: "Promotional email"}
	first, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, grant, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.IssuePromotionalWithdrawal(ctx, f.viewer, ws, client.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized issue: %v", err)
	}
	token, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := f.db.QueryRowContext(ctx, `SELECT token_hash FROM client_promotional_withdrawal_tokens WHERE client_id = $1`, client.ID).Scan(&stored); err != nil || stored == token || stored != identity.SecretHash(token) {
		t.Fatalf("token storage: %q %v", stored, err)
	}
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 1<<20, f.service)
	beforeExport, err := exporter.Export(ctx, f.owner, ws, identity.AuditContext{})
	if err != nil || bytes.Contains(beforeExport, []byte(token)) || bytes.Contains(beforeExport, []byte(stored)) {
		t.Fatalf("token leaked in export: %v", err)
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, token); err != nil {
		t.Fatal(err)
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, token); !errors.Is(err, ErrPromotionalWithdrawal) {
		t.Fatalf("replay: %v", err)
	}
	current, _, err := f.service.CurrentCommunicationPreferences(ctx, f.owner, ws, client.ID)
	if err != nil || current["promotional"].Decision != "withdrawn" || current["promotional"].Version == first.Version {
		t.Fatalf("withdrawal: %+v %v", current, err)
	}
	if current["promotional"].Source != "Recipient unsubscribe link" || current["promotional"].CreatedAt.IsZero() {
		t.Fatalf("withdrawal history: %+v", current["promotional"])
	}
	exported, err := exporter.Export(ctx, f.owner, ws, identity.AuditContext{})
	if err != nil || !bytes.Contains(exported, []byte("Recipient unsubscribe link")) || bytes.Contains(exported, []byte(token)) || bytes.Contains(exported, []byte(stored)) {
		t.Fatalf("withdrawal export: %v", err)
	}
	grant.ExpectedVersion = current["promotional"].Version
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, grant, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, token); !errors.Is(err, ErrPromotionalWithdrawal) {
		t.Fatalf("regrant replay: %v", err)
	}
	current, _, err = f.service.CurrentCommunicationPreferences(ctx, f.owner, ws, client.ID)
	if err != nil || current["promotional"].Decision != "granted" {
		t.Fatalf("regrant: %+v %v", current, err)
	}
	stale, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	grant.ExpectedVersion = current["promotional"].Version
	if _, err = f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, grant, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err = f.service.WithdrawPromotionalPermission(ctx, stale); !errors.Is(err, ErrPromotionalWithdrawal) {
		t.Fatalf("stale grant: %v", err)
	}
	token, err = f.service.IssuePromotionalWithdrawal(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	changedAddress := "other@example.com"
	client, err = f.service.Update(ctx, f.owner, ws, client.ID, client.Version, UpdateInput{Email: &changedAddress}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	originalAddress := "recipient@example.com"
	if _, err = f.service.Update(ctx, f.owner, ws, client.ID, client.Version, UpdateInput{Email: &originalAddress}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err = f.service.WithdrawPromotionalPermission(ctx, token); !errors.Is(err, ErrPromotionalWithdrawal) {
		t.Fatalf("changed address: %v", err)
	}
	if _, err = f.service.IssuePromotionalWithdrawal(ctx, f.owner, ws, client.ID); !errors.Is(err, ErrPromotionalWithdrawal) {
		t.Fatalf("old address grant: %v", err)
	}
	current, _, err = f.service.CurrentCommunicationPreferences(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	grant.ExpectedVersion = current["promotional"].Version
	if _, err = f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, grant, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	token, err = f.service.IssuePromotionalWithdrawal(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- f.service.WithdrawPromotionalPermission(ctx, token) }()
	}
	close(start)
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, ErrPromotionalWithdrawal)) || (b == nil && errors.Is(a, ErrPromotionalWithdrawal))) {
		t.Fatalf("concurrent withdrawal: %v, %v", a, b)
	}
}

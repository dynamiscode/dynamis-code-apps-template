package clients

import (
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestPromotionalWithdrawalRegrantRaceSQLite(t *testing.T) {
	exerciseWithdrawalRegrantRace(t, newFixture(t))
}

func TestPromotionalWithdrawalRegrantRacePostgres(t *testing.T) {
	exerciseWithdrawalRegrantRace(t, newPostgresFixture(t))
}

func exerciseWithdrawalRegrantRace(t *testing.T, f fixture) {
	t.Helper()
	ctx, ws := f.ctx, f.workspaceID
	client, err := f.service.Create(ctx, f.owner, ws, Input{DisplayName: "Recipient", Email: "recipient@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	input := CommunicationPreferenceInput{Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff", PolicyVersion: "v1", Wording: "Promotional email"}
	grant, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	token, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	input.ExpectedVersion = grant.Version
	start := make(chan struct{})
	withdrawal, regrant := make(chan error, 1), make(chan error, 1)
	go func() { <-start; withdrawal <- f.service.WithdrawPromotionalPermission(ctx, token) }()
	go func() {
		<-start
		_, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{})
		regrant <- err
	}()
	close(start)
	w, g := <-withdrawal, <-regrant
	if !((w == nil && errors.Is(g, ErrPreconditionFailed)) || (g == nil && errors.Is(w, ErrPromotionalWithdrawal))) {
		t.Fatalf("withdrawal/regrant: %v, %v", w, g)
	}
	current, _, err := f.service.CurrentCommunicationPreferences(ctx, f.owner, ws, client.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g == nil && current["promotional"].Decision != "granted" {
		t.Fatal("withdrawal revoked the newer grant")
	}
	if w == nil && current["promotional"].Decision != "withdrawn" {
		t.Fatal("successful withdrawal missing")
	}
}

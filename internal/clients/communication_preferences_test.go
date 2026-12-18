package clients

import (
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestCommunicationPreferencesSQLite(t *testing.T) {
	exerciseCommunicationPreferences(t, newFixture(t))
}
func TestCommunicationPreferencesPostgres(t *testing.T) {
	exerciseCommunicationPreferences(t, newPostgresFixture(t))
}

func exerciseCommunicationPreferences(t *testing.T, f fixture) {
	t.Helper()
	ctx, ws := f.ctx, f.workspaceID
	client, err := f.service.Create(ctx, f.owner, ws, Input{DisplayName: "Consent", Email: "person@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	input := CommunicationPreferenceInput{Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Staff attestation", PolicyVersion: "v1", Wording: "May we send promotional email?"}
	current, canRecord, err := f.service.CurrentCommunicationPreferences(ctx, f.owner, ws, client.ID)
	if err != nil || len(current) != 0 || !canRecord {
		t.Fatalf("unset: %+v, %v, %v", current, canRecord, err)
	}
	if _, err := f.service.ListCommunicationPreferences(ctx, f.viewer, ws, client.ID, 20, 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("ungranted history access: %v", err)
	}
	grant, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{}); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("stale grant: %v", err)
	}
	input.Decision, input.ExpectedVersion = "withdrawn", grant.Version
	withdrawal, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	history, err := f.service.ListCommunicationPreferences(ctx, f.owner, ws, client.ID, 20, 1)
	if err != nil || len(history) != 2 || history[0].Decision != "withdrawn" || history[1].Decision != "granted" {
		t.Fatalf("history: %+v, %v", history, err)
	}
	current, canRecord, err = f.service.CurrentCommunicationPreferences(ctx, f.owner, ws, client.ID)
	if err != nil || !canRecord || current["promotional"].Decision != "withdrawn" || len(current) != 1 {
		t.Fatalf("current: %+v, %v, %v", current, canRecord, err)
	}
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 1<<20, f.service)
	encoded, err := exporter.Export(ctx, f.owner, ws, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var exported portability.Export
	if err = json.Unmarshal(encoded, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.CommunicationPreferences) != 2 || exported.CommunicationPreferences[0].ClientID != client.ID.String() {
		t.Fatalf("export: %+v", exported.CommunicationPreferences)
	}
	input.Decision, input.ExpectedVersion = "granted", withdrawal.Version
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	otherWorkspace, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor := principalFor(t, f.auth, f.owner.UserID, otherWorkspace, identity.ResourcesRead)
	if _, err := f.service.ListCommunicationPreferences(ctx, otherActor, otherWorkspace, client.ID, 20, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign history: %v", err)
	}

	other, err := f.service.Create(ctx, f.owner, ws, Input{DisplayName: "Concurrent"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	input.ExpectedVersion = 0
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, decision := range []string{"granted", "withdrawn"} {
		go func(decision string) {
			<-start
			next := input
			next.Decision = decision
			_, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, other.ID, next, identity.AuditContext{})
			results <- err
		}(decision)
	}
	close(start)
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, ErrPreconditionFailed)) || (b == nil && errors.Is(a, ErrPreconditionFailed))) {
		t.Fatalf("concurrent decisions: %v, %v", a, b)
	}
	entries, err := f.service.ListCommunicationPreferences(ctx, f.owner, ws, other.ID, 20, 1)
	if err != nil || len(entries) != 1 {
		t.Fatalf("concurrent history: %+v, %v", entries, err)
	}
}

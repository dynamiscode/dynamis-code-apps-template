package clients

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

type preferenceSender struct {
	entered chan struct{}
	release chan struct{}
}

func (s *preferenceSender) Send(context.Context, string, string, string) error { panic("unkeyed send") }
func (s *preferenceSender) SendIdempotent(ctx context.Context, _, _, _, _ string) error {
	close(s.entered)
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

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
	if _, err := f.service.ListCommunicationPreferences(ctx, f.viewer, ws, client.ID, 20, 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("ungranted history access: %v", err)
	}
	if err := f.service.DispatchPromotionalEmail(ctx, f.owner, ws, client.ID, &preferenceSender{}, "Subject", "Body", "key"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unset dispatch: %v", err)
	}
	grant, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{}); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("stale grant: %v", err)
	}
	sender := &preferenceSender{entered: make(chan struct{}), release: make(chan struct{})}
	sent := make(chan error, 1)
	go func() {
		sent <- f.service.DispatchPromotionalEmail(ctx, f.owner, ws, client.ID, sender, "Subject", "Body", "key")
	}()
	<-sender.entered
	input.Decision, input.ExpectedVersion = "withdrawn", grant.Version
	withdrawn := make(chan struct {
		event CommunicationPreference
		err   error
	}, 1)
	go func() {
		event, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{})
		withdrawn <- struct {
			event CommunicationPreference
			err   error
		}{event, err}
	}()
	select {
	case result := <-withdrawn:
		t.Fatalf("withdrawal completed during dispatch: %v", result.err)
	default:
	}
	close(sender.release)
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	result := <-withdrawn
	if result.err != nil {
		t.Fatal(result.err)
	}
	if err := f.service.DispatchPromotionalEmail(ctx, f.owner, ws, client.ID, &preferenceSender{}, "Subject", "Body", "key2"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("withdrawn dispatch: %v", err)
	}
	history, err := f.service.ListCommunicationPreferences(ctx, f.owner, ws, client.ID, 20, 1)
	if err != nil || len(history) != 2 || history[0].Decision != "withdrawn" || history[1].Decision != "granted" {
		t.Fatalf("history: %+v, %v", history, err)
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
		t.Fatalf("exported preferences: %+v", exported.CommunicationPreferences)
	}
	input.Decision, input.ExpectedVersion = "granted", result.event.Version
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, ws, client.ID, input, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	otherWorkspace, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor := principalFor(t, f.auth, f.owner.UserID, otherWorkspace, identity.ResourcesRead)
	if _, err := f.service.ListCommunicationPreferences(ctx, otherActor, otherWorkspace, client.ID, 20, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign client history: %v", err)
	}
	newEmail := "new@example.com"
	if _, err := f.service.Update(ctx, f.owner, ws, client.ID, client.Version, UpdateInput{Email: &newEmail}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := f.service.DispatchPromotionalEmail(ctx, f.owner, ws, client.ID, &preferenceSender{}, "Subject", "Body", "key3"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("changed address dispatch: %v", err)
	}
}

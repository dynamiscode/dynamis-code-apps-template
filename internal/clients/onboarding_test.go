package clients

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestOnboardingSQLite(t *testing.T)           { exerciseOnboarding(t, newFixture(t)) }
func TestOnboardingPostgres(t *testing.T)         { exerciseOnboarding(t, newPostgresFixture(t)) }
func TestOnboardingConcurrentSQLite(t *testing.T) { exerciseConcurrentOnboarding(t, newFixture(t)) }
func TestOnboardingConcurrentPostgres(t *testing.T) {
	exerciseConcurrentOnboarding(t, newPostgresFixture(t))
}
func TestOnboardingRestrictedExportSQLite(t *testing.T) {
	exerciseOnboardingRestrictedExport(t, newFixture(t))
}
func TestOnboardingRestrictedExportPostgres(t *testing.T) {
	exerciseOnboardingRestrictedExport(t, newPostgresFixture(t))
}

func exerciseOnboardingRestrictedExport(t *testing.T, f fixture) {
	t.Helper()
	audit := identity.AuditContext{}
	var clients []Client
	for _, name := range []string{"Visible", "Hidden"} {
		client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: name}, audit)
		if err != nil {
			t.Fatal(err)
		}
		clients = append(clients, client)
		err = f.service.ChangeOnboarding(f.ctx, f.owner, f.workspaceID, client.ID, OnboardingInput{Action: "agreement", EvidenceType: "external", EvidenceReference: name + " evidence"}, audit)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.db.ExecContext(f.ctx, database.Rebind(f.service.driver, `UPDATE clients SET created_by_user_id = ? WHERE id = ?`), f.viewer.UserID, clients[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"workspace:read"},{"Permission":"exports:create"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]}]`
	_, err = f.db.ExecContext(f.ctx, database.Rebind(f.service.driver, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id IN (SELECT role_id FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?))`), grants, f.workspaceID, f.workspaceID, f.workspaceID, f.viewer.UserID)
	if err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 4<<20, f.service)
	exporter.AddSource(f.service)
	exporter.AddSource(OnboardingExportSource{Service: f.service})
	payload, err := exporter.Export(f.ctx, f.viewer, f.workspaceID, audit)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		Events []struct {
			ClientID          string  `json:"clientId"`
			ActorID           *string `json:"actorId"`
			EvidenceReference string  `json:"evidenceReference"`
		} `json:"clientOnboardingEvents"`
	}
	if err := json.Unmarshal(payload, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Events) != 1 || exported.Events[0].ClientID != clients[0].ID.String() || exported.Events[0].ActorID != nil || exported.Events[0].EvidenceReference != "Visible evidence" {
		t.Fatalf("restricted export: %+v", exported.Events)
	}
	bounded := portability.NewService(f.db, f.service.driver, f.auth, 2, 4<<20, f.service)
	bounded.AddSource(f.service)
	bounded.AddSource(OnboardingExportSource{Service: f.service})
	if partial, err := bounded.Export(f.ctx, f.viewer, f.workspaceID, audit); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("bounded export returned %d bytes, %v", len(partial), err)
	}
}

func exerciseConcurrentOnboarding(t *testing.T, f fixture) {
	t.Helper()
	audit := identity.AuditContext{}
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Concurrent"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []OnboardingInput{
		{Action: "agreement", EvidenceType: "external", EvidenceReference: "agreement"},
		{Action: "payment", EvidenceType: "external", EvidenceReference: "payment"},
	} {
		if err := f.service.ChangeOnboarding(f.ctx, f.owner, f.workspaceID, client.ID, input, audit); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- f.service.ChangeOnboarding(f.ctx, f.owner, f.workspaceID, client.ID, OnboardingInput{Action: "activate"}, audit)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes == 0 {
		t.Fatal("neither activation succeeded")
	}
	state, err := f.service.Onboarding(f.ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || state.Status != "active" {
		t.Fatalf("state: %+v, %v", state, err)
	}
	count := 0
	for _, event := range state.History {
		if event.Type == "activate" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("activation events = %d", count)
	}
}

func exerciseOnboarding(t *testing.T, f fixture) {
	t.Helper()
	audit := identity.AuditContext{}
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Onboarding"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }
	change := func(input OnboardingInput) error {
		return f.service.ChangeOnboarding(f.ctx, f.owner, f.workspaceID, client.ID, input, audit)
	}
	state := func(want string) OnboardingState {
		t.Helper()
		got, err := f.service.Onboarding(f.ctx, f.owner, f.workspaceID, client.ID)
		if err != nil || got.Status != want {
			t.Fatalf("status = %q, %v; want %q", got.Status, err, want)
		}
		return got
	}
	state("not_started")
	paymentFirst, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Payment first"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.ChangeOnboarding(f.ctx, f.owner, f.workspaceID, paymentFirst.ID, OnboardingInput{Action: "payment", EvidenceType: "external", EvidenceReference: "payment"}, audit); err != nil {
		t.Fatal(err)
	}
	partial, err := f.service.Onboarding(f.ctx, f.owner, f.workspaceID, paymentFirst.ID)
	if err != nil || !partial.Payment || partial.Agreement || partial.Status != "pending" {
		t.Fatalf("payment-first state: %+v, %v", partial, err)
	}
	view, err := f.service.privateUIClientDetailContext(f.ctx, usecases.Execution{Actor: f.owner, WorkspaceID: f.workspaceID}, client, 1)
	if err != nil || view.Onboarding == nil || !view.CanUpdateOnboarding {
		t.Fatalf("client detail onboarding: %+v, %v", view.Onboarding, err)
	}
	if err := change(OnboardingInput{Action: "activate"}); !errors.Is(err, ErrOnboardingBlocked) {
		t.Fatalf("early activation: %v", err)
	}
	if err := change(OnboardingInput{Action: "agreement", EvidenceType: "external"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing reference: %v", err)
	}
	if err := change(OnboardingInput{Action: "agreement", EvidenceType: "external", EvidenceReference: "agreement 1"}); err != nil {
		t.Fatal(err)
	}
	state("pending")
	if err := change(OnboardingInput{Action: "payment", EvidenceType: "external", EvidenceReference: "payment 1"}); err != nil {
		t.Fatal(err)
	}
	state("ready")
	if err := change(OnboardingInput{Action: "activate"}); err != nil {
		t.Fatal(err)
	}
	if err := change(OnboardingInput{Action: "activate"}); err != nil {
		t.Fatal(err)
	}
	got := state("active")
	if len(got.History) != 3 || got.History[0].ActorID == nil || *got.History[0].ActorID != f.owner.UserID || !got.History[0].CreatedAt.Equal(now) {
		t.Fatalf("history: %+v", got.History)
	}
	if err := change(OnboardingInput{Action: "revoke_agreement"}); err != nil {
		t.Fatal(err)
	}
	state("needs_review")
	if err := change(OnboardingInput{Action: "welcome"}); !errors.Is(err, ErrOnboardingBlocked) {
		t.Fatalf("review step: %v", err)
	}
	if err := change(OnboardingInput{Action: "agreement", EvidenceType: "external", EvidenceReference: "agreement 2"}); err != nil {
		t.Fatal(err)
	}
	if err := change(OnboardingInput{Action: "welcome"}); err != nil {
		t.Fatal(err)
	}
	if err := change(OnboardingInput{Action: "orientation"}); err != nil {
		t.Fatal(err)
	}
	state("completed")
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 4<<20, f.service)
	exporter.AddSource(f.service)
	exporter.AddSource(OnboardingExportSource{Service: f.service})
	payload, err := exporter.Export(f.ctx, f.owner, f.workspaceID, audit)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		Events []struct {
			ClientID string `json:"clientId"`
			Type     string `json:"type"`
		} `json:"clientOnboardingEvents"`
	}
	if err := json.Unmarshal(payload, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Events) != 8 || exported.Events[1].ClientID != client.ID.String() || exported.Events[4].Type != "revoke_agreement" {
		t.Fatalf("exported events: %+v", exported.Events)
	}
	if _, err := f.service.Onboarding(f.ctx, f.viewer, f.workspaceID, client.ID); err == nil {
		t.Fatal("viewer read without onboarding grant")
	}
	if err := f.service.ChangeOnboarding(f.ctx, f.member, f.workspaceID, client.ID, OnboardingInput{Action: "revoke_payment"}, audit); err == nil {
		t.Fatal("member changed onboarding without grant")
	}
	other, err := f.auth.CreateWorkspace(f.ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	otherActor := principalFor(t, f.auth, f.owner.UserID, other, identity.ResourcesWrite)
	if _, err := f.service.Onboarding(f.ctx, otherActor, other, client.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace read: %v", err)
	}
	if err := f.service.ChangeOnboarding(f.ctx, otherActor, other, client.ID, OnboardingInput{Action: "revoke_payment"}, audit); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace mutation: %v", err)
	}
}

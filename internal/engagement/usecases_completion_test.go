package engagement

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type engagementUseCaseFixture struct {
	t         *testing.T
	ctx       context.Context
	auth      *identity.Service
	owner     identity.Principal
	workspace identity.WorkspaceID
	service   *Service
	client    clients.Client
	open      Stage
	working   Stage
	registry  *usecases.Registry
	kernel    *usecases.Kernel
}

func newEngagementUseCaseFixture(t *testing.T) *engagementUseCaseFixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "engagements:read")
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 0).Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Acme"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth)
	open, err := service.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "New", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	working, err := service.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Working", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	descriptors := []*usecases.Descriptor{}
	for _, source := range []func() ([]*usecases.Descriptor, error){service.UseCases, service.AdditionalUseCases, service.ActionUseCases} {
		items, err := source()
		if err != nil {
			t.Fatal(err)
		}
		descriptors = append(descriptors, items...)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	return &engagementUseCaseFixture{
		t: t, ctx: ctx, auth: auth, owner: owner, workspace: boot.WorkspaceID,
		service: service, client: client, open: open, working: working, registry: registry, kernel: kernel,
	}
}

func (f *engagementUseCaseFixture) execute(id string, input any) (usecases.Response, error) {
	f.t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.kernel.Execute(f.ctx, usecases.Request{
		UseCase: id, Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: f.owner, WorkspaceID: f.workspace,
		Input: raw,
	})
}

func (f *engagementUseCaseFixture) propose(id string, input any) (any, error) {
	f.t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.kernel.Propose(f.ctx, usecases.Request{
		UseCase: id, Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: f.owner, WorkspaceID: f.workspace,
		Input: raw,
	})
}

func (f *engagementUseCaseFixture) createEngagement(name string) Engagement {
	f.t.Helper()
	value, err := f.service.Create(f.ctx, f.owner, f.workspace, Input{
		Name: name, ClientID: f.client.ID, StageID: f.open.ID,
	}, identity.AuditContext{})
	if err != nil {
		f.t.Fatal(err)
	}
	return value
}

func decodeReply[T any](t *testing.T, response usecases.Response) T {
	t.Helper()
	var out T
	raw, err := json.Marshal(response.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEngagementUseCasesRegisterUniqueInventory(t *testing.T) {
	service := &Service{}
	seen := map[string]usecases.Meta{}
	for _, source := range []func() ([]*usecases.Descriptor, error){service.UseCases, service.AdditionalUseCases, service.ActionUseCases} {
		descriptors, err := source()
		if err != nil {
			t.Fatal(err)
		}
		for _, descriptor := range descriptors {
			if _, exists := seen[descriptor.ID]; exists {
				t.Fatalf("duplicate registered use case %q", descriptor.ID)
			}
			seen[descriptor.ID] = descriptor.Meta
			if descriptor.EffectiveVersion() != "v1" {
				t.Fatalf("%s version = %q, want v1", descriptor.ID, descriptor.EffectiveVersion())
			}
			if descriptor.Risk == usecases.RiskWrite && descriptor.EffectiveClassification().Class != usecases.ActionClassOrdinary {
				t.Fatalf("%s classification = %+v, want ordinary", descriptor.ID, descriptor.EffectiveClassification())
			}
			if len(descriptor.Permissions) == 0 {
				t.Fatalf("%s has no permissions", descriptor.ID)
			}
		}
	}
	want := []string{
		"engagements_list_v1", "engagements_get_v1", "engagements_create_v1", "engagements_rename_v1",
		"engagements_notes_set_v1", "engagements_set_assignee_v1", "engagements_move_v1",
		"engagements_bulk_move_v1", "engagements_activity_list_v1", "engagements_due_list_v1",
		"engagements_stages_list_v1", "engagement_stages_create_v1", "engagement_stages_rename_v1",
		"engagement_stages_archive_v1",
	}
	for _, id := range want {
		if _, ok := seen[id]; !ok {
			t.Fatalf("missing registered use case %q", id)
		}
	}
	list := seen["engagements_list_v1"]
	if list.Risk != usecases.RiskRead || len(list.Permissions) != 1 || list.Permissions[0] != "engagements:read" {
		t.Fatalf("list metadata = %+v", list)
	}
}

func TestEngagementListUseCaseFiltersAndReferences(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	first := f.createEngagement("Alpha redesign")
	second := f.createEngagement("Beta launch")
	response, err := f.execute("engagements_list_v1", map[string]any{"search": "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeReply[engagementListResult](t, response)
	if got.Total != 1 || len(got.Engagements) != 1 || got.Engagements[0].ID != first.ID.String() {
		t.Fatalf("filtered list = %+v", got)
	}
	if got.Engagements[0].ClientName != "Acme" || got.Engagements[0].StageID != f.open.ID.String() {
		t.Fatalf("list item = %+v", got.Engagements[0])
	}
	if response.Reference == nil || response.Reference.Type != "engagements" || response.Reference.ID != "q=alpha" {
		t.Fatalf("list reference = %+v", response.Reference)
	}
	response, err = f.execute("engagements_list_v1", map[string]any{"query": "stage=" + f.open.ID.String() + "&page=1"})
	if err != nil {
		t.Fatal(err)
	}
	got = decodeReply[engagementListResult](t, response)
	if got.Total != 2 || len(got.Engagements) != 2 || got.Page != 1 {
		t.Fatalf("query list = %+v, second = %s", got, second.ID.String())
	}
	if _, err := f.execute("engagements_list_v1", map[string]any{"query": "limit=5"}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("unknown query key error = %v", err)
	}
}

func TestEngagementReadUseCasesThroughKernel(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	value := f.createEngagement("Inspection")
	if err := f.service.Move(f.ctx, f.owner, f.workspace, value.ID, f.working.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := f.service.SetNextAction(f.ctx, f.owner, f.workspace, value.ID, NextAction{Text: "Call client", DueDate: "2026-01-10", OwnerID: f.owner.UserID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	response, err := f.execute("engagements_get_v1", map[string]any{"engagementId": value.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	view := decodeReply[engagementView](t, response)
	if view.ID != value.ID.String() || view.StageID != f.working.ID.String() {
		t.Fatalf("get view = %+v", view)
	}
	if response.Reference == nil || response.Reference.Type != "engagement" || response.Reference.ID != value.ID.String() {
		t.Fatalf("get reference = %+v", response.Reference)
	}
	response, err = f.execute("engagements_stages_list_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	stages := decodeReply[[]stageView](t, response)
	if len(stages) != 2 || stages[0].ID != f.open.ID.String() {
		t.Fatalf("stages = %+v", stages)
	}
	response, err = f.execute("engagements_activity_list_v1", map[string]any{"engagementId": value.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	activity := decodeReply[map[string]any](t, response)
	entries, ok := activity["entries"].([]any)
	if !ok || len(entries) == 0 {
		t.Fatalf("activity = %+v", activity)
	}
	response, err = f.execute("engagements_due_list_v1", map[string]any{"today": "2026-01-10"})
	if err != nil {
		t.Fatal(err)
	}
	due := decodeReply[[]engagementView](t, response)
	if len(due) != 1 || due[0].ID != value.ID.String() {
		t.Fatalf("due = %+v", due)
	}
	if _, err := f.execute("engagements_get_v1", map[string]any{"engagementId": "missing"}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("bad get error = %v", err)
	}
}

func TestEngagementWritesProposalPreconditionsAndRevision(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	value := f.createEngagement("Draft")
	moveInput := map[string]any{"engagementId": value.ID.String(), "stageId": f.working.ID.String()}
	proposal, err := f.propose("engagements_move_v1", moveInput)
	if err != nil {
		t.Fatal(err)
	}
	first, ok := proposal.(workspacetools.Proposal)
	if !ok || first.TargetType != "engagement" || first.PreconditionHash == "" {
		t.Fatalf("move proposal = %#v", proposal)
	}
	if _, err := f.execute("engagements_rename_v1", map[string]any{"engagementId": value.ID.String(), "name": "Approved"}); err != nil {
		t.Fatal(err)
	}
	proposal, err = f.propose("engagements_move_v1", moveInput)
	if err != nil {
		t.Fatal(err)
	}
	second := proposal.(workspacetools.Proposal)
	if second.PreconditionHash == first.PreconditionHash {
		t.Fatal("move proposal precondition did not change after rename")
	}
	if _, err := f.execute("engagements_set_assignee_v1", map[string]any{"engagementId": value.ID.String(), "assigneeId": f.owner.UserID.String()}); err != nil {
		t.Fatal(err)
	}
	revision := NotesRevision("")
	if _, err := f.execute("engagements_notes_set_v1", map[string]any{"engagementId": value.ID.String(), "notes": "Fresh notes", "revision": revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.execute("engagements_notes_set_v1", map[string]any{"engagementId": value.ID.String(), "notes": "Stale notes", "revision": revision}); err == nil {
		t.Fatal("stale notes revision succeeded")
	}
	if _, err := f.execute("engagements_move_v1", moveInput); err != nil {
		t.Fatal(err)
	}
	if _, err := f.execute("engagement_stages_create_v1", map[string]any{"name": "Empty", "kind": "open"}); err != nil {
		t.Fatal(err)
	}
	response, err := f.execute("engagements_stages_list_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	var emptyID string
	for _, stage := range decodeReply[[]stageView](t, response) {
		if stage.Name == "Empty" {
			emptyID = stage.ID
		}
	}
	if _, err := f.execute("engagement_stages_rename_v1", map[string]any{"stageId": emptyID, "name": "Unused"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.execute("engagement_stages_archive_v1", map[string]any{"stageId": emptyID}); err != nil {
		t.Fatal(err)
	}
	updated, err := f.service.Get(f.ctx, f.owner, f.workspace, value.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Approved" || updated.Notes != "Fresh notes" || updated.StageID != f.working.ID || updated.AssigneeID != f.owner.UserID {
		t.Fatalf("updated engagement = %+v", updated)
	}
}

func TestEngagementBulkMoveReportsEachItem(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	first := f.createEngagement("First")
	second := f.createEngagement("Second")
	raw := json.RawMessage(`{"items":[
		{"engagementId":"` + first.ID.String() + `","stageId":"` + f.working.ID.String() + `"},
		{"engagementId":"` + first.ID.String() + `","stageId":"` + f.working.ID.String() + `"},
		{"engagementId":"` + second.ID.String() + `","stageId":"missing"},
		{"engagementId":"` + ID(999999).String() + `","stageId":"` + f.working.ID.String() + `"}
	]}`)
	response, err := f.kernel.Execute(f.ctx, usecases.Request{
		UseCase: "engagements_bulk_move_v1", Surface: usecases.SurfaceAPI,
		PrincipalKind: usecases.PrincipalAPIToken, Actor: f.owner, WorkspaceID: f.workspace,
		Input: raw,
	})
	if err != nil {
		t.Fatal(err)
	}
	var reply usecases.BatchReply[engagementActionResult]
	data, err := json.Marshal(response.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatal(err)
	}
	if len(reply.Items) != 3 {
		t.Fatalf("bulk items = %+v", reply.Items)
	}
	if reply.Items[0].Status != "moved" || reply.Items[0].Result == nil || reply.Items[0].Result.Reference == nil {
		t.Fatalf("first bulk item = %+v", reply.Items[0])
	}
	if reply.Items[1].Status != "failed" || reply.Items[1].Code != "invalid_input" {
		t.Fatalf("invalid stage item = %+v", reply.Items[1])
	}
	if reply.Items[2].Status != "skipped" || reply.Items[2].Code != "not_found" {
		t.Fatalf("missing item = %+v", reply.Items[2])
	}
	updated, err := f.service.Get(f.ctx, f.owner, f.workspace, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.StageID != f.working.ID {
		t.Fatalf("moved stage = %d, want %d", updated.StageID, f.working.ID)
	}
}

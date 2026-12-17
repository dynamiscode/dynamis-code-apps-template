package engagement

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestMoveUseCaseRunsThroughRegistryAndKernel(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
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
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "engagements:update")
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 0)
	client, err := clientService.Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Acme"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth)
	first, err := service.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "New", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Working", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	engagement, err := service.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Engagement", ClientID: client.ID, StageID: first.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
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
	input, _ := json.Marshal(map[string]string{"engagementId": engagement.ID.String(), "stageId": second.ID.String()})
	proposal, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "engagements_move_v1", Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: owner, WorkspaceID: boot.WorkspaceID,
		Input: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	if proposal, ok := proposal.(workspacetools.Proposal); !ok || proposal.TargetType != "engagement" || proposal.PreconditionHash == "" {
		t.Fatalf("proposal = %#v", proposal)
	}
	response, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "engagements_move_v1", Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: owner, WorkspaceID: boot.WorkspaceID,
		Input: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Reference == nil || response.Reference.ID != engagement.ID.String() {
		t.Fatalf("response reference = %+v", response.Reference)
	}
	updated, err := service.Get(ctx, owner, boot.WorkspaceID, engagement.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.StageID != second.ID {
		t.Fatalf("stage = %d, want %d", updated.StageID, second.ID)
	}
}

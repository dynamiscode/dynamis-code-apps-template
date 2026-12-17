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
)

func TestActionUseCasesThroughKernel(t *testing.T) {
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
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "engagements:create")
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
	descriptors, err := service.ActionUseCases()
	if err != nil {
		t.Fatal(err)
	}
	baseDescriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	descriptors = append(baseDescriptors, descriptors...)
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
	execute := func(id string, input any) (usecases.Response, error) {
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		surface, kind := usecases.SurfaceAssistant, usecases.PrincipalAssistantDelegation
		if id == "engagements_bulk_move_v1" {
			surface, kind = usecases.SurfaceAPI, usecases.PrincipalAPIToken
		}
		return kernel.Execute(ctx, usecases.Request{
			UseCase: id, Surface: surface,
			PrincipalKind: kind, Actor: owner, WorkspaceID: boot.WorkspaceID,
			Input: raw,
		})
	}
	created, err := execute("engagements_create_v1", map[string]any{
		"name": "First engagement", "clientId": client.ID.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var createdData engagementActionResult
	raw, _ := json.Marshal(created.Data)
	if err := json.Unmarshal(raw, &createdData); err != nil {
		t.Fatal(err)
	}
	if ParseID(createdData.EngagementID) == 0 {
		t.Fatalf("created engagement id = %q", createdData.EngagementID)
	}
	if _, err := execute("engagements_notes_set_v1", map[string]any{
		"engagementId": createdData.EngagementID, "notes": "Updated notes",
	}); err != nil {
		t.Fatal(err)
	}
	moved, err := execute("engagements_bulk_move_v1", map[string]any{
		"items": []map[string]any{{
			"engagementId": createdData.EngagementID, "stageId": second.ID.String(),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var reply usecases.BatchReply[engagementActionResult]
	raw, _ = json.Marshal(moved.Data)
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatal(err)
	}
	if len(reply.Items) != 1 || reply.Items[0].Status != "moved" {
		t.Fatalf("batch reply = %#v", reply)
	}
	value, err := service.Get(ctx, owner, boot.WorkspaceID, ParseID(createdData.EngagementID))
	if err != nil {
		t.Fatal(err)
	}
	if value.StageID != second.ID || value.Notes != "Updated notes" {
		t.Fatalf("engagement = %#v", value)
	}
	if _, err := execute("engagement_stages_rename_v1", map[string]any{
		"stageId": first.ID.String(), "name": "Renamed",
	}); err != nil {
		t.Fatal(err)
	}
}

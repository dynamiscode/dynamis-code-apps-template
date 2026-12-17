package clients

import (
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestBulkUseCasesExecuteThroughKernel(t *testing.T) {
	f := newFixture(t)
	first, err := f.service.Create(f.ctx, f.member, f.workspaceID, Input{DisplayName: "First"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.service.Create(f.ctx, f.member, f.workspaceID, Input{DisplayName: "Second"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	descriptors, err := f.service.BulkUseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	missing := ClientID(999999).String()
	result, err := kernel.Execute(f.ctx, usecases.Request{
		UseCase: "clients_bulk_archive_v1", Surface: usecases.SurfaceAPI,
		PrincipalKind: usecases.PrincipalAPIToken, Actor: f.member, WorkspaceID: f.workspaceID,
		Input: json.RawMessage(`{"items":[{"clientId":"` + first.ID.String() + `"},{"clientId":"` + second.ID.String() + `"},{"clientId":"` + missing + `"},{"clientId":"not-an-id"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	batch, ok := result.Data.(usecases.BatchReply[BulkClientResult])
	if !ok {
		t.Fatalf("batch response data = %T, want BatchReply", result.Data)
	}
	if len(batch.Items) != 4 || batch.Items[0].Status != "archived" || batch.Items[1].Status != "archived" || batch.Items[2].Status != "skipped" || batch.Items[3].Status != "failed" {
		t.Fatalf("batch items = %+v", batch.Items)
	}
	for _, clientID := range []ClientID{first.ID, second.ID} {
		client, err := f.service.Get(f.ctx, f.member, f.workspaceID, clientID)
		if err != nil {
			t.Fatal(err)
		}
		if client.ArchivedAt == nil {
			t.Fatalf("client %s was not archived", clientID)
		}
	}
	if _, err := kernel.Execute(f.ctx, usecases.Request{
		UseCase: "clients_bulk_archive_v1", Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: f.viewer, WorkspaceID: f.workspaceID,
		Input: json.RawMessage(`{"items":[{"clientId":"` + first.ID.String() + `"}]}`),
	}); err == nil {
		t.Fatal("viewer batch archive succeeded without permission")
	}
}

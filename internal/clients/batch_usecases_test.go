package clients

import (
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestClientBatchUseCasesRegisterAndExecute(t *testing.T) {
	f := newFixture(t)
	parents, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	batches, err := BatchUseCases(parents)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range append(parents, batches...) {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"clients_bulk_create_v1", "clients_bulk_update_v1", "clients_value_bulk_set_v1",
		"clients_value_bulk_clear_v1", "clients_timeline_bulk_add_v1",
		"client_fields_bulk_define_v1", "client_fields_bulk_archive_v1",
		"client_fields_bulk_restore_v1", "client_field_options_bulk_add_v1",
		"client_field_options_bulk_delete_v1",
	} {
		descriptor, ok := registry.Get(id)
		if !ok {
			t.Fatalf("missing batch %q", id)
		}
		parent, _ := registry.Get(descriptor.Batch.Action)
		if parent == nil || descriptor.Risk != parent.Risk || descriptor.Classification != parent.Classification ||
			len(descriptor.Permissions) != len(parent.Permissions) || descriptor.Permissions[0] != parent.Permissions[0] {
			t.Fatalf("batch %q does not inherit parent metadata", id)
		}
	}
	if _, ok := registry.Get("clients_bulk_archive_v1"); !ok {
		t.Fatal("existing bulk archive batch was removed")
	}
	if _, ok := registry.Get("clients_archive_bulk_v1"); ok {
		t.Fatal("duplicate archive batch was registered")
	}
	kernel, err := usecases.NewKernel(registry, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	response, err := kernel.Execute(f.ctx, usecases.Request{
		UseCase: "clients_bulk_create_v1", Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: f.member, WorkspaceID: f.workspaceID,
		Input: json.RawMessage(`{"items":[{"displayName":"Alpha"},{"displayName":"Alpha"},{"displayName":""}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	reply, ok := response.Data.(usecases.BatchReply[any])
	if !ok || len(reply.Items) != 2 || reply.Items[0].Status != "completed" || reply.Items[1].Status != "failed" {
		t.Fatalf("batch create reply = %#v", response.Data)
	}
	if _, err := kernel.Execute(f.ctx, usecases.Request{
		UseCase: "clients_bulk_create_v1", Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation, Actor: f.viewer, WorkspaceID: f.workspaceID,
		Input: json.RawMessage(`{"items":[{"displayName":"Denied"}]}`),
	}); err == nil {
		t.Fatal("viewer batch create succeeded without permission")
	}
}

package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func webhookUseCaseKernel(t *testing.T, service *Service) (*usecases.Registry, *usecases.Kernel) {
	t.Helper()
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, service.auth)
	if err != nil {
		t.Fatal(err)
	}
	return registry, kernel
}

func webhookExecute(t *testing.T, kernel *usecases.Kernel, actor identity.Principal, workspace identity.WorkspaceID, id string, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: raw, RequestID: "req-webhook",
	})
}

func TestWebhookUseCasesRedactSecretsAndProjectDeliveries(t *testing.T) {
	ctx := context.Background()
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	registry, kernel := webhookUseCaseKernel(t, service)
	if len(registry.All()) != 5 {
		t.Fatalf("registered use cases = %d, want 5", len(registry.All()))
	}
	for _, id := range []string{"webhooks_list_v1", "webhook_create_v1", "webhook_delete_v1", "webhook_secret_rotate_v1", "webhook_deliveries_list_v1"} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing use case %q", id)
		}
	}
	createDescriptor, _ := registry.Get("webhook_create_v1")
	if createDescriptor.Propose() == nil || createDescriptor.EffectiveClassification().Category != usecases.ActionCategoryCredentials {
		t.Fatalf("create descriptor = %#v", createDescriptor)
	}
	for _, id := range []string{"webhooks_list_v1", "webhook_delete_v1", "webhook_deliveries_list_v1"} {
		if descriptor, _ := registry.Get(id); descriptor == nil || !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must be assistant-visible", id)
		}
	}
	for _, id := range []string{"webhook_create_v1", "webhook_secret_rotate_v1"} {
		if descriptor, _ := registry.Get(id); descriptor == nil || descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s returns a signing secret and must stay user-only", id)
		}
	}
	tokenID := webhookTestToken(t, auth, owner)
	createdResponse, err := webhookExecute(t, kernel, owner, owner.WorkspaceID, "webhook_create_v1", map[string]any{
		"name": "items", "url": "https://hooks.example.test/events", "events": []string{"client.created"}, "tokenId": tokenID.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var created webhookCreatedView
	raw, _ := json.Marshal(createdResponse.Data)
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	if created.Secret == "" || created.Webhook.ID == "" || created.Webhook.Name != "items" {
		t.Fatalf("created webhook = %+v", created)
	}
	if createdResponse.Reference == nil || createdResponse.Reference.Type != "webhook" {
		t.Fatalf("create reference = %#v", createdResponse.Reference)
	}

	listResponse, err := webhookExecute(t, kernel, owner, owner.WorkspaceID, "webhooks_list_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	listJSON, _ := json.Marshal(listResponse)
	if strings.Contains(string(listJSON), created.Secret) {
		t.Fatalf("list leaked webhook secret: %s", listJSON)
	}
	var listed webhooksContextView
	raw, _ = json.Marshal(listResponse.Data)
	if err := json.Unmarshal(raw, &listed); err != nil || len(listed.Webhooks) != 1 || listed.Webhooks[0].AuthorityStatus != "active" {
		t.Fatalf("listed = %+v err=%v", listed, err)
	}

	rotatedResponse, err := webhookExecute(t, kernel, owner, owner.WorkspaceID, "webhook_secret_rotate_v1", map[string]any{"webhookId": created.Webhook.ID})
	if err != nil {
		t.Fatal(err)
	}
	var rotated webhookSecretView
	raw, _ = json.Marshal(rotatedResponse.Data)
	if err := json.Unmarshal(raw, &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.Secret == "" || rotated.Secret == created.Secret {
		t.Fatalf("rotated secret = %q", rotated.Secret)
	}
	rotateAfterList, err := webhookExecute(t, kernel, owner, owner.WorkspaceID, "webhooks_list_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	rotateListJSON, _ := json.Marshal(rotateAfterList)
	if strings.Contains(string(rotateListJSON), rotated.Secret) || strings.Contains(string(rotateListJSON), created.Secret) {
		t.Fatalf("list leaked rotated secret: %s", rotateListJSON)
	}

	// Proposal metadata never includes generated or existing secret material.
	proposal, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "webhook_create_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: owner.WorkspaceID,
		Input: json.RawMessage(`{"name":"other","url":"https://hooks.example.test/other","events":["client.updated"],"tokenId":"` + tokenID.String() + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	proposalJSON, _ := json.Marshal(proposal)
	for _, field := range []string{`"TargetSummary":"`, `"Consequences":"`, `"PreconditionHash":"`, `"PreconditionSummary":"`, `"Arguments":`} {
		if !strings.Contains(string(proposalJSON), field) {
			t.Fatalf("proposal missing %s: %s", field, proposalJSON)
		}
	}
	if strings.Contains(string(proposalJSON), created.Secret) || strings.Contains(string(proposalJSON), rotated.Secret) {
		t.Fatalf("proposal leaked secret material: %s", proposalJSON)
	}

	webhookID, err := ParseWebhookID(created.Webhook.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var eventID int64
	if err := db.QueryRowContext(ctx, `INSERT INTO webhook_events (workspace_id, event_type, created_at) VALUES (?, ?, ?) RETURNING id`, owner.WorkspaceID, "client.created", now).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO webhook_deliveries (webhook_id, event_id, event_type, payload, attempt_count, status, last_status_code, last_error, created_at)
		VALUES (?, ?, ?, ?, 1, 'failed', 500, ?, ?)`, int64(webhookID), eventID, "client.created", `{"data":{"secret":"sensitive-payload"}}`, "provider said top-secret-error", now); err != nil {
		t.Fatal(err)
	}
	deliveriesResponse, err := webhookExecute(t, kernel, owner, owner.WorkspaceID, "webhook_deliveries_list_v1", map[string]any{"webhookId": created.Webhook.ID})
	if err != nil {
		t.Fatal(err)
	}
	deliveriesJSON, _ := json.Marshal(deliveriesResponse)
	for _, forbidden := range []string{"sensitive-payload", "top-secret-error", created.Secret, rotated.Secret, `"payload"`} {
		if strings.Contains(string(deliveriesJSON), forbidden) {
			t.Fatalf("deliveries leaked %q: %s", forbidden, deliveriesJSON)
		}
	}
	var deliveries webhookDeliveriesContextView
	raw, _ = json.Marshal(deliveriesResponse.Data)
	if err := json.Unmarshal(raw, &deliveries); err != nil || len(deliveries.Deliveries) != 1 || deliveries.Deliveries[0].LastErrorKey != "unknown" {
		t.Fatalf("deliveries = %+v err=%v", deliveries, err)
	}

	deleteProposal, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "webhook_delete_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: owner.WorkspaceID,
		Input: json.RawMessage(`{"webhookId":"` + created.Webhook.ID + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if encoded, _ := json.Marshal(deleteProposal); !strings.Contains(string(encoded), "PreconditionHash") {
		t.Fatalf("delete proposal = %s", encoded)
	}

	deletedResponse, err := webhookExecute(t, kernel, owner, owner.WorkspaceID, "webhook_delete_v1", map[string]any{"webhookId": created.Webhook.ID, "confirm": true})
	if err != nil {
		t.Fatal(err)
	}
	var deleted webhookDeletedView
	raw, _ = json.Marshal(deletedResponse.Data)
	if err := json.Unmarshal(raw, &deleted); err != nil || !deleted.Deleted || deletedResponse.Reference == nil {
		t.Fatalf("deleted = %+v err=%v ref=%#v", deleted, err, deletedResponse.Reference)
	}

	readOnly, err := auth.CreateAPIToken(ctx, owner, "read only", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	readOnlyPrincipal, err := auth.AuthenticateAPIToken(ctx, readOnly.Secret, "clients:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := webhookExecute(t, kernel, readOnlyPrincipal, owner.WorkspaceID, "webhook_create_v1", map[string]any{
		"name": "denied", "url": "https://hooks.example.test/denied", "events": []string{"client.created"}, "tokenId": tokenID.String(),
	}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("unauthorized create error = %v", err)
	}
}

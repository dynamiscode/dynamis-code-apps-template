package workspaceemail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func workspaceEmailKernel(t *testing.T, service *Service) (*usecases.Registry, *usecases.Kernel) {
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

func workspaceEmailExecute(t *testing.T, kernel *usecases.Kernel, actor identity.Principal, workspace identity.WorkspaceID, id string, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: raw, RequestID: "req-email",
	})
}

func TestWorkspaceEmailUseCasesMaskSecretsAndPropose(t *testing.T) {
	ctx := context.Background()
	service, _, owner, _ := testService(t, nil)
	registry, kernel := workspaceEmailKernel(t, service)
	if len(registry.All()) != 2 {
		t.Fatalf("registered use cases = %d, want 2", len(registry.All()))
	}
	get, ok := registry.Get("workspace_email_get_v1")
	if !ok || get.Risk != usecases.RiskRead || len(get.Permissions) != 1 || get.Permissions[0] != "workspace_email:read" || !get.Supports(usecases.SurfaceAssistant) {
		t.Fatalf("get descriptor = %#v", get)
	}
	update, ok := registry.Get("workspace_email_update_v1")
	if !ok || update.Risk != usecases.RiskWrite || update.Propose() == nil || update.EffectiveClassification().Category != usecases.ActionCategoryExternalDelivery || !update.Supports(usecases.SurfaceAssistant) {
		t.Fatalf("update descriptor = %#v", update)
	}

	initial, err := workspaceEmailExecute(t, kernel, owner, owner.WorkspaceID, "workspace_email_get_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(initial.Data)
	var view workspaceEmailSettingsView
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Configured || view.PasswordSet || view.AccountTokenSet {
		t.Fatalf("initial settings = %+v", view)
	}

	saved, err := workspaceEmailExecute(t, kernel, owner, owner.WorkspaceID, "workspace_email_update_v1", map[string]any{
		"provider": "smtp", "senderName": "Alpha", "senderAddress": "mailer@alpha.example",
		"host": "smtp.alpha.example", "port": 587, "username": "alpha", "password": "top-secret-password",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Reference == nil || saved.Reference.Type != "workspace_email" {
		t.Fatalf("update reference = %#v", saved.Reference)
	}
	encoded, _ := json.Marshal(saved)
	if strings.Contains(string(encoded), "top-secret-password") {
		t.Fatalf("saved settings leaked secret: %s", encoded)
	}
	var envelope struct {
		Data workspaceEmailSettingsView `json:"data"`
	}
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.Data.Configured || !envelope.Data.PasswordSet || envelope.Data.Provider != "smtp" {
		t.Fatalf("saved settings = %+v", envelope.Data)
	}

	proposal, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "workspace_email_update_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: owner, WorkspaceID: owner.WorkspaceID,
		Input: json.RawMessage(`{"provider":"smtp","senderName":"New","senderAddress":"mailer@alpha.example","host":"smtp.alpha.example","port":587,"username":"alpha","password":"another-secret"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	proposalJSON, _ := json.Marshal(proposal)
	if strings.Contains(string(proposalJSON), "another-secret") {
		t.Fatalf("proposal leaked secret: %s", proposalJSON)
	}
	proposalText := string(proposalJSON)
	for _, field := range []string{`"PreconditionHash":"`, `"TargetSummary":"`, `"Consequences":"`, `"Arguments":`} {
		if !strings.Contains(proposalText, field) {
			t.Fatalf("proposal missing %s: %s", field, proposalText)
		}
	}
	// The precondition fingerprint covers masked settings only (secret values
	// are never hashed): provider|sender|name|host|port|username|passwordSet|tokenSet.
	var decodedProposal struct {
		PreconditionHash string `json:"PreconditionHash"`
	}
	if err := json.Unmarshal(proposalJSON, &decodedProposal); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("smtp|mailer@alpha.example|Alpha|smtp.alpha.example|587|alpha|true|false"))
	if decodedProposal.PreconditionHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("precondition hash = %q, want masked-settings fingerprint %q", decodedProposal.PreconditionHash, hex.EncodeToString(sum[:]))
	}

	// A member without the email permissions is rejected by the kernel.
	other := identity.Principal{UserID: 999, WorkspaceID: owner.WorkspaceID, Role: identity.Member}
	if _, err := workspaceEmailExecute(t, kernel, other, owner.WorkspaceID, "workspace_email_get_v1", map[string]any{}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("unauthorized get error = %v", err)
	}
}

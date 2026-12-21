package workspaceemail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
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
	if len(registry.All()) != 3 {
		t.Fatalf("registered use cases = %d, want 3", len(registry.All()))
	}
	get, ok := registry.Get("workspace_email_get_v1")
	if !ok || get.Risk != usecases.RiskRead || len(get.Permissions) != 1 || get.Permissions[0] != "workspace_email:read" || !get.Supports(usecases.SurfaceAssistant) {
		t.Fatalf("get descriptor = %#v", get)
	}
	update, ok := registry.Get("workspace_email_update_v1")
	if !ok || update.Risk != usecases.RiskWrite || update.Propose() == nil || update.EffectiveClassification().Category != usecases.ActionCategoryExternalDelivery || !update.Supports(usecases.SurfaceAssistant) {
		t.Fatalf("update descriptor = %#v", update)
	}
	approvalDescriptor, ok := registry.Get("workspace_email_operational_approval_update_v1")
	if !ok || approvalDescriptor.Risk != usecases.RiskWrite || approvalDescriptor.Propose() == nil || approvalDescriptor.EffectiveClassification().Category != usecases.ActionCategoryExternalDelivery || !approvalDescriptor.Supports(usecases.SurfaceAssistant) {
		t.Fatalf("operational approval descriptor = %#v", approvalDescriptor)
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
	if view.OperationalApproval.Status != OperationalApprovalStatusNotConfigured || view.OperationalApproval.Effective ||
		view.OperationalApproval.Reason != OperationalBasisReasonMissing || !view.OperationalApproval.CanManage {
		t.Fatalf("initial operational approval = %+v", view.OperationalApproval)
	}
	approved, err := workspaceEmailExecute(t, kernel, owner, owner.WorkspaceID, "workspace_email_operational_approval_update_v1", map[string]any{
		"action": "approve", "lawfulBasis": "Owner approved operational lawful basis", "expectedRevision": 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if approved.Reference == nil || approved.Reference.Type != "workspace_email" {
		t.Fatalf("approval reference = %#v", approved.Reference)
	}
	var approvalEnvelope struct {
		Data workspaceEmailSettingsView `json:"data"`
	}
	approvalEncoded, _ := json.Marshal(approved)
	if err := json.Unmarshal(approvalEncoded, &approvalEnvelope); err != nil {
		t.Fatal(err)
	}
	if !approvalEnvelope.Data.OperationalApproval.Effective || approvalEnvelope.Data.OperationalApproval.Revision != 1 ||
		approvalEnvelope.Data.OperationalApproval.ApprovedByUserID == nil || *approvalEnvelope.Data.OperationalApproval.ApprovedByUserID != owner.UserID {
		t.Fatalf("approved operational approval = %+v", approvalEnvelope.Data.OperationalApproval)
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
	// are never hashed): provider|sender|name|host|port|username|passwordSet|tokenSet|webhookSecretSet.
	var decodedProposal struct {
		PreconditionHash string `json:"PreconditionHash"`
	}
	if err := json.Unmarshal(proposalJSON, &decodedProposal); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("smtp|mailer@alpha.example|Alpha|smtp.alpha.example|587|alpha|true|false|false"))
	if decodedProposal.PreconditionHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("precondition hash = %q, want masked-settings fingerprint %q", decodedProposal.PreconditionHash, hex.EncodeToString(sum[:]))
	}

	// A member without the email permissions is rejected by the kernel.
	other := identity.Principal{UserID: 999, WorkspaceID: owner.WorkspaceID, Role: identity.Member}
	if _, err := workspaceEmailExecute(t, kernel, other, owner.WorkspaceID, "workspace_email_get_v1", map[string]any{}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("unauthorized get error = %v", err)
	}
}

func TestWorkspaceEmailUseCaseErrorLegacyCodes(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		err      error
		status   int
		code     string
		detail   string
		fields   map[string]string
	}{
		{"password required", ProviderResend, ErrPasswordRequired, http.StatusUnprocessableEntity, "email-password-required", "Enter the password or API key again when the provider, server, port, or username changes.", map[string]string{"password": "Enter the password or API key again when the provider, server, port, or username changes."}},
		{"account token required", ProviderPostmark, ErrAccountTokenRequired, http.StatusUnprocessableEntity, "email-account-token-required", "Enter the Postmark account token on the first save. Nothing was saved.", map[string]string{"accountToken": "Enter the Postmark account token on the first save."}},
		{"smtp check failed", ProviderSMTP, &LoginError{Reason: "dial refused"}, http.StatusUnprocessableEntity, "email-check-failed", "SMTP login test failed. Check the host, port, username, and password. Nothing was saved.", nil},
		{"resend check failed", ProviderResend, &LoginError{Reason: "bad key"}, http.StatusUnprocessableEntity, "email-check-failed", "Resend check failed. Check the API key, then save again. Nothing was saved.", nil},
		{"postmark check failed", ProviderPostmark, &LoginError{Reason: "bad token"}, http.StatusUnprocessableEntity, "email-check-failed", "Postmark check failed. Check the server and account tokens, then save again. Nothing was saved.", nil},
		{"invalid", ProviderSMTP, ErrInvalidInput, http.StatusUnprocessableEntity, "email-invalid", "The email settings are invalid.", nil},
		{"operational invalid", ProviderSMTP, ErrOperationalApprovalInvalid, http.StatusUnprocessableEntity, "email-operational-invalid", "Enter the approved operational email lawful basis.", map[string]string{"lawfulBasis": "Enter the approved operational email lawful basis."}},
		{"operational stale", ProviderSMTP, ErrOperationalApprovalConflict, http.StatusConflict, "email-operational-stale", "Operational email approval changed while you were saving. Review the current approval and try again.", nil},
		{"stale", ProviderSMTP, ErrSettingsStale, http.StatusConflict, "email-settings-stale", "Email settings changed while you were saving. Review the current settings and try again.", nil},
		{"secret key", ProviderSMTP, ErrSecretKey, http.StatusUnprocessableEntity, "email-secret-key", "Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.", nil},
		{"unreadable", ProviderSMTP, ErrUnreadable, http.StatusUnprocessableEntity, "email-save-failed", "The email settings could not be saved.", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mapped := workspaceEmailUseCaseError(tc.provider, tc.err)
			var problem interface{ HTTPProblem() (int, string, string) }
			if !errors.As(mapped, &problem) {
				t.Fatalf("mapped error %v does not expose HTTPProblem", mapped)
			}
			status, code, detail := problem.HTTPProblem()
			if status != tc.status || code != tc.code || detail != tc.detail {
				t.Fatalf("HTTPProblem() = (%d, %q, %q), want (%d, %q, %q)", status, code, detail, tc.status, tc.code, tc.detail)
			}
			if !errors.Is(mapped, tc.err) {
				t.Fatalf("mapped error does not wrap %v: %v", tc.err, mapped)
			}
			var fieldsProblem interface{ HTTPProblemFields() map[string]string }
			if errors.As(mapped, &fieldsProblem) {
				got := fieldsProblem.HTTPProblemFields()
				if len(got) != len(tc.fields) {
					t.Fatalf("fields = %v, want %v", got, tc.fields)
				}
				for k, v := range tc.fields {
					if got[k] != v {
						t.Fatalf("fields[%q] = %q, want %q", k, got[k], v)
					}
				}
			} else if len(tc.fields) > 0 {
				t.Fatalf("mapped error does not expose fields, want %v", tc.fields)
			}
		})
	}
	for _, err := range []error{ErrPasswordRequired, ErrAccountTokenRequired, ErrInvalidInput, ErrOperationalApprovalInvalid, &LoginError{Reason: "x"}} {
		if !errors.Is(workspaceEmailUseCaseError(ProviderSMTP, err), usecases.ErrInvalidInput) {
			t.Fatalf("error %v should wrap usecases.ErrInvalidInput", err)
		}
	}
	if got := workspaceEmailUseCaseError(ProviderSMTP, nil); got != nil {
		t.Fatalf("nil error mapped to %v", got)
	}
}

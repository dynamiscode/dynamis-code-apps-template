package identity_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	identityusecases "example.com/dynamis-code/apps-template/internal/identity/usecases"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func identityUseCaseService(t *testing.T) (*identity.Service, identity.BootstrapResult) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "identity-usecases.db"),
		MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return service, bootstrap
}

func TestIdentityWorkspaceUseCasesRegisterAndValidate(t *testing.T) {
	service, _ := identityUseCaseService(t)
	descriptors, err := identityusecases.UseCases(service)
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptors) == 0 {
		t.Fatal("expected identity workspace use cases")
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("validate identity use cases: %v", err)
	}
	if members, _ := registry.Get("workspace_members_list"); members == nil || !members.Supports(usecases.SurfaceAssistant) {
		t.Fatal("workspace_members_list must be assistant-visible")
	}
	for _, id := range []string{"workspace_member_role_change", "workspace_member_remove", "workspace_token_create", "ownership_transfer_propose", "workspace_leave"} {
		if descriptor, _ := registry.Get(id); descriptor == nil || descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("sensitive identity action %s must stay user-only", id)
		}
	}
	for _, id := range []string{
		"workspace_members_list", "workspace_member_role_change", "workspace_member_remove",
		"workspace_roles_list", "workspace_role_get", "workspace_role_catalog_list",
		"workspace_role_preview", "workspace_role_apply",
		"workspace_invitations_list", "workspace_invitation_create", "workspace_invitation_revoke",
		"workspace_member_tokens_list", "workspace_member_token_create",
		"workspace_tokens_list", "workspace_token_create", "workspace_token_revoke",
		"workspace_provisioning_get", "provisioning_credential_create", "provisioning_default_role_set",
		"ownership_context_get", "ownership_transfer_propose", "ownership_transfer_accept",
		"ownership_transfer_cancel", "workspace_leave",
		"workspace_allowances_list", "workspace_allowance_set", "workspace_creator_attest",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Errorf("registered identity use cases omit %q", id)
		}
	}
	tokenDescriptors, err := identityusecases.InvitationTokenUseCases(service)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range tokenDescriptors {
		if descriptor.Scope != usecases.ScopeToken || len(descriptor.Permissions) != 0 || descriptor.TokenKind == "" {
			t.Errorf("%s must be token-scoped without workspace permissions", descriptor.ID)
		}
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("validate identity use cases: %v", err)
	}
	for _, id := range []string{
		"invitation_proof_check", "invitation_proof_complete",
		"invitation_landing_check", "invitation_landing_register",
		"invitation_continue_begin", "invitation_continue_check", "invitation_continue_accept",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Errorf("registered identity use cases omit %q", id)
		}
	}
}

func TestIdentityAccountUseCasesAreSelfScopedWithoutPermissions(t *testing.T) {
	service, _ := identityUseCaseService(t)
	descriptors, err := identityusecases.AccountUseCases(service)
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptors) != 13 {
		t.Fatalf("expected 13 account use cases, got %d", len(descriptors))
	}
	seen := map[string]bool{}
	for _, descriptor := range descriptors {
		seen[descriptor.ID] = true
		if descriptor.Scope != usecases.ScopeSelf {
			t.Errorf("%s scope = %q, want self", descriptor.ID, descriptor.Scope)
		}
		if len(descriptor.Permissions) != 0 {
			t.Errorf("%s declares permissions %#v, want none", descriptor.ID, descriptor.Permissions)
		}
		if len(descriptor.PrincipalKinds) != 1 || descriptor.PrincipalKinds[0] != usecases.PrincipalUser {
			t.Errorf("%s principal kinds = %#v, want user only", descriptor.ID, descriptor.PrincipalKinds)
		}
		if descriptor.Writable() && descriptor.EffectiveClassification().Class == usecases.ActionClassUnclassified {
			t.Errorf("%s write is unclassified", descriptor.ID)
		}
	}
	accountRegistry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := accountRegistry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := accountRegistry.Validate(); err != nil {
		t.Fatalf("validate account use cases: %v", err)
	}
	for _, id := range []string{
		"account_profile_get", "account_profile_update", "account_locale_set",
		"account_notification_preferences_update", "account_security_get",
		"account_totp_start", "account_totp_complete", "account_totp_remove",
		"account_passkey_start", "account_passkey_complete", "account_passkey_remove",
		"account_sessions_list", "account_session_revoke",
	} {
		if !seen[id] {
			t.Errorf("account use cases omit %q", id)
		}
	}
}

func TestIdentityUseCaseExecutesThroughKernel(t *testing.T) {
	service, bootstrap := identityUseCaseService(t)
	ctx := context.Background()
	registry := usecases.NewRegistry()
	for _, group := range []func(*identity.Service) ([]*usecases.Descriptor, error){
		identityusecases.UseCases, identityusecases.AccountUseCases, identityusecases.InvitationTokenUseCases,
	} {
		descriptors, err := group(service)
		if err != nil {
			t.Fatal(err)
		}
		for _, descriptor := range descriptors {
			if err := registry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
		}
	}
	kernel, err := usecases.NewKernel(registry, service)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	response, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_members_list", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID,
		Input: json.RawMessage(`{}`), RequestID: "req-identity-usecases",
	})
	if err != nil {
		t.Fatalf("execute workspace_members_list: %v", err)
	}
	if response.Reference == nil || response.Reference.Type != "workspace_member" {
		t.Fatalf("unexpected member list response: %#v", response)
	}
	inviter, err := service.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.Permission("invitations:create"))
	if err != nil {
		t.Fatal(err)
	}
	accountActor, err := service.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	accountResponse, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "account_profile_get", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: identity.Principal{UserID: accountActor.UserID},
		Input: json.RawMessage(`{}`), RequestID: "req-identity-usecases",
	})
	if err != nil {
		t.Fatalf("execute account_profile_get: %v", err)
	}
	if accountResponse.Summary != "Read account profile." {
		t.Fatalf("unexpected account profile response: %#v", accountResponse)
	}
	tokenCtx := usecases.WithVerifiedToken(ctx, usecases.VerifiedToken{Kind: "invitation_proof", Subject: "invitation-1"})
	if _, err := kernel.Execute(tokenCtx, usecases.Request{
		UseCase: "invitation_proof_check", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalCapabilityToken, Input: json.RawMessage(`{"token":"not-a-real-token"}`),
		RequestID: "req-identity-usecases",
	}); err != nil {
		t.Fatalf("execute invitation_proof_check: %v", err)
	}
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "workspace_invitation_create", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: inviter, WorkspaceID: bootstrap.WorkspaceID,
		Input: json.RawMessage(`{"email":"invitee@example.com","role":"admin"}`), RequestID: "req-identity-usecases",
	}); err != nil {
		t.Fatalf("execute workspace_invitation_create: %v", err)
	}
}

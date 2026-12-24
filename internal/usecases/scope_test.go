package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func defineScopeFixture(t *testing.T, meta usecases.Meta, handler usecases.Handler[struct{}, string], options ...usecases.Option) *usecases.Descriptor {
	t.Helper()
	descriptor, err := usecases.Define[struct{}, string](meta, handler, options...)
	if err != nil {
		t.Fatal(err)
	}
	return descriptor
}

func TestRegistryScopePermissionRules(t *testing.T) {
	registry := usecases.NewRegistry()
	self := defineScopeFixture(t, usecases.Meta{
		ID: "account_profile_read", Version: "v1", Title: "Read profile", Description: "Read the actor's profile.",
		Permissions: nil, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeSelf,
	}, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})
	if err := registry.Register(self); err != nil {
		t.Fatalf("register zero-permission self scope: %v", err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("validate zero-permission self scope: %v", err)
	}

	workspace := defineScopeFixture(t, usecases.Meta{
		ID: "clients_empty_list", Version: "v1", Title: "List clients", Description: "List clients.",
		Permissions: nil, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeWorkspace,
	}, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})
	if err := registry.Register(workspace); err == nil || !strings.Contains(err.Error(), "must declare at least one permission") {
		t.Fatalf("register zero-permission workspace scope error = %v", err)
	}

	tokenMeta := usecases.Meta{
		ID: "invitation_proof_check", Version: "v1", Title: "Check invitation proof", Description: "Check an invitation proof token.",
		Permissions: nil, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalCapabilityToken},
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeToken,
		TokenKind: "invitation_email_proof",
	}
	if err := registry.Register(defineScopeFixture(t, tokenMeta, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})); err != nil {
		t.Fatalf("register token scope: %v", err)
	}

	missingKind := tokenMeta
	missingKind.ID = "invitation_proof_missing_kind"
	missingKind.TokenKind = ""
	if err := registry.Register(defineScopeFixture(t, missingKind, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})); err == nil || !strings.Contains(err.Error(), "must declare a token kind") {
		t.Fatalf("register token scope without kind error = %v", err)
	}

	withPermission := tokenMeta
	withPermission.ID = "invitation_proof_permission"
	withPermission.Permissions = []identity.Permission{"clients:read"}
	if err := registry.Register(defineScopeFixture(t, withPermission, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})); err == nil || !strings.Contains(err.Error(), "must not declare workspace permissions") {
		t.Fatalf("register token scope with workspace permission error = %v", err)
	}

	wrongPrincipal := tokenMeta
	wrongPrincipal.ID = "invitation_proof_wrong_principal"
	wrongPrincipal.PrincipalKinds = usecases.UserPrincipalKinds()
	if err := registry.Register(defineScopeFixture(t, wrongPrincipal, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})); err == nil || !strings.Contains(err.Error(), "capability_token principal kind") {
		t.Fatalf("register token scope with user principal error = %v", err)
	}
}

func TestKernelScopeSelfZeroPermissionRequiresAuthenticatedActor(t *testing.T) {
	registry := usecases.NewRegistry()
	calls := 0
	descriptor := defineScopeFixture(t, usecases.Meta{
		ID: "account_profile_read", Version: "v1", Title: "Read profile", Description: "Read the actor's profile.",
		Permissions: nil, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeSelf,
	}, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		calls++
		return usecases.Reply[string]{Data: "profile"}, nil
	})
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	request := usecases.Request{
		UseCase: descriptor.ID, Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalUser,
		Actor: identity.Principal{UserID: 7}, Input: json.RawMessage(`{}`),
	}
	if _, err := kernel.Execute(context.Background(), request); err != nil {
		t.Fatalf("execute authenticated self scope: %v", err)
	}
	if calls != 1 {
		t.Fatalf("handler calls = %d, want 1", calls)
	}
	request.Actor.UserID = 0
	if _, err := kernel.Execute(context.Background(), request); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("execute unauthenticated self scope error = %v, want forbidden", err)
	}
	if calls != 1 {
		t.Fatalf("unauthenticated request reached handler: calls = %d", calls)
	}
}

func TestKernelScopeTokenRequiresVerifiedTokenContext(t *testing.T) {
	registry := usecases.NewRegistry()
	var observed usecases.VerifiedToken
	descriptor := defineScopeFixture(t, usecases.Meta{
		ID: "invitation_proof_check", Version: "v1", Title: "Check invitation proof", Description: "Check an invitation proof token.",
		Permissions: nil, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalCapabilityToken},
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeToken,
		TokenKind: "invitation_email_proof",
	}, func(_ context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		observed = ex.Token
		return usecases.Reply[string]{Data: "valid"}, nil
	})
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	request := usecases.Request{
		UseCase: descriptor.ID, Surface: usecases.SurfaceAPI,
		PrincipalKind: usecases.PrincipalCapabilityToken, Input: json.RawMessage(`{}`),
	}
	if _, err := kernel.Execute(context.Background(), request); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("execute without token context error = %v, want forbidden", err)
	}
	wrongKind := usecases.WithVerifiedToken(context.Background(), usecases.VerifiedToken{Kind: "public_intake", Subject: "form-1"})
	if _, err := kernel.Execute(wrongKind, request); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("execute with wrong token kind error = %v, want forbidden", err)
	}
	emptySubject := usecases.WithVerifiedToken(context.Background(), usecases.VerifiedToken{Kind: "invitation_email_proof"})
	if _, err := kernel.Execute(emptySubject, request); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("execute with empty token subject error = %v, want forbidden", err)
	}
	valid := usecases.WithVerifiedToken(context.Background(), usecases.VerifiedToken{Kind: "invitation_email_proof", Subject: "invitation-42"})
	response, err := kernel.Execute(valid, request)
	if err != nil {
		t.Fatalf("execute with verified token context: %v", err)
	}
	if response.Data != "valid" || observed.Kind != "invitation_email_proof" || observed.Subject != "invitation-42" {
		t.Fatalf("token execution response = %#v, observed = %#v", response, observed)
	}
}

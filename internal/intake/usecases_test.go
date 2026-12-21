package intake

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type intakeUseCaseFixture struct {
	service   *Service
	auth      *identity.Service
	principal identity.Principal
	workspace identity.WorkspaceID
	registry  *usecases.Registry
	kernel    *usecases.Kernel
}

func newIntakeUseCaseFixture(t *testing.T) intakeUseCaseFixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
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
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth)
	service.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
	service.ConfigureNotifications(nil, "https://app.example/")
	if _, err := service.engagement.CreateStage(ctx, owner, boot.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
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
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	return intakeUseCaseFixture{
		service: service, auth: auth, principal: owner,
		workspace: boot.WorkspaceID, registry: registry, kernel: kernel,
	}
}

func (f intakeUseCaseFixture) execute(t *testing.T, actor identity.Principal, workspace identity.WorkspaceID, id string, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return f.kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: raw, RequestID: "req-intake",
	})
}

func (f intakeUseCaseFixture) executePublic(t *testing.T, id string, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return f.kernel.Execute(context.Background(), usecases.Request{
		UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalPrivateUIService,
		Input: raw, RequestID: "req-public-intake",
	})
}

func (f intakeUseCaseFixture) executePublicSubmit(t *testing.T, surface usecases.Surface, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx := usecases.WithVerifiedToken(context.Background(), usecases.VerifiedToken{
		Kind: PublicIntakeTokenKind, Subject: f.workspace.String(),
	})
	return f.kernel.Execute(ctx, usecases.Request{
		UseCase: "public_intake_submit_v1", Surface: surface, PrincipalKind: usecases.PrincipalCapabilityToken,
		Input: raw, RequestID: "req-public-intake",
	})
}

func TestIntakeUseCasesCoverSettingsAuthoritiesAndPublicFlow(t *testing.T) {
	ctx := context.Background()
	f := newIntakeUseCaseFixture(t)
	if len(f.registry.All()) != 12 {
		t.Fatalf("registered use cases = %d, want 12", len(f.registry.All()))
	}
	if descriptor, ok := f.registry.Get("public_intake_check_v1"); !ok || descriptor.Scope != usecases.ScopePlatform || descriptor.Risk != usecases.RiskRead {
		t.Fatalf("public check descriptor = %#v", descriptor)
	}
	discoverDescriptor, ok := f.registry.Get("public_intake_discover_v1")
	if !ok || discoverDescriptor.Scope != usecases.ScopeToken || discoverDescriptor.TokenKind != PublicIntakeTokenKind || discoverDescriptor.Risk != usecases.RiskRead {
		t.Fatalf("public discovery descriptor = %#v", discoverDescriptor)
	}
	submitDescriptor, ok := f.registry.Get("public_intake_submit_v1")
	if !ok || submitDescriptor.Scope != usecases.ScopeToken || submitDescriptor.TokenKind != PublicIntakeTokenKind ||
		submitDescriptor.Propose() == nil || len(submitDescriptor.PrincipalKinds) != 1 ||
		submitDescriptor.PrincipalKinds[0] != usecases.PrincipalCapabilityToken {
		t.Fatalf("public submit descriptor = %#v", submitDescriptor)
	}
	if descriptors, _ := f.registry.Get("workspace_intake_link_create_v1"); descriptors.Propose() == nil {
		t.Fatal("intake link create has no proposal")
	}
	for _, id := range []string{"intake_email_authority_get_v1", "intake_email_authority_save_v1", "intake_email_authority_clear_v1", "intake_email_authority_retry_v1"} {
		if descriptor, _ := f.registry.Get(id); descriptor == nil || !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must be assistant-visible", id)
		}
	}
	for _, id := range []string{"workspace_intake_get_v1", "workspace_intake_link_create_v1", "workspace_intake_link_rotate_v1", "workspace_intake_consent_save_v1"} {
		if descriptor, _ := f.registry.Get(id); descriptor == nil || descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s can return the public link token and must stay user-only", id)
		}
	}

	initial, err := f.execute(t, f.principal, f.workspace, "workspace_intake_get_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	var settings intakeSettingsView
	raw, _ := json.Marshal(initial.Data)
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Active || !settings.HasOpenStage || !settings.StageAvailabilityKnown || settings.LinkState != intakeLinkNone || settings.WorkspaceID != int64(f.workspace) {
		t.Fatalf("initial intake settings = %+v", settings)
	}

	created, err := f.execute(t, f.principal, f.workspace, "workspace_intake_link_create_v1", map[string]any{"consentText": "Please agree."})
	if err != nil {
		t.Fatal(err)
	}
	if created.Reference == nil || created.Reference.Type != "intake_link" {
		t.Fatalf("create reference = %#v", created.Reference)
	}
	raw, _ = json.Marshal(created.Data)
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if !settings.Active || settings.ConsentText != "Please agree." || settings.LinkState != intakeLinkAvailable || !strings.HasPrefix(settings.PublicLink, "https://app.example/intake#") {
		t.Fatalf("created intake settings = %+v", settings)
	}
	token, err := f.service.GetToken(ctx, f.principal, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(settings.PublicLink, token) {
		t.Fatalf("public link %q does not contain token", settings.PublicLink)
	}

	if _, err := f.execute(t, f.principal, f.workspace, "workspace_intake_link_rotate_v1", map[string]any{"consentText": "Updated", "confirmed": false}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("unconfirmed rotate error = %v", err)
	}
	if _, err := f.execute(t, f.principal, f.workspace, "workspace_intake_consent_save_v1", map[string]any{"consentText": "Updated consent."}); err != nil {
		t.Fatal(err)
	}
	rotated, err := f.execute(t, f.principal, f.workspace, "workspace_intake_link_rotate_v1", map[string]any{"consentText": "Rotated consent.", "confirmed": true})
	if err != nil {
		t.Fatal(err)
	}
	_ = rotated
	newToken, err := f.service.GetToken(ctx, f.principal, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	if newToken == token {
		t.Fatal("rotated token did not change")
	}

	// Token-scoped public check follows the rotated link without workspace auth.
	check, err := f.executePublic(t, "public_intake_check_v1", map[string]any{"token": newToken})
	if err != nil {
		t.Fatal(err)
	}
	var status publicIntakeStatusView
	raw, _ = json.Marshal(check.Data)
	if err := json.Unmarshal(raw, &status); err != nil {
		t.Fatal(err)
	}
	if !status.Available || status.ConsentText != "Rotated consent." || status.ConsentVersion != ConsentVersion("Rotated consent.") {
		t.Fatalf("public check = %+v", status)
	}
	discoveryInput, _ := json.Marshal(map[string]any{"token": newToken})
	discovery, err := f.kernel.Execute(usecases.WithVerifiedToken(ctx, usecases.VerifiedToken{Kind: PublicIntakeTokenKind, Subject: f.workspace.String()}), usecases.Request{
		UseCase: "public_intake_discover_v1", Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalCapabilityToken,
		Input: discoveryInput, RequestID: "req-public-intake",
	})
	if err != nil {
		t.Fatal(err)
	}
	var discovered publicIntakeDiscoveryView
	raw, _ = json.Marshal(discovery.Data)
	if err := json.Unmarshal(raw, &discovered); err != nil || discovered.ConsentText != "Rotated consent." || discovered.ConsentVersion != ConsentVersion("Rotated consent.") {
		t.Fatalf("public discovery = %+v err=%v", discovered, err)
	}
	staleCheck, err := f.executePublic(t, "public_intake_check_v1", map[string]any{"token": token})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(staleCheck.Data)
	if err := json.Unmarshal(raw, &status); err != nil || status.Available {
		t.Fatalf("stale token check = %+v err=%v", status, err)
	}

	if _, err := f.executePublicSubmit(t, usecases.SurfaceAPI, map[string]any{
		"token": newToken, "name": "Lead", "phone": "555-0100", "consent": false,
	}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid public submit error = %v", err)
	}
	if _, err := f.executePublicSubmit(t, usecases.SurfaceAPI, map[string]any{
		"token": newToken, "name": "Lead", "phone": "555-0100", "email": "lead@example.com", "consent": true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.kernel.Execute(context.Background(), usecases.Request{
		UseCase: "public_intake_submit_v1", Surface: usecases.SurfaceAPI,
		PrincipalKind: usecases.PrincipalCapabilityToken,
		Input:         json.RawMessage(`{"token":"` + newToken + `","name":"Lead","phone":"555-0100","consent":true}`),
	}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("unverified public submit error = %v", err)
	}
	var count int
	if err := f.service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ?`, f.workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("clients after submit = %d err=%v", count, err)
	}
	honeypot, err := f.executePublicSubmit(t, usecases.SurfaceAPI, map[string]any{
		"token": newToken, "name": "Bot", "phone": "555-0199", "consent": true, "website": "https://spam.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	var submitted publicIntakeSubmittedView
	raw, _ = json.Marshal(honeypot.Data)
	if err := json.Unmarshal(raw, &submitted); err != nil || !submitted.Submitted {
		t.Fatalf("honeypot submit = %+v err=%v", submitted, err)
	}
	if err := f.service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ?`, f.workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("honeypot created client: %d err=%v", count, err)
	}
	if _, err := f.executePublicSubmit(t, usecases.SurfaceAPI, map[string]any{
		"token": "unknown-token", "name": "Lead", "phone": "555-0100", "consent": true,
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown token submit error = %v", err)
	}
	proposalCtx := usecases.WithVerifiedToken(ctx, usecases.VerifiedToken{Kind: PublicIntakeTokenKind, Subject: f.workspace.String()})
	submitProposal, err := f.kernel.Propose(proposalCtx, usecases.Request{
		UseCase: "public_intake_submit_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalCapabilityToken,
		Input:         json.RawMessage(`{"token":"` + newToken + `","name":"Lead","phone":"555-0100","consent":true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	proposalJSON, _ := json.Marshal(submitProposal)
	if strings.Contains(string(proposalJSON), newToken) {
		t.Fatalf("public submit proposal leaked token: %s", proposalJSON)
	}
	if !strings.Contains(string(proposalJSON), "PreconditionHash") || !strings.Contains(string(proposalJSON), "Arguments") {
		t.Fatalf("public submit proposal metadata = %s", proposalJSON)
	}

	// Disable invalidates the public link.
	if _, err := f.execute(t, f.principal, f.workspace, "workspace_intake_link_disable_v1", map[string]any{"confirmed": false}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("unconfirmed disable error = %v", err)
	}
	if _, err := f.execute(t, f.principal, f.workspace, "workspace_intake_link_disable_v1", map[string]any{"confirmed": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.executePublicSubmit(t, usecases.SurfaceAPI, map[string]any{
		"token": newToken, "name": "Lead", "phone": "555-0100", "consent": true,
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("disabled token submit error = %v", err)
	}

	// Intake email authority returns token ids/names without secrets.
	tokenA, err := f.auth.CreateAPIToken(ctx, f.principal, "intake delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	limited, err := f.auth.CreateAPIToken(ctx, f.principal, "limited", []identity.Permission{"bookings:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.execute(t, f.principal, f.workspace, "intake_email_authority_save_v1", map[string]any{"tokenId": limited.ID.String()}); err == nil {
		t.Fatal("limited token saved as intake email authority")
	}
	saved, err := f.execute(t, f.principal, f.workspace, "intake_email_authority_save_v1", map[string]any{"tokenId": tokenA.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	savedJSON, _ := json.Marshal(saved)
	if strings.Contains(string(savedJSON), tokenA.Secret) {
		t.Fatalf("intake email authority leaked token secret: %s", savedJSON)
	}
	var authority intakeEmailAuthorityView
	raw, _ = json.Marshal(saved.Data)
	if err := json.Unmarshal(raw, &authority); err != nil || authority.CurrentTokenID != tokenA.ID.String() {
		t.Fatalf("intake email authority = %+v err=%v", authority, err)
	}
	if len(authority.Tokens) != 2 {
		t.Fatalf("active token choices = %+v", authority.Tokens)
	}
	if _, err := f.execute(t, f.principal, f.workspace, "intake_email_authority_retry_v1", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	cleared, err := f.execute(t, f.principal, f.workspace, "intake_email_authority_clear_v1", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(cleared.Data)
	if err := json.Unmarshal(raw, &authority); err != nil || authority.CurrentTokenID != "" {
		t.Fatalf("cleared intake email authority = %+v err=%v", authority, err)
	}

	// A read-only token cannot manage intake settings.
	readOnly, err := f.auth.CreateAPIToken(ctx, f.principal, "read only", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	readOnlyPrincipal, err := f.auth.AuthenticateAPIToken(ctx, readOnly.Secret, "clients:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.execute(t, readOnlyPrincipal, f.workspace, "workspace_intake_get_v1", map[string]any{}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("read-only intake settings error = %v", err)
	}
}

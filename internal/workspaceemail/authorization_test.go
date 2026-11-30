package workspaceemail

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestEmailSettingsRespectIndependentScopes(t *testing.T) {
	ctx := context.Background()
	service, _, owner, _ := testService(t, nil)
	token, err := service.auth.CreateAPIToken(ctx, owner, "email reader", []identity.Permission{"workspace_email:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.auth.AuthenticateAPIToken(ctx, token.Secret, "workspace_email:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, actor, owner.WorkspaceID); err != nil {
		t.Fatalf("read with read scope = %v", err)
	}
	if err := service.Save(ctx, actor, owner.WorkspaceID, validInput("secret"), identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("save without update scope = %v", err)
	}
	if err := service.auth.RevokeAPIToken(ctx, owner, token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, actor, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("read after revocation = %v", err)
	}
}

func TestEmailUpdateWithoutReadRequiresNewSecrets(t *testing.T) {
	ctx := context.Background()
	service, _, owner, _ := testService(t, nil)
	token, err := service.auth.CreateAPIToken(ctx, owner, "email writer", []identity.Permission{"workspace_email:update"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := service.auth.AuthenticateAPIToken(ctx, token.Secret, "workspace_email:update", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Save(ctx, actor, owner.WorkspaceID, validInput(""), identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing secret before configuration = %v", err)
	}
	if err := service.Save(ctx, actor, owner.WorkspaceID, validInput("new-secret"), identity.AuditContext{}); err != nil {
		t.Fatalf("write without read = %v", err)
	}
	if err := service.Save(ctx, actor, owner.WorkspaceID, validInput(""), identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing secret after configuration = %v", err)
	}
	if _, err := service.Get(ctx, actor, owner.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("write scope disclosed settings = %v", err)
	}
}

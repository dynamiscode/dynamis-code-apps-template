package identity

import (
	"context"
	"errors"
	"testing"
)

func TestSCIMPrincipalStopsWorkingAfterCredentialRevocation(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, SCIMManage)
	token, err := service.CreateSCIMToken(ctx, owner, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.AuthenticateSCIMToken(ctx, token.Secret, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeSCIMToken(ctx, owner, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ListSCIMUsers(ctx, principal, "", "", 1, 10); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked SCIM principal listed users: %v", err)
	}
}

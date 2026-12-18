package workspaceemail

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

func TestSecuritySenderRequiresWorkspaceResend(t *testing.T) {
	ctx := context.Background()
	fallback := &recordingSender{}
	service, _, owner, _ := testService(t, fallback)
	if _, err := service.SecuritySenderFor(ctx, owner.WorkspaceID); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("missing workspace provider: %v", err)
	}
	if err := service.Save(ctx, owner, owner.WorkspaceID, validInput("smtp-pass"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SecuritySenderFor(ctx, owner.WorkspaceID); !errors.Is(err, appmail.ErrNotConfigured) {
		t.Fatalf("SMTP provider: %v", err)
	}
	fake := &fakeResend{}
	server := httptest.NewServer(fake.handler("re_good"))
	defer server.Close()
	service.resendBase = server.URL
	if err := service.Save(ctx, owner, owner.WorkspaceID, resendInput("re_good"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	sender, err := service.SecuritySenderFor(ctx, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(ctx, "customer@example.com", "Verify", "Code"); err != nil {
		t.Fatal(err)
	}
	if fake.sent != 1 || len(fallback.sent) != 0 {
		t.Fatal("delivery did not use the workspace Resend provider exclusively")
	}
}

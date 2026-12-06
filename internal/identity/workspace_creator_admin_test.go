package identity

import (
	"context"
	"errors"
	"testing"
)

func TestCreatorAllowanceAdministration(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	admin := Principal{UserID: owner.UserID, AuthMethod: "session"}
	var other UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('other@example.com', '2026-01-01') RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	limit := int64(1)
	if err := s.SetWorkspaceCreatorAllowance(ctx, Principal{UserID: other, AuthMethod: "session"}, owner.UserID, &limit, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin changed allowance: %v", err)
	}
	if _, err := s.ListWorkspaceCreatorAccounts(ctx, other); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin listed accounts: %v", err)
	}
	if err := s.SetWorkspaceCreatorAllowance(ctx, admin, owner.UserID, &limit, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	accounts, err := s.ListWorkspaceCreatorAccounts(ctx, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, account := range accounts {
		if account.UserID == owner.UserID {
			found = account.Count == 1 && account.Limit != nil && *account.Limit == 1
		}
	}
	if !found {
		t.Fatal("administrator did not see correct count and allowance")
	}
	if _, err := s.CreateWorkspace(ctx, admin, WorkspaceCreateInput{Name: "Blocked"}, AuditContext{}); !errors.Is(err, ErrWorkspaceCreatorAllowance) {
		t.Fatalf("personal allowance not enforced: %v", err)
	}
	if err := s.SetWorkspaceCreatorAllowance(ctx, admin, owner.UserID, nil, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateWorkspace(ctx, admin, WorkspaceCreateInput{Name: "Allowed"}, AuditContext{}); err != nil {
		t.Fatalf("unlimited: %v", err)
	}
}

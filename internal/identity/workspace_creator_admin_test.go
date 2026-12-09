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

func TestCreatorAllowanceReviewedStateIsCheckedInTransaction(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	admin := Principal{UserID: owner.UserID, AuthMethod: "session"}
	accounts, err := s.ListWorkspaceCreatorAccounts(ctx, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	var reviewed WorkspaceCreatorReview
	for _, account := range accounts {
		if account.UserID == owner.UserID {
			reviewed.Count = account.Count
		}
	}
	limit := int64(0)
	workspace := insertWorkspace(t, s, db, "Unattributed")
	var stale *StaleWorkspaceCreatorReviewError
	err = s.SetWorkspaceCreatorAllowance(ctx, admin, owner.UserID, &limit, AuditContext{}, reviewed)
	if !errors.As(err, &stale) || !stale.Current.Incomplete || stale.Current.Count != reviewed.Count {
		t.Fatalf("changed completeness accepted: %v", err)
	}
	reviewed = stale.Current
	if _, err := db.Exec(`INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?)`, workspace, owner.UserID); err != nil {
		t.Fatal(err)
	}
	err = s.SetWorkspaceCreatorAllowance(ctx, admin, owner.UserID, &limit, AuditContext{}, reviewed)
	if !errors.As(err, &stale) || stale.Current.Incomplete || stale.Current.Count != reviewed.Count+1 {
		t.Fatalf("changed count accepted: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale review changed allowance: count=%d err=%v", count, err)
	}
	if err := s.SetWorkspaceCreatorAllowance(ctx, admin, owner.UserID, &limit, AuditContext{}, stale.Current); err != nil {
		t.Fatalf("current review rejected: %v", err)
	}
}

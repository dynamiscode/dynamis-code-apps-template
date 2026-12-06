package identity

import (
	"context"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresManagedMembershipConcurrentAdmissions(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	a, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, a, owner.UserID, owner.WorkspaceID, MembersCreate)
	if _, err := a.exec(ctx, db, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 2)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	users := []UserID{postgresInsertUser(t, a, "first@example.com"), postgresInsertUser(t, a, "second@example.com")}
	results := make([]error, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, service := range []*Service{a, b} {
		wg.Add(1)
		go func(i int, service *Service) {
			defer wg.Done()
			<-start
			results[i] = service.AddMember(ctx, actor, users[i], Admin, AuditContext{})
		}(i, service)
	}
	close(start)
	wg.Wait()
	successes := 0
	for i, result := range results {
		if result == nil {
			successes++
			continue
		}
		if !errors.Is(result, ErrManagedMembershipCapacity) && !errors.Is(result, ErrManagedWorkspaceAdmissionRetry) {
			t.Fatalf("losing admission must report membership capacity or retry guidance: %v", result)
		}
		if retry := a.AddMember(ctx, actor, users[i], Admin, AuditContext{}); !errors.Is(retry, ErrManagedMembershipCapacity) {
			t.Fatalf("loser retry = %v (initial %v)", retry, result)
		}
	}
	if successes != 1 {
		t.Fatalf("successful memberships = %d: %v", successes, results)
	}
}

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestAssignmentEditorsSQLite(t *testing.T) {
	s, _ := newTestService(t)
	checkAssignmentEditors(t, s)
}

func TestAssignmentEditorsPostgres(t *testing.T) {
	s, err := NewService(testdb.Postgres(t), config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	checkAssignmentEditors(t, s)
}

func checkAssignmentEditors(t *testing.T, s *Service) {
	ctx := context.Background()
	b := bootstrapOwner(t, s)
	owner := mustAuthorize(t, s, b.UserID, b.WorkspaceID, RolesAssign)
	start := s.now().UTC()
	s.now = func() time.Time { return start }
	person := func(email string, status Role) (UserID, MemberID) {
		t.Helper()
		var id UserID
		if err := s.queryRow(ctx, s.db, "INSERT INTO users(email, created_at) VALUES (?, ?) RETURNING id", email, timestamp(start)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, s.db, "INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,?,?)", b.WorkspaceID, id, status, timestamp(start)); err != nil {
			t.Fatal(err)
		}
		return id, memberIDFor(t, s, owner, id)
	}
	_, target := person("target@example.test", Member)
	secondID, manager := person("manager@example.test", Admin)
	second := mustAuthorize(t, s, secondID, b.WorkspaceID, RolesAssign)
	for _, name := range []string{"One", "Two"} {
		if _, err := s.exec(ctx, s.db, "INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]','[]')", b.WorkspaceID, name, name); err != nil {
			t.Fatal(err)
		}
	}
	first := MemberRoleChange{MemberID: target, RoleID: "One", Action: "add"}
	other := MemberRoleChange{MemberID: target, RoleID: "Two", Action: "add"}
	preview := func(actor Principal, c MemberRoleChange) string {
		t.Helper()
		p, err := s.PreviewMemberRoleChange(ctx, actor, c)
		if err != nil {
			t.Fatal(err)
		}
		return p.PreviewToken
	}
	apply := func(actor Principal, c MemberRoleChange, token string) error {
		return s.ApplyMemberRoleChange(ctx, actor, c, token, AuditContext{})
	}
	p := preview(owner, first)
	if err := apply(second, first, p); !errors.Is(err, ErrRoleConflict) {
		t.Fatalf("different actor %v", err)
	}
	start = start.Add(16 * time.Minute)
	if err := apply(owner, first, p); !errors.Is(err, ErrRoleConflict) {
		t.Fatalf("expiry %v", err)
	}
	stale := preview(second, first)
	if _, err := s.exec(ctx, s.db, "UPDATE workspace_members SET role = 'member' WHERE workspace_id=? AND id=?", b.WorkspaceID, manager); err != nil {
		t.Fatal(err)
	}
	if err := apply(second, first, stale); !errors.Is(err, ErrForbidden) {
		t.Fatalf("changed authority %v", err)
	}
	if _, err := s.exec(ctx, s.db, "UPDATE workspace_members SET role = 'admin' WHERE workspace_id=? AND id=?", b.WorkspaceID, manager); err != nil {
		t.Fatal(err)
	}
	p, q := preview(owner, first), preview(second, other)
	results := make(chan error, 2)
	begin := make(chan struct{})
	go func() { <-begin; results <- apply(owner, first, p) }()
	go func() { <-begin; results <- apply(second, other, q) }()
	close(begin)
	wins := 0
	for range 2 {
		err := <-results
		if err == nil {
			wins++
			continue
		}
		if !errors.Is(err, ErrRoleConflict) {
			var state interface{ SQLState() string }
			if errors.As(err, &state) {
				t.Errorf("expected role conflict, got SQLState %s", state.SQLState())
			} else {
				t.Errorf("expected role conflict, got %T", err)
			}
		}
	}
	ids, err := s.ListMemberWorkspaceRoles(ctx, owner, target)
	if err != nil || len(ids) != 1 || wins != 1 {
		t.Fatalf("expected one update, got %d and %d roles: %v", wins, len(ids), err)
	}
}

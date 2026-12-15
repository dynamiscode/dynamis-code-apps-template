package engagement

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestWorkspaceLabel(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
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
	svc := NewService(db, config.SQLite, auth)
	if err := svc.SetLabel(ctx, owner, boot.WorkspaceID, strings.Repeat("x", 101), identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("long label: %v", err)
	}
	if got, err := svc.Label(ctx, owner, boot.WorkspaceID); err != nil || got != "" {
		t.Fatalf("default: %q %v", got, err)
	}
	if err := svc.SetLabel(ctx, owner, boot.WorkspaceID, " Matter ", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Label(ctx, owner, boot.WorkspaceID); err != nil || got != "Matter" {
		t.Fatalf("label: %q %v", got, err)
	}
	other, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherOwner, err := auth.Authorize(ctx, boot.UserID, other, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Label(ctx, otherOwner, other); err != nil || got != "" {
		t.Fatalf("other: %q %v", got, err)
	}
	for _, role := range []identity.Role{identity.Admin, identity.Member, identity.Viewer} {
		var user identity.UserID
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, string(role)+"@example.com", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
			t.Fatal(err)
		}
		memberRole := identity.Member
		if role == identity.Admin {
			memberRole = identity.Admin
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, boot.WorkspaceID, user, memberRole, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
		actor := identity.Principal{UserID: user, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}
		label := "Denied"
		if role == identity.Admin {
			label = "Matter"
		}
		err = svc.SetLabel(ctx, actor, boot.WorkspaceID, label, identity.AuditContext{})
		if role == identity.Admin && err != nil {
			t.Fatalf("admin: %v", err)
		}
		if role != identity.Admin && !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s: %v", role, err)
		}
		if got, err := svc.Label(ctx, owner, boot.WorkspaceID); err != nil || got != "Matter" {
			t.Fatalf("%s changed label: %q %v", role, got, err)
		}
	}
	if err := svc.SetLabels(ctx, owner, boot.WorkspaceID, "Matter", "Matters", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Labels(ctx, owner, boot.WorkspaceID); err != nil || got.Singular != "Matter" || got.Plural != "Matters" {
		t.Fatalf("labels: %+v %v", got, err)
	}
	if err := svc.SetLabel(ctx, owner, boot.WorkspaceID, "Case", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Labels(ctx, owner, boot.WorkspaceID); err != nil || got.Singular != "Case" || got.Plural != "Matters" {
		t.Fatalf("singular update preserves plural: %+v %v", got, err)
	}
	if err := svc.SetLabels(ctx, owner, boot.WorkspaceID, "Deal", "", identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("one empty label: %v", err)
	}
	if err := svc.SetLabel(ctx, owner, boot.WorkspaceID, "", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Labels(ctx, owner, boot.WorkspaceID); err != nil || got.Singular != "" || got.Plural != "" {
		t.Fatalf("reset: %+v %v", got, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'engagement_label.updated'`, boot.WorkspaceID).Scan(&count); err != nil || count != 5 {
		t.Fatalf("audit: %d %v", count, err)
	}
}

package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestSeedMemberCreatesInvitedLocalMember(t *testing.T) {
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "playwright.db")
	db, err := database.Open(ctx, config.Database{
		Driver:       config.SQLite,
		SQLitePath:   databasePath,
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	ownerEmail := "playwright@example.com"
	bootstrap, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "playwright@example.com", Password: "playwright-password-123", WorkspaceName: "UI Baselines",
	}, identity.AuditContext{})
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	memberEmail := "playwright-member@example.com"
	memberPassword := "playwright-member-password-123"
	t.Setenv("PLAYWRIGHT_EMAIL", ownerEmail)
	t.Setenv("PLAYWRIGHT_MEMBER_EMAIL", memberEmail)
	t.Setenv("PLAYWRIGHT_MEMBER_PASSWORD", memberPassword)
	t.Setenv("PLAYWRIGHT_SQLITE_PATH", databasePath)
	if err := seedMember(); err != nil {
		t.Fatal(err)
	}

	db, err = database.Open(ctx, config.Database{
		Driver:       config.SQLite,
		SQLitePath:   databasePath,
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	auth, err = identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	memberID, err := auth.AuthenticateLocal(ctx, memberEmail, memberPassword)
	if err != nil {
		t.Fatal("seeded member cannot sign in")
	}
	var role identity.Role
	if err := db.QueryRowContext(ctx,
		"SELECT role FROM workspace_members WHERE user_id = ?",
		memberID,
	).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != identity.Member {
		t.Fatalf("seeded member role = %q, want %q", role, identity.Member)
	}
	owner, err := auth.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.RolesRead)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := auth.ListWorkspaceRoleCatalog(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	enabled := make(map[identity.Permission]bool, len(catalog))
	for _, entry := range catalog {
		enabled[entry.Permission] = true
	}
	for _, permission := range []identity.Permission{
		identity.WorkspaceRead, "clients:read", "clients:create", "clients:update",
		"clients:archive", "clients:restore", "client_fields:read",
		"engagements:read", "engagements:create", "engagements:update", "engagement_stages:read",
	} {
		_, err := auth.Authorize(ctx, memberID, bootstrap.WorkspaceID, permission)
		if enabled[permission] && err != nil {
			t.Errorf("enabled permission %q denied: %v", permission, err)
		} else if !enabled[permission] && !errors.Is(err, identity.ErrForbidden) {
			t.Errorf("disabled permission %q granted: %v", permission, err)
		}
	}
	if _, err := auth.Authorize(ctx, memberID, bootstrap.WorkspaceID, identity.RolesRead); !errors.Is(err, identity.ErrForbidden) {
		t.Errorf("ungranted roles permission: %v", err)
	}
}

package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type shellContextBody struct {
	Workspaces []struct {
		ID          int64    `json:"id"`
		ShortID     string   `json:"shortId"`
		Name        string   `json:"name"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
		Features    []string `json:"features"`
	} `json:"workspaces"`
	CurrentWorkspace *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"currentWorkspace"`
	CurrentWorkspaceID *int64 `json:"currentWorkspaceId"`
	CanCreateWorkspace bool   `json:"canCreateWorkspace"`
}

func insertShellWorkspace(t *testing.T, db *sql.DB, owner identity.UserID, name, membershipAt string) identity.WorkspaceID {
	t.Helper()
	var workspaceID identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, membershipAt).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, workspaceID, owner, membershipAt); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?)`, workspaceID, owner); err != nil {
		t.Fatal(err)
	}
	return workspaceID
}

func shellContext(t *testing.T, handler http.Handler, session identity.NewSession, target string) shellContextBody {
	t.Helper()
	response := selectionRequest(handler, http.MethodGet, target, session, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("shell-context %s status = %d: %s", target, response.Code, response.Body.String())
	}
	var body shellContextBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestShellContextPayloadMultipleWorkspacesRestrictedFeaturesAndDefault(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	beta := insertShellWorkspace(t, db, owner.UserID, "Beta", "2025-01-01T00:00:00.000000000Z")
	zeta := insertShellWorkspace(t, db, owner.UserID, "Zeta", "2020-01-01T00:00:00.000000000Z")
	child := insertShellWorkspace(t, db, owner.UserID, "Child", "2024-01-01T00:00:00.000000000Z")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, beta, owner.WorkspaceID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, beta, now); err != nil {
		t.Fatal(err)
	}
	installed, err := service.InstalledManagedFeatures(ctx)
	if err != nil || len(installed) < 2 {
		t.Fatalf("installed features = %v err=%v", installed, err)
	}
	restricted := installed[0]
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, ?)`, beta, restricted); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")

	body := shellContext(t, handler, session, "/shell-context")
	if len(body.Workspaces) != 4 {
		t.Fatalf("workspaces = %d, want 4", len(body.Workspaces))
	}
	names := []string{"Alpha", "Beta", "Child", "Zeta"}
	featuresByName := map[string][]string{}
	for i, workspace := range body.Workspaces {
		if workspace.Name != names[i] {
			t.Fatalf("workspace[%d] = %q, want %q", i, workspace.Name, names[i])
		}
		if workspace.ShortID != identity.WorkspaceID(workspace.ID).String() {
			t.Fatalf("workspace[%d] has a mismatched short ID", i)
		}
		featuresByName[workspace.Name] = workspace.Features
	}
	if got := featuresByName["Alpha"]; len(got) != len(installed) {
		t.Fatalf("Alpha features = %v, want %v", got, installed)
	}
	for _, name := range []string{"Beta", "Child"} {
		want := make([]string, 0, len(installed)-1)
		for _, feature := range installed {
			if feature != restricted {
				want = append(want, feature)
			}
		}
		got := featuresByName[name]
		if len(got) != len(want) {
			t.Fatalf("%s features = %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s features = %v, want %v", name, got, want)
			}
		}
	}
	if body.CurrentWorkspaceID == nil || *body.CurrentWorkspaceID != int64(zeta) {
		t.Fatalf("currentWorkspaceId = %v, want oldest membership %d", body.CurrentWorkspaceID, zeta)
	}
	if body.CurrentWorkspace == nil || body.CurrentWorkspace.Name != "Zeta" {
		t.Fatalf("currentWorkspace = %+v, want Zeta", body.CurrentWorkspace)
	}
	if !body.CanCreateWorkspace {
		t.Fatal("canCreateWorkspace = false, want true for attributed workspaces without allowance")
	}

	selected := shellContext(t, handler, session, "/shell-context?workspaceId="+strconv.FormatInt(int64(beta), 10))
	if selected.CurrentWorkspace == nil || selected.CurrentWorkspace.ID != int64(beta) {
		t.Fatalf("requested currentWorkspace = %+v, want Beta", selected.CurrentWorkspace)
	}
	if response := selectionRequest(handler, http.MethodGet, "/shell-context?workspaceId=999999", session, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("non-member workspace status = %d, want 403", response.Code)
	}
	if response := selectionRequest(handler, http.MethodGet, "/shell-context?workspaceId=not-a-number", session, "", ""); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}
}

func TestShellContextNoWorkspace(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	var userID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "lonely@example.com", "x", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")
	body := shellContext(t, handler, session, "/shell-context")
	if body.Workspaces == nil || len(body.Workspaces) != 0 {
		t.Fatalf("workspaces = %v, want empty array", body.Workspaces)
	}
	if body.CurrentWorkspace != nil || body.CurrentWorkspaceID != nil {
		t.Fatalf("current workspace = %+v / %v, want nil", body.CurrentWorkspace, body.CurrentWorkspaceID)
	}
	if !body.CanCreateWorkspace {
		t.Fatal("canCreateWorkspace = false, want true when no workspace blocks creation")
	}
}

func TestShellContextCanCreateWorkspaceAllowanceAndUnknownAttribution(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")
	if !shellContext(t, handler, session, "/shell-context").CanCreateWorkspace {
		t.Fatal("MFA-disabled creator denied without allowance")
	}
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, ?)`, owner.UserID, 1); err != nil {
		t.Fatal(err)
	}
	if shellContext(t, handler, session, "/shell-context").CanCreateWorkspace {
		t.Fatal("creator allowed at reached allowance")
	}
	if _, err := db.Exec(`UPDATE workspace_creation_allowances SET workspace_limit = 2 WHERE user_id = ?`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if !shellContext(t, handler, session, "/shell-context").CanCreateWorkspace {
		t.Fatal("creator denied below allowance")
	}
	var unknown identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Unattributed", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&unknown); err != nil {
		t.Fatal(err)
	}
	if shellContext(t, handler, session, "/shell-context").CanCreateWorkspace {
		t.Fatal("capped creator allowed with incomplete creator attribution")
	}
	if _, err := db.Exec(`DELETE FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if !shellContext(t, handler, session, "/shell-context").CanCreateWorkspace {
		t.Fatal("uncapped creator denied with incomplete creator attribution")
	}
}

func TestShellContextQueryCountIndependentOfInstalledFeatureCount(t *testing.T) {
	count := &atomic.Int64{}
	service, db := countingIdentity(t, count)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	beta := insertShellWorkspace(t, db, owner.UserID, "Beta", "2025-01-01T00:00:00.000000000Z")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, beta, owner.WorkspaceID, now); err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")

	count.Store(0)
	shellContext(t, handler, session, "/shell-context")
	allInstalled := count.Load()

	ids := []string{
		database.MigrationClientsID, database.MigrationCatalogID, database.MigrationTransactionsID,
		database.MigrationFinanceID, database.MigrationInventoryID, database.MigrationFilesID,
	}
	for _, id := range ids[1:] {
		if _, err := db.Exec(`DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	installed, err := service.InstalledManagedFeatures(ctx)
	if err != nil || len(installed) != 1 {
		t.Fatalf("installed after pruning = %v err=%v, want one", installed, err)
	}
	count.Store(0)
	shellContext(t, handler, session, "/shell-context")
	oneInstalled := count.Load()
	if allInstalled != oneInstalled {
		t.Fatalf("shell query count scales with installed features: 6=%d 1=%d", allInstalled, oneInstalled)
	}
	if allInstalled > 40 {
		t.Fatalf("shell query count = %d, want bounded <= 40", allInstalled)
	}
}

package listprefs

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listcolumns"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func defaultsFor(t *testing.T, listKey string) map[string]bool {
	t.Helper()
	spec, ok := listcolumns.Resolve(listKey)
	if !ok {
		t.Fatalf("list key %q is not in the registry", listKey)
	}
	return spec.Defaults()
}

func TestPreferencesMergeIndependentlyAndResetByUserWorkspaceAndList(t *testing.T) {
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
	actor, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth)
	filesDefaults := defaultsFor(t, ListFiles)
	token, err := auth.CreateAPIToken(ctx, actor, "files", []identity.Permission{"files:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	fileReader, err := auth.AuthenticateAPIToken(ctx, token.Secret, "files:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, fileReader, boot.WorkspaceID, ListFiles, "id", true, filesDefaults); err != nil {
		t.Fatalf("file preference set: %v", err)
	}
	if got, err := service.Get(ctx, fileReader, boot.WorkspaceID, ListFiles, filesDefaults); err != nil || !got["id"] {
		t.Fatalf("file preferences = %v, %v", got, err)
	}
	if _, err := service.Get(ctx, fileReader, boot.WorkspaceID, ListItems, defaultsFor(t, ListItems)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("other list access = %v", err)
	}
	transactionDefaults := defaultsFor(t, ListTransactions)
	transactionToken, err := auth.CreateAPIToken(ctx, actor, "transactions", []identity.Permission{"transactions:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	transactionReader, err := auth.AuthenticateAPIToken(ctx, transactionToken.Secret, "transactions:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, transactionReader, boot.WorkspaceID, ListTransactions, "note", false, transactionDefaults); err != nil {
		t.Fatalf("transaction preference set: %v", err)
	}
	if got, err := service.Get(ctx, transactionReader, boot.WorkspaceID, ListTransactions, transactionDefaults); err != nil || got["note"] {
		t.Fatalf("transaction preference = %v, %v", got, err)
	}
	if _, err := service.Get(ctx, transactionReader, boot.WorkspaceID, ListFiles, filesDefaults); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("transaction reader accessed file preferences: %v", err)
	}

	memberDefaults := defaultsFor(t, ListMembers)
	got, err := service.Get(ctx, actor, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || got["id"] || !got["role"] || !got["email"] {
		t.Fatalf("first visit = %v, %v; want declared defaults", got, err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListMembers, "id", true, memberDefaults); err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListMembers, "role", false, memberDefaults); err != nil {
		t.Fatal(err)
	}
	got, err = service.Get(ctx, actor, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || !got["id"] || got["role"] {
		t.Fatalf("independent changes = %v, %v; want id shown and role hidden", got, err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListMembers, "role", true, memberDefaults); err != nil {
		t.Fatal(err)
	}
	got, err = service.Get(ctx, actor, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || !got["role"] {
		t.Fatalf("default restored for one column = %v, %v", got, err)
	}
	if err := service.Reset(ctx, actor, boot.WorkspaceID, ListMembers); err != nil {
		t.Fatal(err)
	}
	got, err = service.Get(ctx, actor, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || got["id"] || !got["role"] {
		t.Fatalf("reset = %v, %v; want all defaults", got, err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListTransactions, "note", false, transactionDefaults); err != nil {
		t.Fatal(err)
	}
	got, err = service.Get(ctx, actor, boot.WorkspaceID, ListTransactions, transactionDefaults)
	if err != nil || got["note"] {
		t.Fatalf("transactions preference = %v, %v", got, err)
	}
}

func TestPreferencesEnforceFixedColumnsAndVisibleSelectableColumn(t *testing.T) {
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
	actor, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth)
	clientsDefaults := defaultsFor(t, ListClients)
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListClients, "displayName", false, clientsDefaults); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("hiding fixed identifier = %v, want invalid input", err)
	}
	if err := service.ApplyView(ctx, actor, boot.WorkspaceID, ListClients, map[string]bool{"displayName": false}, nil, clientsDefaults); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("hiding fixed identifier via view = %v, want invalid input", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO list_column_preferences (workspace_id, user_id, list_key, column_key, visible)
		VALUES (?, ?, ?, ?, FALSE)
	`, boot.WorkspaceID, actor.UserID, ListClients, "displayName"); err != nil {
		t.Fatal(err)
	}
	clientVisible, err := service.Get(ctx, actor, boot.WorkspaceID, ListClients, clientsDefaults)
	if err != nil || !clientVisible["displayName"] {
		t.Fatalf("stale fixed override = %v, %v; want fixed visible", clientVisible, err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListClients, "notes", true, clientsDefaults); err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListClients, "email", false, clientsDefaults); err != nil {
		t.Fatalf("hide email while other selectable columns visible: %v", err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListClients, "id", true, clientsDefaults); err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListClients, "id", false, clientsDefaults); err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListClients, "email", true, clientsDefaults); err != nil {
		t.Fatal(err)
	}
	// A fixed identifier keeps the table visible when the last selectable column is hidden.
	filesDefaults := defaultsFor(t, ListFiles)
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListFiles, "detected_mime", false, filesDefaults); err != nil {
		t.Fatalf("hiding last selectable column with fixed identifier = %v", err)
	}
	hiddenFiles, err := service.Get(ctx, actor, boot.WorkspaceID, ListFiles, filesDefaults)
	if err != nil || hiddenFiles["detected_mime"] || !hiddenFiles["original_name"] {
		t.Fatalf("fixed identifier and hidden selectable = %v, %v", hiddenFiles, err)
	}
	if err := service.Set(ctx, actor, boot.WorkspaceID, ListFiles, "detected_mime", true, filesDefaults); err != nil {
		t.Fatalf("restore last selectable column = %v", err)
	}
	// Stale overrides stored by an older version are ignored on read and reset removes them.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO list_column_preferences (workspace_id, user_id, list_key, column_key, visible)
		VALUES (?, ?, ?, ?, TRUE)
	`, boot.WorkspaceID, actor.UserID, ListFiles, "stale_column"); err != nil {
		t.Fatal(err)
	}
	got, err := service.Get(ctx, actor, boot.WorkspaceID, ListFiles, filesDefaults)
	if err != nil || !got["detected_mime"] {
		t.Fatalf("stale preference read = %v, %v", got, err)
	}
	if _, ok := got["stale_column"]; ok {
		t.Fatalf("stale preference leaked = %v", got)
	}
	if err := service.SetOrder(ctx, actor, boot.WorkspaceID, ListClients, []string{"email", "id"}, clientsDefaults); err != nil {
		t.Fatalf("set order: %v", err)
	}
	order, err := service.GetOrder(ctx, actor, boot.WorkspaceID, ListClients, clientsDefaults)
	if err != nil || len(order) != 2 || order[0] != "email" || order[1] != "id" {
		t.Fatalf("order = %v, %v", order, err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO list_column_orders (workspace_id, user_id, list_key, column_key, sort_position)
		VALUES (?, ?, ?, ?, ?)
	`, boot.WorkspaceID, actor.UserID, ListClients, "stale_column", 9); err != nil {
		t.Fatal(err)
	}
	order, err = service.GetOrder(ctx, actor, boot.WorkspaceID, ListClients, clientsDefaults)
	if err != nil || len(order) != 2 {
		t.Fatalf("order with stale key = %v, %v", order, err)
	}
}

func TestPreferencesCannotBeReadOrChangedOutsideAuthenticatedScope(t *testing.T) {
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
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES ('other@example.com', 'now')`); err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	if err := db.QueryRowContext(ctx, "SELECT id FROM users WHERE email = 'other@example.com'").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'member-reader', 1, 'Member reader', '[]', '[{"Permission":"resources:read"},{"Permission":"members:read"}]')`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, owner, userID, identity.Member, identity.AuditContext{}, "member-reader"); err != nil {
		t.Fatal(err)
	}
	member, err := auth.Authorize(ctx, userID, boot.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth)
	memberDefaults := defaultsFor(t, ListMembers)
	if err := service.Set(ctx, owner, boot.WorkspaceID, ListMembers, "id", true, memberDefaults); err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, owner, boot.WorkspaceID, ListMembers, "role", false, memberDefaults); err != nil {
		t.Fatal(err)
	}
	got, err := service.Get(ctx, member, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || got["id"] || !got["role"] {
		t.Fatalf("other member preferences = %v, %v; want their defaults", got, err)
	}
	if err := service.Set(ctx, member, boot.WorkspaceID, ListMembers, "id", true, memberDefaults); err != nil {
		t.Fatal(err)
	}
	got, err = service.Get(ctx, owner, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || !got["id"] || got["role"] {
		t.Fatalf("owner preferences changed by another member = %v, %v", got, err)
	}
	filesDefaults := defaultsFor(t, ListFiles)
	if err := service.Set(ctx, owner, boot.WorkspaceID, ListFiles, "id", true, filesDefaults); err != nil {
		t.Fatal(err)
	}
	otherWorkspaceID, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherWorkspaceActor, err := auth.Authorize(ctx, owner.UserID, otherWorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, otherWorkspaceActor, otherWorkspaceID, ListMembers, "id", true, memberDefaults); err != nil {
		t.Fatal(err)
	}
	if err := service.Reset(ctx, owner, boot.WorkspaceID, ListMembers); err != nil {
		t.Fatal(err)
	}
	got, err = service.Get(ctx, owner, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || got["id"] || !got["role"] {
		t.Fatalf("owner preferences after reset = %v, %v; want default", got, err)
	}
	got, err = service.Get(ctx, member, boot.WorkspaceID, ListMembers, memberDefaults)
	if err != nil || !got["id"] {
		t.Fatalf("other member preferences after reset = %v, %v; want id visible", got, err)
	}
	got, err = service.Get(ctx, owner, boot.WorkspaceID, ListFiles, filesDefaults)
	if err != nil || !got["id"] {
		t.Fatalf("other list preferences after reset = %v, %v; want id visible", got, err)
	}
	got, err = service.Get(ctx, otherWorkspaceActor, otherWorkspaceID, ListMembers, memberDefaults)
	if err != nil || !got["id"] {
		t.Fatalf("other workspace preferences after reset = %v, %v; want id visible", got, err)
	}
	if _, err := service.Get(ctx, owner, 0, ListMembers, memberDefaults); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("wrong workspace Get() error = %v, want forbidden", err)
	}
	if err := service.Set(ctx, owner, boot.WorkspaceID, ListMembers, "unknown", false, memberDefaults); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown column Set() error = %v, want invalid input", err)
	}
	if err := service.Reset(ctx, owner, boot.WorkspaceID, "unknown"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown list Reset() error = %v, want invalid input", err)
	}
	if err := service.Set(ctx, owner, boot.WorkspaceID, "finance.reports.missing", "amount", false, memberDefaults); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown report list Set() error = %v, want invalid input", err)
	}
}

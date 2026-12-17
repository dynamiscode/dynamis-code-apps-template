package assistantrefs_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type refFixture struct {
	ctx      context.Context
	db       *sql.DB
	auth     *identity.Service
	clients  *clients.Service
	resolver interface {
		Resolve(context.Context, identity.Principal, identity.WorkspaceID, []assistant.ReferenceInput) ([]assistant.ResolvedReference, error)
	}
	owner identity.BootstrapResult
	actor identity.Principal
	ws    identity.WorkspaceID
}

func newRefFixture(t *testing.T) refFixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "refs-owner@example.com", Password: "long-enough-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, auth, 10)
	core := assistantrefs.NewResolver()
	clientService.RegisterAssistantReferences(core)
	resolver := assistant.NewReferenceResolver(core)
	return refFixture{ctx: ctx, db: db, auth: auth, clients: clientService, resolver: resolver, owner: boot, actor: actor, ws: boot.WorkspaceID}
}

func (f refFixture) createClient(t *testing.T, actor identity.Principal, workspace identity.WorkspaceID, name string) clients.Client {
	t.Helper()
	client, err := f.clients.Create(f.ctx, actor, workspace, clients.Input{DisplayName: name}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestResolveRecordUsesCurrentAuthorizationAndIsolation(t *testing.T) {
	f := newRefFixture(t)
	client := f.createClient(t, f.actor, f.ws, "Acme Ltd")
	ref := assistant.ReferenceInput{Kind: assistant.ReferenceKindRecord, Type: assistant.ReferenceTypeClient, ID: client.ID.String()}

	resolved, err := f.resolver.Resolve(f.ctx, f.actor, f.ws, []assistant.ReferenceInput{ref})
	if err != nil || len(resolved) != 1 || !resolved[0].Available || resolved[0].Label != "Acme Ltd" || len(resolved[0].Context) == 0 {
		t.Fatalf("available record resolved = %+v, %v", resolved, err)
	}

	// Deleted records become safely unavailable and carry no label, query, or data.
	if err := f.clients.Delete(f.ctx, f.actor, f.ws, client.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	resolved, err = f.resolver.Resolve(f.ctx, f.actor, f.ws, []assistant.ReferenceInput{ref})
	if err != nil || len(resolved) != 1 || resolved[0].Available || resolved[0].Label != "" || resolved[0].Summary != "" || len(resolved[0].Context) != 0 {
		t.Fatalf("deleted record resolved = %+v, %v", resolved, err)
	}

	// A record from another workspace is never resolved in this workspace.
	otherWS, err := f.auth.CreateWorkspace(f.ctx, f.actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.auth.Authorize(f.ctx, f.owner.UserID, otherWS, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	otherClient := f.createClient(t, otherActor, otherWS, "Secret other workspace client")
	crossRef := assistant.ReferenceInput{Kind: assistant.ReferenceKindRecord, Type: assistant.ReferenceTypeClient, ID: otherClient.ID.String()}
	resolved, err = f.resolver.Resolve(f.ctx, f.actor, f.ws, []assistant.ReferenceInput{crossRef})
	if err != nil || len(resolved) != 1 || resolved[0].Available || resolved[0].Label != "" || len(resolved[0].Context) != 0 {
		t.Fatalf("cross-workspace record resolved = %+v, %v", resolved, err)
	}

	// An authorized-looking member without client read permission sees only unavailable.
	f.createCustomReaderMember(t, f.ws, "Restricted member", "restricted-reader", "[]", `[{"Permission":"workspace:read"}]`)
	var restrictedUser int64
	restrictedUser = f.userIDByEmail(t, "restricted-member@example.com")
	restricted, err := f.auth.Authorize(f.ctx, identity.UserID(restrictedUser), f.ws, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err = f.resolver.Resolve(f.ctx, restricted, f.ws, []assistant.ReferenceInput{ref})
	if err != nil || len(resolved) != 1 || resolved[0].Available || resolved[0].Label != "" {
		t.Fatalf("permissionless record resolved = %+v, %v", resolved, err)
	}

	// Revoked membership with a stale principal also resolves unavailable.
	f.createCustomReaderMember(t, f.ws, "Revoked member", "revoked-reader", "[]", `[{"Permission":"workspace:read"},{"Permission":"clients:read"}]`)
	var revokedMemberUser int64
	revokedMemberUser = f.userIDByEmail(t, "revoked-member@example.com")
	revokedActor, err := f.auth.Authorize(f.ctx, identity.UserID(revokedMemberUser), f.ws, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, f.ws, revokedMemberUser); err != nil {
		t.Fatal(err)
	}
	resolved, err = f.resolver.Resolve(f.ctx, revokedActor, f.ws, []assistant.ReferenceInput{ref})
	if err != nil || len(resolved) != 1 || resolved[0].Available || resolved[0].Label != "" {
		t.Fatalf("revoked record resolved = %+v, %v", resolved, err)
	}
}

func (f refFixture) userIDByEmail(t *testing.T, email string) int64 {
	t.Helper()
	var id int64
	if err := f.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f refFixture) createCustomReaderMember(t *testing.T, workspace identity.WorkspaceID, label, roleID, parents, grants string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	email := strings.ToLower(strings.ReplaceAll(label, " ", "-")) + "@example.com"
	if _, err := f.db.Exec(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?)`, email, "unused", now); err != nil {
		t.Fatal(err)
	}
	userID := f.userIDByEmail(t, email)
	var memberID int64
	if err := f.db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`,
		workspace, userID, identity.Member, now).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, ?, ?)`,
		workspace, roleID, label+" role", parents, grants); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`,
		workspace, memberID, roleID); err != nil {
		t.Fatal(err)
	}
}

func TestResolveListCapturesAllMatchingFiltersNotOnlyPage(t *testing.T) {
	f := newRefFixture(t)
	first := f.createClient(t, f.actor, f.ws, "Alpha One")
	second := f.createClient(t, f.actor, f.ws, "Alpha Two")
	f.createClient(t, f.actor, f.ws, "Beta Three")
	if _, err := f.clients.Archive(f.ctx, f.actor, f.ws, second.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	// The captured query asks for page 1 of size 1, but the reference resolves
	// the full matching set under the same list service semantics.
	ref := assistant.ReferenceInput{
		Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients,
		Query: "q=alpha&limit=1&page=1&archived=all&sort=displayName&order=asc",
	}
	resolved, err := f.resolver.Resolve(f.ctx, f.actor, f.ws, []assistant.ReferenceInput{ref})
	if err != nil || len(resolved) != 1 || !resolved[0].Available {
		t.Fatalf("list resolved = %+v, %v", resolved, err)
	}
	got := resolved[0]
	if got.Summary != "2 matching clients" || !strings.Contains(got.Label, "Clients") || !strings.Contains(got.Label, "alpha") || strings.Contains(got.Label, first.ID.String()) {
		t.Fatalf("list label/summary = %q / %q", got.Label, got.Summary)
	}
	if strings.Contains(got.Query, "page=") || strings.Contains(got.Query, "limit=") || !strings.Contains(got.Query, "q=alpha") {
		t.Fatalf("canonical list query = %q", got.Query)
	}
	var contextValue struct {
		Query  string           `json:"query"`
		Total  int              `json:"total"`
		Sample []map[string]any `json:"sample"`
	}
	if err := json.Unmarshal(got.Context, &contextValue); err != nil {
		t.Fatal(err)
	}
	// Both Alpha records match even though the captured page had one row.
	if contextValue.Total != 2 || len(contextValue.Sample) != 2 || contextValue.Query != got.Query {
		t.Fatalf("list context = %+v", contextValue)
	}

	// Filter semantics (custom validated filter syntax) narrow the resolved set.
	filtered := assistant.ReferenceInput{
		Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients,
		Query: "archived=all&filter=displayName:equals:Beta%20Three",
	}
	resolved, err = f.resolver.Resolve(f.ctx, f.actor, f.ws, []assistant.ReferenceInput{filtered})
	if err != nil || !resolved[0].Available || resolved[0].Summary != "1 matching client" {
		t.Fatalf("filtered list resolved = %+v, %v", resolved, err)
	}

	// Forged or unsupported filter semantics are rejected safely.
	invalid := assistant.ReferenceInput{
		Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients,
		Query: "filter=displayName:forged:Alpha",
	}
	resolved, err = f.resolver.Resolve(f.ctx, f.actor, f.ws, []assistant.ReferenceInput{invalid})
	if err != nil || resolved[0].Available || resolved[0].Label != "" || resolved[0].Query != "" || len(resolved[0].Context) != 0 {
		t.Fatalf("invalid list resolved = %+v, %v", resolved, err)
	}
}

func TestResolveMultipleReferencesKeepOrderAndSafeUnavailable(t *testing.T) {
	f := newRefFixture(t)
	client := f.createClient(t, f.actor, f.ws, "Gamma")
	refs := []assistant.ReferenceInput{
		{Kind: assistant.ReferenceKindRecord, Type: assistant.ReferenceTypeClient, ID: client.ID.String()},
		{Kind: assistant.ReferenceKindRecord, Type: assistant.ReferenceTypeClient, ID: "not-a-client-id"},
		{Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients, Query: "q=gamma"},
		{Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients, Query: "unknownKey=1"},
	}
	resolved, err := f.resolver.Resolve(f.ctx, f.actor, f.ws, refs)
	if err != nil || len(resolved) != 4 {
		t.Fatalf("resolved = %+v, %v", resolved, err)
	}
	if !resolved[0].Available || resolved[0].Label != "Gamma" {
		t.Fatalf("first = %+v", resolved[0])
	}
	if resolved[1].Available || resolved[1].Label != "" || len(resolved[1].Context) != 0 {
		t.Fatalf("second = %+v", resolved[1])
	}
	if !resolved[2].Available || resolved[2].Summary != "1 matching client" {
		t.Fatalf("third = %+v", resolved[2])
	}
	if resolved[3].Available || resolved[3].Label != "" || resolved[3].Query != "" || len(resolved[3].Context) != 0 {
		t.Fatalf("fourth = %+v", resolved[3])
	}
}

func TestResolveListUnavailableAfterReadAuthorityRemoved(t *testing.T) {
	f := newRefFixture(t)
	f.createClient(t, f.actor, f.ws, "Visible")
	f.createCustomReaderMember(t, f.ws, "List reader", "list-reader", "[]", `[{"Permission":"workspace:read"}]`)
	userID := f.userIDByEmail(t, "list-reader@example.com")
	principal, err := f.auth.Authorize(f.ctx, identity.UserID(userID), f.ws, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	ref := assistant.ReferenceInput{Kind: assistant.ReferenceKindList, Type: assistant.ReferenceTypeClients, Query: "q=Visible"}
	resolved, err := f.resolver.Resolve(f.ctx, principal, f.ws, []assistant.ReferenceInput{ref})
	if err != nil || len(resolved) != 1 || resolved[0].Available || resolved[0].Label != "" || resolved[0].Query != "" || len(resolved[0].Context) != 0 {
		t.Fatalf("inaccessible list resolved = %+v, %v", resolved, err)
	}
}

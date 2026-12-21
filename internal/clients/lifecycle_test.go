package clients

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func createLifecycleClient(t *testing.T, f fixture, actor identity.Principal, name string) Client {
	t.Helper()
	client, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: name}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("Create(%s) error = %v", name, err)
	}
	return client
}

// clientActions returns the change-feed actions for one client, oldest first.
func clientActions(t *testing.T, f fixture, clientID ClientID) []string {
	t.Helper()
	page, err := f.service.Changes(f.ctx, f.viewer, f.workspaceID, changeOrigin, 100)
	if err != nil {
		t.Fatalf("Changes() error = %v", err)
	}
	var actions []string
	for _, change := range page.Changes {
		if change.ClientID == clientID {
			actions = append(actions, change.Action)
		}
	}
	return actions
}

func countAudit(t *testing.T, f fixture, eventType string, clientID ClientID) int {
	t.Helper()
	var count int
	if err := f.db.QueryRowContext(f.ctx,
		database.Rebind(f.service.driver,
			`SELECT COUNT(*) FROM audit_events WHERE event_type = ? AND target_key = ?`),
		eventType, int64(clientID),
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestArchiveSetsAndUnarchiveClearsArchivedAt(t *testing.T) {
	f := newFixture(t)
	created := createLifecycleClient(t, f, f.member, "Ada")

	if _, err := f.service.Archive(f.ctx, f.viewer, f.workspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer archive error = %v, want ErrForbidden", err)
	}
	archived, err := f.service.Archive(f.ctx, f.member, f.workspaceID, created.ID, identity.AuditContext{})
	if err != nil || archived.ArchivedAt == nil || archived.Version != created.Version+1 {
		t.Fatalf("Archive() = %+v, %v; want ArchivedAt set and version %d", archived, err, created.Version+1)
	}
	if got, err := f.service.Get(f.ctx, f.viewer, f.workspaceID, created.ID); err != nil || got.ArchivedAt == nil {
		t.Fatalf("Get() of an archived client = %+v, %v; want it still readable with ArchivedAt", got, err)
	}
	again, err := f.service.Archive(f.ctx, f.member, f.workspaceID, created.ID, identity.AuditContext{})
	if err != nil || again.Version != archived.Version {
		t.Fatalf("repeat Archive() = %+v, %v; want no change", again, err)
	}

	if _, err := f.service.Unarchive(f.ctx, f.viewer, f.workspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer unarchive error = %v, want ErrForbidden", err)
	}
	restored, err := f.service.Unarchive(f.ctx, f.member, f.workspaceID, created.ID, identity.AuditContext{})
	if err != nil || restored.ArchivedAt != nil || restored.Version != archived.Version+1 {
		t.Fatalf("Unarchive() = %+v, %v; want ArchivedAt cleared and version %d", restored, err, archived.Version+1)
	}
	if again, err := f.service.Unarchive(f.ctx, f.member, f.workspaceID, created.ID, identity.AuditContext{}); err != nil || again.Version != restored.Version {
		t.Fatalf("repeat Unarchive() = %+v, %v; want no change", again, err)
	}

	if got := countAudit(t, f, "client.archived", created.ID); got != 1 {
		t.Fatalf("client.archived audit events = %d, want 1", got)
	}
	if got := countAudit(t, f, "client.unarchived", created.ID); got != 1 {
		t.Fatalf("client.unarchived audit events = %d, want 1", got)
	}
	want := []string{"created", "archived", "unarchived"}
	if got := clientActions(t, f, created.ID); !slices.Equal(got, want) {
		t.Fatalf("change feed actions = %v, want %v", got, want)
	}
}

func TestArchivedFilterSelectsTheListStates(t *testing.T) {
	f := newFixture(t)
	ada := createLifecycleClient(t, f, f.member, "Ada")
	createLifecycleClient(t, f, f.member, "Bea")
	if _, err := f.service.Archive(f.ctx, f.member, f.workspaceID, ada.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	names := func(archived string) []string {
		t.Helper()
		page, err := f.service.List(f.ctx, f.viewer, f.workspaceID, ListInput{Limit: 10, Archived: archived})
		if err != nil {
			t.Fatalf("List(%q) error = %v", archived, err)
		}
		var got []string
		for _, client := range page.Clients {
			got = append(got, client.DisplayName)
		}
		return got
	}
	if got := names(""); !slices.Equal(got, []string{"Bea"}) {
		t.Fatalf("default list = %v, want active only", got)
	}
	if got := names(ArchivedActive); !slices.Equal(got, []string{"Bea"}) {
		t.Fatalf("active list = %v, want active only", got)
	}
	if got := names(ArchivedOnly); !slices.Equal(got, []string{"Ada"}) {
		t.Fatalf("archived list = %v, want archived only", got)
	}
	if got := names(ArchivedAll); !slices.Equal(got, []string{"Bea", "Ada"}) {
		t.Fatalf("all list = %v, want both, newest first", got)
	}
	if _, err := f.service.List(f.ctx, f.viewer, f.workspaceID, ListInput{Limit: 10, Archived: "bogus"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown archived value error = %v, want ErrInvalidInput", err)
	}

	page, err := f.service.List(f.ctx, f.viewer, f.workspaceID, ListInput{Page: 1, Limit: 1, Archived: ArchivedAll})
	if err != nil || len(page.Clients) != 1 || page.Total < 2 {
		t.Fatalf("first page = %+v, %v; want one row of a counted total", page, err)
	}
}

func TestDeleteIsOwnerAndAdminOnlyAndRemovesTheClientAndValues(t *testing.T) {
	f := newFixture(t)
	admin := addMember(t, f.ctx, f.db, f.auth, f.owner, f.workspaceID, "admin@example.com", identity.Admin)
	created := createLifecycleClient(t, f, f.member, "Ada")
	field, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Source", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SetValue(f.ctx, f.member, f.workspaceID, created.ID, created.Version, field.ID, "Referral", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	if err := f.service.Delete(f.ctx, f.member, f.workspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member delete error = %v, want ErrForbidden", err)
	}
	if err := f.service.Delete(f.ctx, f.viewer, f.workspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer delete error = %v, want ErrForbidden", err)
	}
	if err := f.service.Delete(f.ctx, f.owner, f.workspaceID, 0, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("zero key delete error = %v, want ErrNotFound", err)
	}
	if err := f.service.Delete(f.ctx, admin, f.workspaceID, created.ID, identity.AuditContext{}); err != nil {
		t.Fatalf("admin delete error = %v", err)
	}

	if _, err := f.service.Get(f.ctx, f.viewer, f.workspaceID, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() after delete error = %v, want ErrNotFound", err)
	}
	var rows int
	if err := f.db.QueryRowContext(f.ctx,
		database.Rebind(f.service.driver, `SELECT COUNT(*) FROM clients WHERE id = ?`), int64(created.ID),
	).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("client rows after delete = %d, %v; want 0", rows, err)
	}
	if err := f.service.Delete(f.ctx, admin, f.workspaceID, created.ID, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete error = %v, want ErrNotFound", err)
	}

	if got := countAudit(t, f, "client.deleted", created.ID); got != 1 {
		t.Fatalf("client.deleted audit events = %d, want 1", got)
	}
	var metadata string
	if err := f.db.QueryRowContext(f.ctx,
		database.Rebind(f.service.driver,
			`SELECT metadata FROM audit_events WHERE event_type = ? AND target_key = ?`),
		"client.deleted", int64(created.ID),
	).Scan(&metadata); err != nil || metadata != "{}" {
		t.Fatalf("client.deleted metadata = %q, %v; want no values", metadata, err)
	}
	want := []string{"created", "updated", "deleted"}
	if got := clientActions(t, f, created.ID); !slices.Equal(got, want) {
		t.Fatalf("change feed actions = %v, want %v", got, want)
	}
}

func insertFinancialLink(t *testing.T, f fixture, kind string, clientID ClientID) {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := f.db.ExecContext(f.ctx, database.Rebind(f.service.driver, query), args...); err != nil {
			t.Fatalf("insert %s link: %v", kind, err)
		}
	}
	switch kind {
	case "transaction":
		exec(`INSERT INTO transactions_payment_methods (workspace_id, name, display_name, enabled) VALUES (?, 'cash', 'Cash', TRUE) ON CONFLICT (workspace_id, name) DO NOTHING`, f.workspaceID)
		exec(`INSERT INTO transactions_entries (workspace_id, direction, amount_minor, currency, payment_method, occurred_on, client_id, note, created_by, created_at, description) VALUES (?, 'in', 100, 'USD', 'cash', '2026-01-01', ?, '', ?, '2026-01-01', 'linked entry')`, f.workspaceID, int64(clientID), int64(f.owner.UserID))
	case "receivable":
		exec(`INSERT INTO finance_receivables (workspace_id, client_id, amount_minor, currency, issue_on, due_on, created_by, created_at) VALUES (?, ?, 100, 'USD', '2026-01-01', '', ?, '2026-01-01')`, f.workspaceID, int64(clientID), int64(f.owner.UserID))
	case "debt":
		exec(`INSERT INTO finance_debts (workspace_id, client_id, counterparty, direction, principal_minor, currency, start_on, operation_key, reason, created_by, created_at) VALUES (?, ?, '', 'owe', 100, 'USD', '2026-01-01', ?, 'fixture', ?, '2026-01-01')`, f.workspaceID, int64(clientID), fmt.Sprintf("guard-%d", clientID), int64(f.owner.UserID))
	default:
		t.Fatalf("unknown financial link kind %q", kind)
	}
}

func clearFinancialLinks(t *testing.T, f fixture, clientID ClientID) {
	t.Helper()
	for _, query := range []string{
		`DELETE FROM transactions_entries WHERE workspace_id = ? AND client_id = ?`,
		`DELETE FROM finance_receivables WHERE workspace_id = ? AND client_id = ?`,
		`DELETE FROM finance_debts WHERE workspace_id = ? AND client_id = ?`,
	} {
		if _, err := f.db.ExecContext(f.ctx, database.Rebind(f.service.driver, query), f.workspaceID, int64(clientID)); err != nil {
			t.Fatalf("clear financial links: %v", err)
		}
	}
}

func testFinancialLinksBlockClientDeletion(t *testing.T, f fixture) {
	t.Helper()
	tables := map[string]string{
		"transaction": "transactions_entries",
		"receivable":  "finance_receivables",
		"debt":        "finance_debts",
	}
	for _, kind := range []string{"transaction", "receivable", "debt"} {
		client := createLifecycleClient(t, f, f.member, "Linked "+kind)
		insertFinancialLink(t, f, kind, client.ID)
		beforeDeletedAudits := countAudit(t, f, "client.deleted", client.ID)
		audit := identity.AuditContext{}
		if err := f.service.Delete(f.ctx, f.owner, f.workspaceID, client.ID, audit); !errors.Is(err, ErrHasFinancialRecords) {
			t.Fatalf("%s Delete error = %v, want ErrHasFinancialRecords", kind, err)
		}
		if err := f.service.BulkDelete(f.ctx, f.owner, f.workspaceID, []ClientID{client.ID}, audit); !errors.Is(err, ErrHasFinancialRecords) {
			t.Fatalf("%s BulkDelete error = %v, want ErrHasFinancialRecords", kind, err)
		}
		if err := f.service.DeleteAtVersion(f.ctx, f.owner, f.workspaceID, client.ID, client.Version, audit); !errors.Is(err, ErrHasFinancialRecords) {
			t.Fatalf("%s DeleteAtVersion error = %v, want ErrHasFinancialRecords", kind, err)
		}
		if _, err := f.service.Get(f.ctx, f.owner, f.workspaceID, client.ID); err != nil {
			t.Fatalf("%s linked client was removed: %v", kind, err)
		}
		if got := countAudit(t, f, "client.deleted", client.ID); got != beforeDeletedAudits {
			t.Fatalf("%s client.deleted audit events = %d, want %d", kind, got, beforeDeletedAudits)
		}
		var linked int
		if err := f.db.QueryRowContext(f.ctx,
			database.Rebind(f.service.driver, `SELECT COUNT(*) FROM `+tables[kind]+` WHERE workspace_id = ? AND client_id = ?`),
			f.workspaceID, int64(client.ID),
		).Scan(&linked); err != nil || linked != 1 {
			t.Fatalf("%s linked records = %d, %v; want 1 retained", kind, linked, err)
		}
		clearFinancialLinks(t, f, client.ID)
		if err := f.service.Delete(f.ctx, f.owner, f.workspaceID, client.ID, audit); err != nil {
			t.Fatalf("%s Delete after unlink error = %v", kind, err)
		}
		if _, err := f.service.Get(f.ctx, f.owner, f.workspaceID, client.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s Get after delete error = %v, want ErrNotFound", kind, err)
		}
	}
}

func TestFinancialLinksBlockClientDeletionSQLite(t *testing.T) {
	testFinancialLinksBlockClientDeletion(t, newFixture(t))
}

func TestBulkDeleteRollsBackWhenAnyClientHasFinancialLinks(t *testing.T) {
	f := newFixture(t)
	linked := createLifecycleClient(t, f, f.member, "Linked")
	unlinked := createLifecycleClient(t, f, f.member, "Unlinked")
	insertFinancialLink(t, f, "transaction", linked.ID)
	if err := f.service.BulkDelete(f.ctx, f.owner, f.workspaceID, []ClientID{unlinked.ID, linked.ID}, identity.AuditContext{}); !errors.Is(err, ErrHasFinancialRecords) {
		t.Fatalf("BulkDelete error = %v, want ErrHasFinancialRecords", err)
	}
	for _, id := range []ClientID{unlinked.ID, linked.ID} {
		if _, err := f.service.Get(f.ctx, f.owner, f.workspaceID, id); err != nil {
			t.Fatalf("client %d was partially deleted: %v", id, err)
		}
	}
}

//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func TestSSRClientContextJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	var ownerID, clientID, nextActionEngagement, noActionEngagement, closedEngagement int64
	must(t, db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&ownerID))
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Ada Lovelace', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, workspace, ownerID).Scan(&clientID))
	var openStage, wonStage int64
	must(t, db.QueryRow(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1) RETURNING id`, workspace).Scan(&openStage))
	must(t, db.QueryRow(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Won', 'won', 2) RETURNING id`, workspace).Scan(&wonStage))
	must(t, db.QueryRow(`INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Open work', '') RETURNING id`, workspace, clientID, openStage).Scan(&nextActionEngagement))
	must(t, db.QueryRow(`INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Open follow-up', '') RETURNING id`, workspace, clientID, openStage).Scan(&noActionEngagement))
	must(t, db.QueryRow(`INSERT INTO engagements (workspace_id, client_id, stage_id, name, notes) VALUES (?, ?, ?, 'Closed work', '') RETURNING id`, workspace, clientID, wonStage).Scan(&closedEngagement))
	if _, err := db.Exec(`INSERT INTO engagement_next_actions (workspace_id, engagement_id, action_text, due_date, owner_id, version) VALUES (?, ?, 'Call about renewal', '2030-01-02', ?, 1)`, workspace, nextActionEngagement, ownerID); err != nil {
		t.Fatal(err)
	}
	var resourceID, entryID int64
	must(t, db.QueryRow(`INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Consultation', 60) RETURNING id`, workspace).Scan(&entryID))
	must(t, db.QueryRow(`INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Room A') RETURNING id`, workspace).Scan(&resourceID))
	if _, err := db.Exec(`INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, '2030-01-02T10:00:00.000000000Z', '2030-01-02T11:00:00.000000000Z', 'booked', ?)`, workspace, resourceID, entryID, nextActionEngagement); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, '2020-01-02T10:00:00.000000000Z', '2020-01-02T11:00:00.000000000Z', 'done', ?)`, workspace, resourceID, entryID, nextActionEngagement); err != nil {
		t.Fatal(err)
	}
	must(t, db.Close())

	tab := fixture.newTab(t, 375, 812, "")
	disableJS(t, tab)
	navigate(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "owner sign-in failed")

	navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/clients?q=Ada", origin, workspace))
	eventually(t, tab, `document.body.innerText.includes('Ada Lovelace')`, "filtered client list unavailable")
	click(t, tab, `a.min-w-0:has-text("Ada Lovelace")`)
	eventually(t, tab, `location.pathname.includes('/clients/') && document.body.innerText.includes('Open work')`, "client context unavailable")
	text := eval[string](t, tab, `document.body.innerText`)
	for _, expected := range []string{"Open work", "Open follow-up", "Closed work", "Call about renewal", "No next action set", "2030-01-02", fixtureOwnerEmail, "Room A", "Consultation"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("client context missing %q in %s", expected, text)
		}
	}
	if strings.Index(text, "Open work") > strings.Index(text, "Closed work") || strings.Index(text, "Open follow-up") > strings.Index(text, "Closed work") {
		t.Fatalf("open engagements were not shown before closed engagements: %s", text)
	}
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("client context overflowed the narrow viewport")
	}
	click(t, tab, `a:has-text("Consultation")`)
	eventually(t, tab, `location.pathname.endsWith('/scheduling') && location.search.includes('booking=')`, "booking link did not open the schedule entry")
	eventually(t, tab, `document.body.innerText.includes('Room A') && !document.body.innerText.includes('This booking is no longer available')`, "schedule entry unavailable")
	click(t, tab, `a:has-text("Back to client bookings")`)
	eventually(t, tab, `location.pathname.includes('/clients/') && location.search.includes('bookings=all') && document.body.innerText.includes('Client bookings')`, "booking back link lost client context")
	click(t, tab, `a:has-text("Back to clients")`)
	eventually(t, tab, `location.pathname.endsWith('/clients') && location.search.includes('q=Ada')`, "return to client list lost filters")

	navigate(t, tab, fmt.Sprintf("%s/workspaces/%d/clients/%s", origin, workspace, id.EncodeKey(id.TypeClient, clientID)))
	eventually(t, tab, `document.body.innerText.includes('Open work')`, "direct client entry unavailable")
	click(t, tab, `a:has-text("Back to clients")`)
	eventually(t, tab, `location.pathname.endsWith('/clients') && !location.search.includes('q=Ada')`, "direct client entry returned stale list context")
}

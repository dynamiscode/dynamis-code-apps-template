//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"github.com/mxschmitt/playwright-go"
)

func TestSSRGroupCourtesyJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	now := time.Now().UTC()
	layout := "2006-01-02T15:04:05.000000000Z"
	var ownerID, resourceID, entryID, clientID, customerID, bookingA, bookingB int64
	must(t, db.QueryRow(`SELECT id FROM users WHERE email = ?`, fixtureOwnerEmail).Scan(&ownerID))
	must(t, db.QueryRow(`INSERT INTO scheduling_resources (workspace_id, name) VALUES (?, 'Room') RETURNING id`, workspace).Scan(&resourceID))
	_, err = db.Exec(`INSERT INTO scheduling_working_hours (resource_id, weekday, start_time, end_time) VALUES (?, 1, '09:00', '17:00')`, resourceID)
	must(t, err)
	must(t, db.QueryRow(`INSERT INTO catalog_entries (workspace_id, name, duration_minutes) VALUES (?, 'Synthetic session', 60) RETURNING id`, workspace).Scan(&entryID))
	daysUntilMonday := (8 - int(now.Weekday())) % 7
	if daysUntilMonday == 0 {
		daysUntilMonday = 7
	}
	startA := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, time.UTC).AddDate(0, 0, daysUntilMonday)
	startB := startA.Add(time.Hour)
	for _, start := range []time.Time{startA, startB} {
		var booking int64
		must(t, db.QueryRow(`INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status) VALUES (?, ?, ?, ?, ?, 'group') RETURNING id`, workspace, resourceID, entryID, start.Format(layout), start.Add(time.Hour).Format(layout)).Scan(&booking))
		_, err = db.Exec(`INSERT INTO scheduling_group_sessions (booking_id, workspace_id, capacity) VALUES (?, ?, 2)`, booking, workspace)
		must(t, err)
		if bookingA == 0 {
			bookingA = booking
		} else {
			bookingB = booking
		}
	}
	customerEmail := "courtesy-browser@example.com"
	must(t, db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, email, version, created_at, updated_at) VALUES (?, ?, 'Courtesy Client', ?, 1, ?, ?) RETURNING id`, workspace, ownerID, customerEmail, now.Format(layout), now.Format(layout)).Scan(&clientID))
	must(t, db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, ?, ? FROM users WHERE email = ? RETURNING id`, customerEmail, now.Format(layout), now.Format(layout), fixtureOwnerEmail).Scan(&customerID))
	_, err = db.Exec(`INSERT INTO customer_grants (token_hash, workspace_id, client_id, email, attested_by, evidence, created_at, expires_at, accepted_at, user_id) VALUES ('browser-seed-token-hash', ?, ?, ?, ?, 'Identity checked in person', ?, ?, ?, ?)`, workspace, clientID, customerEmail, ownerID, now.Format(layout), now.Add(24*time.Hour).Format(layout), now.Format(layout), customerID)
	must(t, err)
	must(t, db.Close())

	login := func(email string, width, height int64) playwright.Page {
		tab := fixture.newTab(t, width, height, "")
		disableJS(t, tab)
		must(t, tab.Route("**/*", func(route playwright.Route) {
			if strings.HasPrefix(route.Request().URL(), origin+"/") {
				_ = route.Continue()
				return
			}
			_ = route.Abort()
		}))
		navigate(t, tab, origin+"/login")
		fill(t, tab, "#email", email)
		fill(t, tab, "#password", fixturePassword)
		click(t, tab, `form:has(#email) button[type="submit"]`)
		eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
		return tab
	}
	owner := login(fixtureOwnerEmail, 390, 844)
	customer := login(customerEmail, 390, 844)
	clientPath := fmt.Sprintf("%s/workspaces/%d/clients/%s", origin, workspace, id.EncodeKey(id.TypeClient, clientID))
	bookingAKey := id.EncodeKey(id.TypeSchedulingBooking, bookingA)
	bookingBKey := id.EncodeKey(id.TypeSchedulingBooking, bookingB)
	sessionAURL := fmt.Sprintf("%s/workspaces/%d/scheduling?groupSession=%s", origin, workspace, bookingAKey)
	sessionBURL := fmt.Sprintf("%s/workspaces/%d/scheduling?groupSession=%s", origin, workspace, bookingBKey)
	bookingsURL := origin + "/my-bookings"

	navigate(t, owner, clientPath)
	waitVisible(t, owner, "#courtesy-heading")
	eventually(t, owner, `document.body.innerText.includes('Available')`, "staff eligibility available missing")
	navigate(t, customer, bookingsURL)
	eventually(t, customer, `document.body.innerText.includes('Synthetic session') && document.body.innerText.includes('Available')`, "customer eligible booking missing")
	click(t, customer, `#session-`+bookingAKey+` input[name="courtesy"]`)
	click(t, customer, `#session-`+bookingAKey+` button:has-text("Reserve a place")`)
	eventually(t, customer, `document.body.innerText.includes('Reserved') && document.body.innerText.includes('View source session')`, "customer reservation missing")
	if eval[bool](t, customer, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("customer bookings overflowed at 390px")
	}
	navigate(t, owner, clientPath)
	waitVisible(t, owner, "#courtesy-heading")
	eventually(t, owner, `document.body.innerText.includes('Reserved') && !!document.querySelector('a[href*="groupSession="]')`, "staff reserved state or source link missing")

	navigate(t, customer, bookingsURL)
	click(t, customer, `button:has-text("Cancel reservation")`)
	eventually(t, customer, `document.body.innerText.includes('Available')`, "cancellation did not release courtesy")
	click(t, customer, `#session-`+bookingAKey+` input[name="courtesy"]`)
	click(t, customer, `#session-`+bookingAKey+` button:has-text("Reserve a place")`)
	eventually(t, customer, `document.body.innerText.includes('Reserved')`, "second reservation missing")

	navigate(t, owner, sessionAURL)
	eventually(t, owner, `document.body.innerText.includes('Courtesy Client') && document.body.innerText.includes('Reserved')`, "roster reservation state missing")
	click(t, owner, `button[name="status"][value="absent"]`)
	eventually(t, owner, `document.body.innerText.includes('Attendance: Absent') && document.body.innerText.includes('Complimentary session: Released')`, "absence did not release courtesy")
	navigate(t, owner, clientPath)
	eventually(t, owner, `document.body.innerText.includes('Available')`, "staff available after absence missing")
	navigate(t, owner, sessionAURL)
	eventually(t, owner, `!!document.querySelector('textarea[name="reason"]')`, "correction form missing")
	fill(t, owner, `textarea[name="reason"]`, "Arrived late")
	click(t, owner, `button:has-text("Save correction")`)
	eventually(t, owner, `document.body.innerText.includes('Complimentary session: Used') && document.body.innerText.includes('Attendance: Attended') && document.body.innerText.includes('Arrived late')`, "correction did not consume courtesy or retain reason")
	navigate(t, owner, clientPath)
	eventually(t, owner, `document.body.innerText.includes('Used')`, "staff used state missing")

	navigate(t, owner, sessionAURL)
	eventually(t, owner, `document.body.innerText.includes('Attendance: Attended')`, "attended state missing")
	fill(t, owner, `textarea[name="reason"]`, "Corrected attendance")
	click(t, owner, `button:has-text("Save correction")`)
	eventually(t, owner, `document.body.innerText.includes('Complimentary session: Released') && document.body.innerText.includes('Attendance: Absent') && document.body.innerText.includes('Corrected attendance')`, "second correction did not release courtesy")

	navigate(t, customer, bookingsURL)
	eventually(t, customer, `document.body.innerText.includes('Available')`, "customer available after correction missing")
	click(t, customer, `#session-`+bookingBKey+` input[name="courtesy"]`)
	click(t, customer, `#session-`+bookingBKey+` button:has-text("Reserve a place")`)
	eventually(t, customer, `document.body.innerText.includes('Reserved')`, "second session reservation missing")
	navigate(t, owner, sessionBURL)
	eventually(t, owner, `document.body.innerText.includes('Courtesy Client') && !!document.querySelector('button[name="status"][value="attended"]')`, "session B roster missing")
	click(t, owner, `button[name="status"][value="attended"]`)
	eventually(t, owner, `document.body.innerText.includes('Attendance: Attended') && document.body.innerText.includes('Complimentary session: Used')`, "attendance did not consume courtesy")
	if eval[bool](t, owner, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("session detail overflowed at 390px")
	}
	navigate(t, customer, bookingsURL)
	eventually(t, customer, `document.body.innerText.includes('Used')`, "customer used state missing")
}

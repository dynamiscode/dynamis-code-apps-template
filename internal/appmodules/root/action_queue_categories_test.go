package root

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func TestMountedDueActionsCategoriesAuthorization(t *testing.T) {
	f := newMatrixAuthorizationFixture(t, identity.Owner, false)
	ctx := context.Background()
	db := f.app.DB
	var ownerID, readerID identity.UserID
	if err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'owner@example.com'`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'viewer@example.com'`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	owner, err := f.app.Identity.Authorize(ctx, ownerID, f.a.id, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"workspace:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"review_cases:read","Conditions":["assigned_to_current_member"]},{"Permission":"bookings:read"},{"Permission":"scheduling_resources:read"},{"Permission":"catalog_entries:read"}]`
	if _, err := db.ExecContext(ctx, `UPDATE workspace_roles SET grants = ?, version = version + 1 WHERE workspace_id = ? AND id IN (SELECT role_id FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?))`, grants, f.a.id, f.a.id, f.a.id, readerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE clients SET created_by_user_id = ? WHERE workspace_id = ? AND id = ?`, readerID, f.a.id, f.a.client); err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(db, config.SQLite, f.app.Identity, 50)
	hiddenClient, err := clientService.Create(ctx, owner, f.a.id, clients.Input{DisplayName: "Hidden queue client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	engagementService := engagement.NewService(db, config.SQLite, f.app.Identity)
	stage, err := engagementService.CreateStage(ctx, owner, f.a.id, engagement.StageInput{Name: "Queue", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	makeEngagement := func(client clients.ClientID) engagement.ID {
		t.Helper()
		item, err := engagementService.Create(ctx, owner, f.a.id, engagement.Input{Name: "Queue engagement", ClientID: client, StageID: stage.ID}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if err := engagementService.SetAssignee(ctx, owner, f.a.id, item.ID, readerID, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		return item.ID
	}
	visibleEngagement := makeEngagement(f.a.client)
	hiddenEngagement := makeEngagement(hiddenClient.ID)
	insertCase := func(client clients.ClientID, reason, key string) clients.ReviewCaseID {
		t.Helper()
		var id clients.ReviewCaseID
		err := db.QueryRowContext(ctx, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, ?, 'Call', ?, '2030-01-01T00:00:00Z') RETURNING id`, f.a.id, client, readerID, ownerID, reason, key).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	visibleCase := insertCase(f.a.client, "Visible review", "queue-visible")
	hiddenCase := insertCase(hiddenClient.ID, "Hidden review", "queue-hidden")
	hiddenAssignment := insertCase(f.a.client, "Other assignee review", "queue-other-assignee")
	if _, err := db.ExecContext(ctx, `UPDATE review_cases SET assignee_id = ? WHERE workspace_id = ? AND id = ?`, ownerID, f.a.id, hiddenAssignment); err != nil {
		t.Fatal(err)
	}
	hiddenEngagementAssignment := makeEngagement(f.a.client)
	if err := engagementService.SetAssignee(ctx, owner, f.a.id, hiddenEngagementAssignment, ownerID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	resource, err := scheduling.NewService(db, f.app.Identity).Create(ctx, owner, f.a.id, "Queue room", nil)
	if err != nil {
		t.Fatal(err)
	}
	duration := 30
	entry, err := catalog.NewService(db, f.app.Identity, nil).Create(ctx, owner, f.a.id, "Queue visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	zone := "UTC"
	for _, candidate := range []string{"UTC", "Etc/GMT+6", "Etc/GMT-6", "Etc/GMT+12"} {
		location, loadErr := time.LoadLocation(candidate)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		if hour := now.In(location).Hour(); hour >= 8 && hour < 16 {
			zone = candidate
			break
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone = ? WHERE id = ?`, zone, f.a.id); err != nil {
		t.Fatal(err)
	}
	insertBooking := func(link engagement.ID, minutes time.Duration) bookingcatalog.BookingID {
		t.Helper()
		start := now.Add(minutes * time.Minute).UTC()
		var id bookingcatalog.BookingID
		err := db.QueryRowContext(ctx, `INSERT INTO scheduling_bookings (workspace_id, resource_id, entry_id, starts_at, ends_at, status, engagement_id) VALUES (?, ?, ?, ?, ?, 'booked', ?) RETURNING id`, f.a.id, resource.ID, entry.ID, start.Format("2006-01-02T15:04:05.000000000Z"), start.Add(30*time.Minute).Format("2006-01-02T15:04:05.000000000Z"), link).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	visibleBooking := insertBooking(visibleEngagement, 5)
	hiddenBooking := insertBooking(hiddenEngagement, 10)
	insertBooking(hiddenEngagementAssignment, 15)
	type item struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Href  string `json:"href"`
	}
	type queue struct {
		ReviewCases []item `json:"reviewCases"`
		Bookings    []item `json:"bookings"`
	}
	get := func(actor matrixActor, workspace identity.WorkspaceID) queue {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/_internal/ui/v1/workspaces/%d/engagements/actions?filter=today&owner=unassigned&page=2", workspace), nil)
		request.Header.Set("Authorization", "Bearer matrix-service-secret")
		request.AddCookie(actor.cookies[0])
		response := httptest.NewRecorder()
		f.app.Handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("queue status = %d, body = %s", response.Code, response.Body.String())
		}
		var result queue
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	all := get(f.actors[identity.Owner], f.a.id)
	if len(all.ReviewCases) != 3 || len(all.Bookings) != 3 {
		t.Fatalf("owner queue = %+v", all)
	}
	restricted := get(f.actors[identity.Viewer], f.a.id)
	if len(restricted.ReviewCases) != 1 || restricted.ReviewCases[0].ID != visibleCase.String() || restricted.ReviewCases[0].Title != "Visible review · Acme" || restricted.ReviewCases[0].Href == "" {
		t.Fatalf("restricted cases = %+v; hidden id %s", restricted.ReviewCases, hiddenCase.String())
	}
	if len(restricted.Bookings) != 1 || restricted.Bookings[0].ID != visibleBooking.String() || restricted.Bookings[0].Title != "Queue visit" || restricted.Bookings[0].Href == "" {
		t.Fatalf("restricted bookings = %+v; hidden id %s", restricted.Bookings, hiddenBooking.String())
	}
	other := get(f.actors[identity.Owner], f.b.id)
	if len(other.ReviewCases) != 0 || len(other.Bookings) != 0 {
		t.Fatalf("cross-workspace categories = %+v", other)
	}
	revoked := `[{"Permission":"workspace:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"clients:read","Conditions":["created_by_current_member"]}]`
	if _, err := db.ExecContext(ctx, `UPDATE workspace_roles SET grants = ?, version = version + 1 WHERE workspace_id = ? AND id IN (SELECT role_id FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?))`, revoked, f.a.id, f.a.id, f.a.id, readerID); err != nil {
		t.Fatal(err)
	}
	denied := get(f.actors[identity.Viewer], f.a.id)
	if denied.ReviewCases != nil || denied.Bookings != nil {
		t.Fatalf("revoked categories = %+v", denied)
	}
}

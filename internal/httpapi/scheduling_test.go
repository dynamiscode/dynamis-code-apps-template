package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/httpapi/testsupport"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestCatalogOnlyBookingScheduleHasNoEngagementID(t *testing.T) {
	fixture := testsupport.NewCatalogOnly(t, "1048576", nil)
	base := "/api/v1/workspaces/" + fixture.Workspace.String()
	resourceResponse := serveAuthorized(fixture.Handler, http.MethodPost, base+"/scheduling/resources", `{"name":"Room"}`, fixture.Token, nil)
	var resource struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resourceResponse.Body.Bytes(), &resource); err != nil || resource.ID == "" {
		t.Fatalf("resource: %s %v", resourceResponse.Body, err)
	}
	path := base + "/scheduling/resources/" + resource.ID
	if response := serveAuthorized(fixture.Handler, http.MethodPut, path+"/working-hours", `{"hours":[{"weekday":1,"start":"09:00","end":"17:00"}]}`, fixture.Token, nil); response.Code != http.StatusNoContent {
		t.Fatalf("hours: %d %s", response.Code, response.Body)
	}
	entryResponse := serveAuthorized(fixture.Handler, http.MethodPost, base+"/catalog", `{"name":"Visit","durationMinutes":60,"prices":[{"mode":"manual","currency":"USD","variant":"Standard"}]}`, fixture.Token, nil)
	var entry struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(entryResponse.Body.Bytes(), &entry); err != nil || entry.ID == "" {
		t.Fatalf("entry: %s %v", entryResponse.Body, err)
	}
	bookingResponse := serveAuthorized(fixture.Handler, http.MethodPost, path+"/bookings", `{"entryId":"`+entry.ID+`","start":"2026-11-23T09:00:00Z"}`, fixture.Token, nil)
	if bookingResponse.Code != http.StatusCreated {
		t.Fatalf("booking: %d %s", bookingResponse.Code, bookingResponse.Body)
	}
	response := serveAuthorized(fixture.Handler, http.MethodGet, path+"/bookings", "", fixture.Token, nil)
	var schedule struct {
		Bookings []struct {
			EngagementID *string `json:"engagementId"`
		} `json:"bookings"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &schedule) != nil || len(schedule.Bookings) != 1 || schedule.Bookings[0].EngagementID != nil {
		t.Fatalf("catalog-only schedule = %d %s, want one booking with nil engagementId", response.Code, response.Body)
	}
}

func TestSchedulingResourcesREST(t *testing.T) {
	h, _, workspace, token := testHandler(t)
	path := "/api/v1/workspaces/" + workspace + "/scheduling/resources"
	created := serveAuthorized(h, http.MethodPost, path, `{"name":"Room"}`, token, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var resource struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &resource); err != nil || resource.ID == "" {
		t.Fatalf("resource: %s, %v", created.Body.String(), err)
	}
	hoursPath := path + "/" + resource.ID + "/working-hours"
	if response := serveAuthorized(h, http.MethodPut, hoursPath, `{"hours":[{"weekday":1,"start":"09:00","end":"17:00"}]}`, token, nil); response.Code != http.StatusNoContent {
		t.Fatalf("hours: %d %s", response.Code, response.Body.String())
	}
	stale := `{"hours":[],"expected":{"timeZone":"UTC","replaceHidden":false,"hours":[]}}`
	if response := serveAuthorized(h, http.MethodPut, hoursPath, stale, token, nil); response.Code != http.StatusConflict {
		t.Fatalf("stale hours: %d, want 409", response.Code)
	}
	if response := serveAuthorized(h, http.MethodPut, hoursPath, `{"hours":[{"weekday":1,"start":"17:00","end":"09:00"}]}`, token, nil); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid hours: %d %s", response.Code, response.Body.String())
	}
	updated := serveAuthorized(h, http.MethodPut, path+"/"+resource.ID, `{"name":"Office"}`, token, nil)
	if updated.Code != http.StatusNoContent {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	zone := serveAuthorized(h, http.MethodPut, "/api/v1/workspaces/"+workspace+"/scheduling/time-zone", `{"timeZone":"America/Bogota"}`, token, nil)
	if zone.Code != http.StatusNoContent {
		t.Fatalf("zone: %d %s", zone.Code, zone.Body.String())
	}
	list := serveAuthorized(h, http.MethodGet, path, "", token, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"name":"Office"`) || !strings.Contains(list.Body.String(), `"timeZone":"America/Bogota"`) || !strings.Contains(list.Body.String(), `"start":"09:00"`) {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
}

func TestSchedulingBookingsREST(t *testing.T) {
	h, db, workspace, token := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	wid := identity.ParseWorkspaceIDOrZero(workspace)
	var owner identity.UserID
	if err := db.QueryRowContext(ctx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, wid).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner, wid, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, actor, wid, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	es := engagement.NewService(db, config.SQLite, auth)
	stage, err := es.CreateStage(ctx, actor, wid, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	eng, err := es.Create(ctx, actor, wid, engagement.Input{Name: "Engagement", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + workspace
	created := serveAuthorized(h, http.MethodPost, base+"/scheduling/resources", `{"name":"Room"}`, token, nil)
	var resource struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &resource); err != nil || resource.ID == "" {
		t.Fatalf("resource: %s %v", created.Body, err)
	}
	path := base + "/scheduling/resources/" + resource.ID
	if response := serveAuthorized(h, http.MethodPut, path+"/working-hours", `{"hours":[{"weekday":1,"start":"09:00","end":"17:00"}]}`, token, nil); response.Code != http.StatusNoContent {
		t.Fatalf("hours: %d %s", response.Code, response.Body)
	}
	created = serveAuthorized(h, http.MethodPost, base+"/catalog", `{"name":"Visit","durationMinutes":60,"prices":[{"mode":"manual","currency":"USD","variant":"Standard"}]}`, token, nil)
	var entry struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &entry); err != nil || entry.ID == "" {
		t.Fatalf("entry: %s %v", created.Body, err)
	}
	body := `{"entryId":"` + entry.ID + `","start":"2026-11-23T09:00:00Z"}`
	response := serveAuthorized(h, http.MethodPost, path+"/bookings", body, token, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("booking: %d %s", response.Code, response.Body)
	}
	var booking struct {
		ID           string          `json:"id"`
		EngagementID json.RawMessage `json:"engagementId"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &booking); err != nil || booking.ID == "" || string(booking.EngagementID) != "null" {
		t.Fatalf("created booking should include an ID and explicit null engagementId: %s %v", response.Body, err)
	}
	response = serveAuthorized(h, http.MethodPut, base+"/scheduling/bookings/"+booking.ID+"/engagement", `{}`, token, nil)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing engagement: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodPut, base+"/scheduling/bookings/"+booking.ID+"/engagement", `{"engagementId":"`+eng.ID.String()+`"}`, token, nil)
	if response.Code != http.StatusNoContent {
		t.Fatalf("set engagement: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodGet, path+"/bookings", "", token, nil)
	var linkedSchedule struct {
		Bookings []struct {
			EngagementID *string `json:"engagementId"`
		} `json:"bookings"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &linkedSchedule) != nil || len(linkedSchedule.Bookings) != 1 || linkedSchedule.Bookings[0].EngagementID == nil || *linkedSchedule.Bookings[0].EngagementID != eng.ID.String() {
		t.Fatalf("linked booking: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodPut, base+"/scheduling/bookings/"+booking.ID+"/engagement", `{"engagementId":null}`, token, nil)
	if response.Code != http.StatusNoContent {
		t.Fatalf("clear engagement: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodPost, path+"/bookings", body, token, nil)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "overlap") {
		t.Fatalf("overlap: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodGet, path+"/bookings", "", token, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Visit") {
		t.Fatalf("schedule: %d %s", response.Code, response.Body)
	}
	statusPath := path + "/bookings/" + booking.ID + "/status"
	movePath := path + "/bookings/" + booking.ID + "/move"
	response = serveAuthorized(h, http.MethodPut, movePath, `{"start":"2026-11-23T10:00:00Z"}`, token, nil)
	if response.Code != http.StatusNoContent {
		t.Fatalf("move: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodGet, path+"/bookings/"+booking.ID+"/history", "", token, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "oldStart") {
		t.Fatalf("history: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodPut, statusPath, `{"status":"cancelled"}`, token, nil)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodPut, statusPath, `{"status":"done"}`, token, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("terminal: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodPost, path+"/bookings", body, token, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("freed slot: %d %s", response.Code, response.Body)
	}
	response = serveAuthorized(h, http.MethodDelete, base+"/catalog/"+entry.ID, "", token, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("delete booked entry: %d %s", response.Code, response.Body)
	}
}

func TestSchedulingRESTReadOnlyRoles(t *testing.T) {
	h, db, workspace, ownerToken := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	wid := identity.ParseWorkspaceIDOrZero(workspace)
	var owner identity.UserID
	if err := db.QueryRowContext(ctx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, wid).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner, wid, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspace + "/scheduling/resources"
	created := serveAuthorized(h, http.MethodPost, path, `{"name":"Room"}`, ownerToken, nil)
	var resource struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &resource); err != nil || resource.ID == "" {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	if response := serveAuthorized(h, http.MethodPut, path+"/"+resource.ID+"/working-hours", `{"hours":[{"weekday":1,"start":"09:00","end":"17:00"}]}`, ownerToken, nil); response.Code != http.StatusNoContent {
		t.Fatalf("seed hours: %d %s", response.Code, response.Body.String())
	}
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, actor, wid, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	engagements := engagement.NewService(db, config.SQLite, auth)
	stage, err := engagements.CreateStage(ctx, actor, wid, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	eng, err := engagements.Create(ctx, actor, wid, engagement.Input{Name: "Engagement", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + workspace
	entryResponse := serveAuthorized(h, http.MethodPost, base+"/catalog", `{"name":"Visit","durationMinutes":60,"prices":[{"mode":"manual","currency":"USD","variant":"Standard"}]}`, ownerToken, nil)
	var entry struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(entryResponse.Body.Bytes(), &entry); entryResponse.Code != http.StatusCreated || err != nil || entry.ID == "" {
		t.Fatalf("seed catalog = %d %s, %v", entryResponse.Code, entryResponse.Body.String(), err)
	}
	bookingsPath := path + "/" + resource.ID + "/bookings"
	bookingResponse := serveAuthorized(h, http.MethodPost, bookingsPath, `{"entryId":"`+entry.ID+`","start":"2026-11-23T09:00:00Z"}`, ownerToken, nil)
	var booking struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(bookingResponse.Body.Bytes(), &booking); bookingResponse.Code != http.StatusCreated || err != nil || booking.ID == "" {
		t.Fatalf("seed booking = %d %s, %v", bookingResponse.Code, bookingResponse.Body.String(), err)
	}
	for _, role := range []identity.Role{identity.Member, identity.Viewer} {
		roleID := identity.WorkspaceRoleID("scheduling-" + string(role))
		grants := `[{"Permission":"scheduling_resources:read"},{"Permission":"working_hours:read"},{"Permission":"bookings:read"},{"Permission":"catalog_entries:read"}]`
		if role == identity.Member {
			grants = `[{"Permission":"scheduling_resources:read"},{"Permission":"working_hours:read"},{"Permission":"bookings:read"},{"Permission":"bookings:create"},{"Permission":"bookings:update"},{"Permission":"catalog_entries:read"}]`
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, ?, '[]', ?)`, wid, roleID, string(role), grants); err != nil {
			t.Fatal(err)
		}
		inv, err := auth.CreateInvitation(ctx, actor, string(role)+"@example.com", identity.Member, time.Hour, identity.AuditContext{}, roleID)
		if err != nil {
			t.Fatal(err)
		}
		proof, err := auth.BeginInvitationEmailVerification(ctx, inv.Secret)
		if err != nil {
			t.Fatal(err)
		}
		user, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, "long-enough-password", identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		principal, err := auth.Authorize(ctx, user, wid, "scheduling_resources:read")
		if err != nil {
			t.Fatal(err)
		}
		scopes := []identity.Permission{"scheduling_resources:read", "working_hours:read", "bookings:read", "catalog_entries:read"}
		if role == identity.Member {
			scopes = append(scopes, "bookings:create", "bookings:update")
		}
		token, err := auth.CreateAPIToken(ctx, principal, "scheduling", scopes, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if response := serveAuthorized(h, http.MethodGet, path, "", token.Secret, nil); response.Code != http.StatusOK {
			t.Fatalf("%s list: %d", role, response.Code)
		}
		if response := serveAuthorized(h, http.MethodPost, path, `{"name":"Denied"}`, token.Secret, nil); response.Code != http.StatusForbidden {
			t.Fatalf("%s create: %d", role, response.Code)
		}
		if response := serveAuthorized(h, http.MethodPut, path+"/"+resource.ID+"/working-hours", `{"hours":[]}`, token.Secret, nil); response.Code != http.StatusForbidden {
			t.Fatalf("%s hours: %d", role, response.Code)
		}
		if role == identity.Viewer {
			before := serveAuthorized(h, http.MethodGet, bookingsPath, "", ownerToken, nil)
			if before.Code != http.StatusOK {
				t.Fatalf("bookings before denied writes: %d %s", before.Code, before.Body.String())
			}
			if response := serveAuthorized(h, http.MethodPut, bookingsPath+"/"+booking.ID+"/move", `{"start":"2026-11-23T10:00:00Z"}`, token.Secret, nil); response.Code != http.StatusForbidden {
				t.Fatalf("viewer move: %d", response.Code)
			}
			if response := serveAuthorized(h, http.MethodPut, base+"/scheduling/bookings/"+booking.ID+"/engagement", `{"engagementId":"`+eng.ID.String()+`"}`, token.Secret, nil); response.Code != http.StatusForbidden {
				t.Fatalf("viewer engagement: %d", response.Code)
			}
			if response := serveAuthorized(h, http.MethodPut, bookingsPath+"/"+booking.ID+"/status", `{"status":"done"}`, token.Secret, nil); response.Code != http.StatusForbidden {
				t.Fatalf("viewer status: %d", response.Code)
			}
			after := serveAuthorized(h, http.MethodGet, bookingsPath, "", ownerToken, nil)
			if after.Code != http.StatusOK || after.Body.String() != before.Body.String() {
				t.Fatalf("viewer denied writes changed bookings: before %s, after %d %s", before.Body.String(), after.Code, after.Body.String())
			}
		}
		after := serveAuthorized(h, http.MethodGet, path, "", ownerToken, nil)
		if after.Code != http.StatusOK || !strings.Contains(after.Body.String(), `"name":"Room"`) || strings.Contains(after.Body.String(), `"name":"Denied"`) || !strings.Contains(after.Body.String(), `"start":"09:00"`) {
			t.Fatalf("%s denied writes changed resources: %d %s", role, after.Code, after.Body.String())
		}
		if role == identity.Viewer {
			if _, err := db.ExecContext(ctx, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = ?`, `[{"Permission":"scheduling_resources:create"}]`, wid, roleID); err != nil {
				t.Fatal(err)
			}
			writer, err := auth.Authorize(ctx, user, wid, "scheduling_resources:create")
			if err != nil {
				t.Fatal(err)
			}
			writeToken, err := auth.CreateAPIToken(ctx, writer, "write-only", []identity.Permission{"scheduling_resources:create"}, nil, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			response := serveAuthorized(h, http.MethodPost, path, `{"name":"Write only"}`, writeToken.Secret, nil)
			if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
				t.Fatalf("write-only create: %d %s", response.Code, response.Body.String())
			}
			if _, err := db.ExecContext(ctx, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = ?`, `[{"Permission":"scheduling_resources:update"},{"Permission":"members:read"}]`, wid, roleID); err != nil {
				t.Fatal(err)
			}
			writer, err = auth.Authorize(ctx, user, wid, "scheduling_resources:update")
			if err != nil {
				t.Fatal(err)
			}
			writeToken, err = auth.CreateAPIToken(ctx, writer, "blind-update", []identity.Permission{"scheduling_resources:update", identity.MembersRead}, nil, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{resource.ID, "not-an-id"} {
				result := serveAuthorized(h, http.MethodPut, path+"/"+id, `{"name":"Changed"}`, writeToken.Secret, nil)
				if result.Code != http.StatusNoContent || result.Body.Len() != 0 {
					t.Fatalf("blind update: %d %s", result.Code, result.Body.String())
				}
			}
		}
	}
}

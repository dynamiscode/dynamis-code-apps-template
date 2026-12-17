package root

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/httpapi/testsupport"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestCatalogOnlyScheduleListReturnsNullEngagementID(t *testing.T) {
	fixture := testsupport.NewCatalogOnly(t, "1048576", nil)
	assertScheduleListEngagementID(t, fixture.Handler, matrixActor{token: fixture.Token}, fixture.Workspace, nil)
}

func TestRootScheduleListReturnsLinkedEngagementID(t *testing.T) {
	fixture := newClientAuthorizationFixture(t, identity.Owner, false)
	ctx := context.Background()
	var owner identity.UserID
	if err := fixture.app.DB.QueryRowContext(ctx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, fixture.a.id).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	actor, err := fixture.app.Identity.Authorize(ctx, owner, fixture.a.id, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := engagement.NewService(fixture.app.DB, config.SQLite, fixture.app.Identity)
	stage, err := service.CreateStage(ctx, actor, fixture.a.id, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	linked, err := service.Create(ctx, actor, fixture.a.id, engagement.Input{Name: "Linked", ClientID: fixture.a.client, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	encodedID := linked.ID.String()
	available, err := fixture.app.Identity.AvailableAPITokenScopes(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	var scopes []identity.Permission
	for _, entry := range available {
		scopes = append(scopes, entry.Permission)
	}
	if len(scopes) == 0 {
		t.Fatal("no available token scopes")
	}
	token, err := fixture.app.Identity.CreateAPIToken(ctx, actor, "schedule-list", scopes, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	assertScheduleListEngagementID(t, fixture.app.Handler, matrixActor{token: token.Secret}, fixture.a.id, &encodedID)
}

func assertScheduleListEngagementID(t *testing.T, handler http.Handler, actor matrixActor, workspace identity.WorkspaceID, expected *string) {
	t.Helper()
	base := restBase(matrixWorkspace{id: workspace})
	resourceResponse := serveMatrixREST(handler, actor, matrixRequest{method: http.MethodPost, path: base + "/scheduling/resources", body: `{"name":"Room"}`})
	var resource struct {
		ID string `json:"id"`
	}
	if resourceResponse.Code != http.StatusCreated || json.Unmarshal(resourceResponse.Body.Bytes(), &resource) != nil || resource.ID == "" {
		t.Fatalf("create resource: %d %s", resourceResponse.Code, resourceResponse.Body)
	}
	path := base + "/scheduling/resources/" + resource.ID
	if response := serveMatrixREST(handler, actor, matrixRequest{method: http.MethodPut, path: path + "/working-hours", body: `{"hours":[{"weekday":1,"start":"09:00","end":"17:00"}]}`}); response.Code != http.StatusNoContent {
		t.Fatalf("set working hours: %d %s", response.Code, response.Body)
	}
	entryResponse := serveMatrixREST(handler, actor, matrixRequest{method: http.MethodPost, path: base + "/catalog", body: `{"name":"Visit","durationMinutes":60,"prices":[{"mode":"manual","currency":"USD","variant":"Standard"}]}`})
	var entry struct {
		ID string `json:"id"`
	}
	if entryResponse.Code != http.StatusCreated || json.Unmarshal(entryResponse.Body.Bytes(), &entry) != nil || entry.ID == "" {
		t.Fatalf("create catalog entry: %d %s", entryResponse.Code, entryResponse.Body)
	}
	bookingResponse := serveMatrixREST(handler, actor, matrixRequest{method: http.MethodPost, path: path + "/bookings", body: `{"entryId":"` + entry.ID + `","start":"2026-11-23T09:00:00Z"}`})
	var booking struct {
		ID string `json:"id"`
	}
	if bookingResponse.Code != http.StatusCreated || json.Unmarshal(bookingResponse.Body.Bytes(), &booking) != nil || booking.ID == "" {
		t.Fatalf("create booking: %d %s", bookingResponse.Code, bookingResponse.Body)
	}
	if expected != nil {
		if response := serveMatrixREST(handler, actor, matrixRequest{method: http.MethodPut, path: base + "/scheduling/bookings/" + booking.ID + "/engagement", body: `{"engagementId":"` + *expected + `"}`}); response.Code != http.StatusNoContent {
			t.Fatalf("link engagement: %d %s", response.Code, response.Body)
		}
	}
	response := serveMatrixREST(handler, actor, matrixRequest{method: http.MethodGet, path: path + "/bookings"})
	var schedule struct {
		Bookings []struct {
			EngagementID *string `json:"engagementId"`
		} `json:"bookings"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &schedule) != nil || len(schedule.Bookings) != 1 {
		t.Fatalf("schedule: %d %s", response.Code, response.Body)
	}
	if expected == nil {
		if schedule.Bookings[0].EngagementID != nil {
			t.Fatalf("catalog-only engagementId = %q, want null", *schedule.Bookings[0].EngagementID)
		}
		return
	}
	if schedule.Bookings[0].EngagementID == nil || *schedule.Bookings[0].EngagementID != *expected {
		t.Fatalf("linked engagementId = %v, want %q", schedule.Bookings[0].EngagementID, *expected)
	}
}

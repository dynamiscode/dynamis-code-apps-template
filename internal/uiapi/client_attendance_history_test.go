package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	bookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

func TestClientAttendanceHistoryHTTP(t *testing.T) {
	f := newSchedulingFixture(t)
	ctx := context.Background()
	clientSvc := appclients.NewService(f.db, config.SQLite, f.auth, 50)
	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	client, err := clientSvc.Create(ctx, actor, f.owner.WorkspaceID, appclients.Input{DisplayName: "History client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	f.handler = New(f.auth, "service-secret", "https://app.example", WithGroupScheduling(bookings.NewService(f.db, f.auth)))
	path := fmt.Sprintf("/workspaces/%d/clients/%s/attendance-history", f.owner.WorkspaceID, client.ID.String())
	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"history":[]`) || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("owner: %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodGet, path, "", f.viewerSecret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing clients read: %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodGet, path, "", "", "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d %s", response.Code, response.Body.String())
	}
}

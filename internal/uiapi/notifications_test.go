package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func seedNotifications(t *testing.T, f accountFixture, count int) []identity.Notification {
	t.Helper()
	ctx := context.Background()
	created := make([]identity.Notification, 0, count)
	for i := 1; i <= count; i++ {
		n, err := f.service.CreateNotification(ctx, identity.Principal{AuthMethod: "system"}, identity.NotificationInput{
			RecipientUserID:  f.session.UserID,
			NotificationType: "system",
			Title:            fmt.Sprintf("Notice %d", i),
			Body:             fmt.Sprintf("Body %d", i),
		}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, n)
	}
	return created
}

func TestNotificationsListNormalizesPageToMatchingResults(t *testing.T) {
	f := newAccountFixture(t)
	seedNotifications(t, f, 1)

	for _, tc := range []struct {
		name, query       string
		total, totalPages int
	}{
		{"empty filter", "filter=read&page=2&pageSize=100", 0, 0},
		{"last matching page", "filter=unread&page=2147483647&pageSize=100", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := f.request(http.MethodGet, "/notifications?"+tc.query, "", "", true)
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			body := decodeJSON(t, response)
			items, ok := body["notifications"].([]any)
			if !ok || len(items) != tc.total || body["total"] != float64(tc.total) ||
				body["page"] != float64(1) || body["totalPages"] != float64(tc.totalPages) {
				t.Fatalf("body = %v, want page 1, %d notifications, and %d total pages", body, tc.total, tc.totalPages)
			}
		})
	}
}

func TestNotificationsListFiltersPaginatesAndMarksRead(t *testing.T) {
	f := newAccountFixture(t)
	ctx := context.Background()
	seeded := seedNotifications(t, f, 3)
	if err := f.service.MarkNotificationRead(ctx, f.session.UserID, seeded[0].ID.String(), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	if response := f.request(http.MethodGet, "/notifications", "", "", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}

	// Page 1 of 2 with pageSize 2, newest first.
	response := f.request(http.MethodGet, "/notifications?filter=all&page=1&pageSize=2", "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["total"] != float64(3) || body["unreadCount"] != float64(2) || body["page"] != float64(1) || body["totalPages"] != float64(2) || body["filter"] != "all" {
		t.Fatalf("page meta = %v, want total 3 unread 2 page 1 pages 2 filter all", body)
	}
	items, _ := body["notifications"].([]any)
	if len(items) != 2 {
		t.Fatalf("page1 items = %v, want 2", items)
	}
	first, _ := items[0].(map[string]any)
	if first["id"] == "" || first["title"] != "Notice 3" || first["read"] != false || first["readAt"] != nil {
		t.Fatalf("first item = %v, want newest unread Notice 3", first)
	}

	// Page 2 holds the remaining (read) notice.
	response = f.request(http.MethodGet, "/notifications?filter=all&page=2&pageSize=2", "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("page2 status = %d: %s", response.Code, response.Body.String())
	}
	items, _ = decodeJSON(t, response)["notifications"].([]any)
	if len(items) != 1 {
		t.Fatalf("page2 items = %v, want 1", items)
	}
	last, _ := items[0].(map[string]any)
	if last["title"] != "Notice 1" || last["read"] != true || last["readAt"] == nil {
		t.Fatalf("page2 item = %v, want read Notice 1", last)
	}

	// Read-state filters.
	for filter, wantTotal := range map[string]float64{"unread": 2, "read": 1} {
		response := f.request(http.MethodGet, "/notifications?filter="+filter, "", "", true)
		if response.Code != http.StatusOK {
			t.Fatalf("%s status = %d: %s", filter, response.Code, response.Body.String())
		}
		got := decodeJSON(t, response)
		list, _ := got["notifications"].([]any)
		if got["total"] != wantTotal || float64(len(list)) != wantTotal {
			t.Fatalf("%s total = %v items = %v, want %v", filter, got["total"], list, wantTotal)
		}
	}

	// Invalid filter is a field-level 422.
	response = f.request(http.MethodGet, "/notifications?filter=bogus", "", "", true)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bogus filter status = %d, want 422: %s", response.Code, response.Body.String())
	}
	if problem := decodeJSON(t, response); problem["code"] != "notification-filter-invalid" {
		t.Fatalf("bogus filter code = %v, want notification-filter-invalid", problem["code"])
	}

	// Mark-read requires CSRF, persists, and is idempotent.
	target := "/notifications/" + seeded[2].ID.String() + "/read"
	if response := f.request(http.MethodPost, target, "", "", true); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", response.Code)
	}
	if response := f.request(http.MethodPost, target, "", f.session.CSRFSecret, true); response.Code != http.StatusNoContent {
		t.Fatalf("mark-read status = %d, want 204: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, target, "", f.session.CSRFSecret, true); response.Code != http.StatusNoContent {
		t.Fatalf("repeat mark-read status = %d, want 204", response.Code)
	}
	response = f.request(http.MethodGet, "/notifications?filter=unread", "", "", true)
	if got := decodeJSON(t, response); got["unreadCount"] != float64(1) || got["total"] != float64(1) {
		t.Fatalf("after mark-read = %v, want unreadCount/total 1", got)
	}

	// Unknown or malformed IDs are concealed as 403, like the legacy page.
	if response := f.request(http.MethodPost, "/notifications/nope/read", "", f.session.CSRFSecret, true); response.Code != http.StatusForbidden {
		t.Fatalf("malformed id status = %d, want 403", response.Code)
	}
}

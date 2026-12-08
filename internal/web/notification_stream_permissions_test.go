package web

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestNotificationStreamRecipientIsolationAndSessionRevocation(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 4, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES ('other-stream@example.com', 'now')`); err != nil {
		t.Fatal(err)
	}
	var other identity.UserID
	if err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'other-stream@example.com'`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	server := httptest.NewServer(h.Routes())
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	open := func(cursor string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notifications/events", nil)
		if err != nil {
			t.Fatal(err)
		}
		addCookies(req, cookies)
		if cursor != "" {
			req.Header.Set("Last-Event-ID", cursor)
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	response := open("")
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}
	create := func(recipient identity.UserID, title string) identity.Notification {
		t.Helper()
		notificationWorkspace := workspace
		if recipient == other {
			notificationWorkspace = 0
		}
		n, err := auth.CreateNotification(ctx, PrincipalSystem(), identity.NotificationInput{
			RecipientUserID: recipient, WorkspaceID: notificationWorkspace, NotificationType: "workspace", Title: title, Body: title,
		}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	foreign := create(other, "Other recipient secret")
	own := create(owner.UserID, "Own notification")
	reader := bufio.NewReader(response.Body)
	first := readUntil(t, reader, "event: notification.created") + readUntil(t, reader, "\n\n")
	if !strings.Contains(first, own.ID.String()) || strings.Contains(first, foreign.ID.String()) || strings.Contains(first, "Other recipient secret") {
		t.Fatalf("first event = %q", first)
	}
	if _, err := auth.RevokeSession(ctx, owner.UserID, session.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	postRevoke := create(owner.UserID, "After session revocation")
	remaining, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remaining), postRevoke.ID.String()) || strings.Contains(string(remaining), "After session revocation") {
		t.Errorf("revoked session received notification: %s", remaining)
	}
	reconnected := open(sseID(first))
	defer reconnected.Body.Close()
	if reconnected.StatusCode == http.StatusOK {
		t.Error("revoked session reconnected to notification stream")
	}
}

func TestNotificationStreamStopsAfterSessionExpires(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 4, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	server := httptest.NewServer(h.Routes())
	defer server.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notifications/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	addCookies(req, cookies)
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}
	if _, err := db.ExecContext(ctx, `UPDATE sessions SET expires_at = ? WHERE id = ?`, "2000-01-01T00:00:00Z", session.ID); err != nil {
		t.Fatal(err)
	}
	notification, err := auth.CreateNotification(ctx, PrincipalSystem(), identity.NotificationInput{
		RecipientUserID: owner.UserID, WorkspaceID: workspace, NotificationType: "workspace", Title: "After expiration", Body: "After expiration",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	remaining, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remaining), notification.ID.String()) || strings.Contains(string(remaining), "After expiration") {
		t.Errorf("expired session received notification: %s", remaining)
	}
	reconnect := request(h.Routes(), http.MethodGet, "/notifications/events", nil, cookies, nil)
	if reconnect.Code == http.StatusOK {
		t.Error("expired session reconnected to notification stream")
	}
}

func TestClientStreamMembershipLossAndWorkspaceIsolation(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 4, false)
	service := clients.NewService(db, config.SQLite, auth, 50)
	h.EnableClients(service, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	manager, err := auth.Authorize(ctx, owner.UserID, workspace, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'stream-reader', 1, 'Stream reader', '[]', '[{"Permission":"workspace:read"},{"Permission":"clients:read"}]')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES ('stream-reader@example.com', 'now')`); err != nil {
		t.Fatal(err)
	}
	var viewer identity.UserID
	if err := db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'stream-reader@example.com'`).Scan(&viewer); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, manager, viewer, identity.Member, identity.AuditContext{}, "stream-reader"); err != nil {
		t.Fatal(err)
	}
	members, err := auth.ListMembers(ctx, manager)
	if err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	for _, m := range members {
		if m.UserID == viewer {
			member = m.ID
		}
	}
	if member == 0 {
		t.Fatal("viewer membership not found")
	}
	session, err := auth.CreateSession(ctx, viewer, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	ownerPrincipal, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	ownerPrincipal.AuthMethod = "test"
	otherWorkspace, err := auth.CreateWorkspace(ctx, ownerPrincipal, identity.WorkspaceCreateInput{Name: "Other stream workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherPrincipal, err := auth.Authorize(ctx, owner.UserID, otherWorkspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherPrincipal.AuthMethod = "test"
	server := httptest.NewServer(h.Routes())
	defer server.Close()
	path := "/workspaces/" + workspace.String() + "/clients/events"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	addCookies(req, cookies)
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	readUntil(t, reader, "event: resync")
	readUntil(t, reader, "\n\n")
	foreign, err := service.Create(ctx, otherPrincipal, otherWorkspace, clients.Input{DisplayName: "Other workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	visible, err := service.Create(ctx, ownerPrincipal, workspace, clients.Input{DisplayName: "Visible client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	event := readUntil(t, reader, "event: client.changed") + readUntil(t, reader, "\n\n")
	if !strings.Contains(event, visible.ID.String()) || strings.Contains(event, foreign.ID.String()) {
		t.Fatalf("workspace event = %q", event)
	}
	if err := auth.RemoveMember(ctx, manager, member, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	after, err := service.Create(ctx, ownerPrincipal, workspace, clients.Input{DisplayName: "After removal"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	remaining, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remaining), after.ID.String()) || strings.Contains(string(remaining), foreign.ID.String()) {
		t.Errorf("removed member received client event: %s", remaining)
	}
	reconnect := request(h.Routes(), http.MethodGet, path, nil, cookies, map[string]string{"Last-Event-ID": sseID(event)})
	if reconnect.Code != http.StatusNotFound {
		t.Errorf("removed member reconnect = %d, want 404", reconnect.Code)
	}
}

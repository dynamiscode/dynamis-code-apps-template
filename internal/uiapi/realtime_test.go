package uiapi

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
	"example.com/dynamis-code/apps-template/internal/realtime"
	"example.com/dynamis-code/apps-template/internal/transfer"
)

func realtimeConfig() config.HTTP {
	return config.HTTP{SSEMaxConnections: 1, SSEMaxPerUser: 1, SSEPollInterval: 10 * time.Millisecond, SSEHeartbeat: time.Second, SSEMaxLifetime: 5 * time.Second, RequestTimeout: 50 * time.Millisecond, MaxConcurrent: 2, MaxBodyBytes: 1024 * 1024, RequestsPerMinute: 100, AuthRequestsPerMin: 100}
}

func realtimeProductionMiddleware(handler http.Handler) http.Handler {
	cfg := realtimeConfig()
	return telemetry.HTTPHandler(httpapi.LimitPublicIntake(httpapi.Wrap(handler, cfg, nil), cfg.RequestsPerMinute))
}

func readStreamEvent(t *testing.T, reader *bufio.Reader, event string) string {
	t.Helper()
	var result strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading %s: %v", event, err)
		}
		result.WriteString(line)
		if line == "\n" {
			if strings.Contains(result.String(), "event: "+event+"\n") {
				return result.String()
			}
			result.Reset()
		}
	}
}

func TestPrivateNotificationStreamAuthDeliveryAndRevocation(t *testing.T) {
	f := newAccountFixture(t)
	streams := realtime.New(f.service, realtimeConfig())
	handler := New(f.service, "service-secret", "https://app.example", WithRealtime(streams.Notifications, nil))
	path := prefix + "/notifications/events"
	for _, tc := range []struct {
		name, bearer, session string
		want                  int
	}{
		{"missing bearer", "", f.session.Secret, http.StatusUnauthorized},
		{"invalid bearer", "Bearer incorrect", f.session.Secret, http.StatusUnauthorized},
		{"missing session", "Bearer service-secret", "", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", tc.bearer)
			if tc.session != "" {
				req.AddCookie(&http.Cookie{Name: "session", Value: tc.session})
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
		})
	}
	server := httptest.NewServer(realtimeProductionMiddleware(handler))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer service-secret")
	req.AddCookie(&http.Cookie{Name: "session", Value: f.session.Secret})
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream response: %s %q", response.Status, response.Header.Get("Content-Type"))
	}
	notice, err := f.service.CreateNotification(ctx, identity.Principal{AuthMethod: "system"}, identity.NotificationInput{RecipientUserID: f.session.UserID, NotificationType: "system", Title: "Live notice", Body: "Live body"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(response.Body)
	event := readStreamEvent(t, reader, "notification.created")
	if !strings.Contains(event, notice.ID.String()) || !strings.Contains(event, "Live notice") {
		t.Fatalf("notification event = %q", event)
	}
	if _, err := f.service.RevokeSession(ctx, f.session.UserID, f.session.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	remaining, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("stream did not close after revocation: %v", err)
	}
	if strings.Contains(string(remaining), "event: notification.created") {
		t.Fatalf("unexpected events after revocation: %s", remaining)
	}
}

func TestPrivateClientStreamDeliveryAndDisconnect(t *testing.T) {
	f := newClientsListFixture(t)
	streams := realtime.New(f.service, realtimeConfig())
	handler := New(f.service, "service-secret", "https://app.example", WithRealtime(streams.Notifications, streams.Clients(f.clients)))
	denied := httptest.NewRequest(http.MethodGet, prefix+f.path("/events"), nil)
	denied.Header.Set("Authorization", "Bearer service-secret")
	denied.AddCookie(&http.Cookie{Name: "session", Value: f.viewer})
	deniedResponse := httptest.NewRecorder()
	handler.ServeHTTP(deniedResponse, denied)
	if deniedResponse.Code != http.StatusForbidden {
		t.Fatalf("non-reader status = %d, want 403", deniedResponse.Code)
	}
	finished := make(chan struct{}, 1)
	server := httptest.NewServer(realtimeProductionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r); finished <- struct{}{} })))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	open := func(secret string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+prefix+f.path("/events"), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer service-secret")
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	response := open(f.secret)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("owner status = %d", response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	readStreamEvent(t, reader, "resync")
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	created, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Private client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	event := readStreamEvent(t, reader, "client.changed")
	if !strings.Contains(event, created.ID.String()) || strings.Contains(event, "Private client") {
		t.Fatalf("client event = %q", event)
	}
	response.Body.Close()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("handler did not stop after disconnect")
	}
	next := open(f.secret)
	defer next.Body.Close()
	if next.StatusCode != http.StatusOK {
		t.Fatalf("connection after disconnect = %d", next.StatusCode)
	}
}

func TestPrivateClientStreamStopsAfterMembershipRemoval(t *testing.T) {
	f := newClientsListFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	manager, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'stream-reader', 1, 'Stream reader', '[]', '[{"Permission":"workspace:read"},{"Permission":"clients:read"}]')`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "stream-reader@example.com", "unused-hash", time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := f.service.AddMember(ctx, manager, user, identity.Member, identity.AuditContext{}, "stream-reader"); err != nil {
		t.Fatal(err)
	}
	members, err := f.service.ListMembers(ctx, manager)
	if err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	for _, item := range members {
		if item.UserID == user {
			member = item.ID
			break
		}
	}
	if member == 0 {
		t.Fatal("stream reader membership missing")
	}
	session, err := f.service.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	streams := realtime.New(f.service, realtimeConfig())
	handler := New(f.service, "service-secret", "https://app.example", WithRealtime(streams.Notifications, streams.Clients(f.clients)))
	server := httptest.NewServer(realtimeProductionMiddleware(handler))
	defer server.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+prefix+f.path("/events"), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer service-secret")
	req.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("reader status = %d", response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	readStreamEvent(t, reader, "resync")
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	created, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Visible client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	event := readStreamEvent(t, reader, "client.changed")
	if !strings.Contains(event, created.ID.String()) {
		t.Fatalf("missing client event: %s", event)
	}
	if err := f.service.RemoveMember(ctx, manager, member, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	after, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "After removal"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	remaining, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("stream did not close after membership removal: %v", err)
	}
	if strings.Contains(string(remaining), after.ID.String()) || strings.Contains(string(remaining), "After removal") {
		t.Fatalf("removed member received event: %s", remaining)
	}
}

func TestExtractedWorkspaceExportAuthorization(t *testing.T) {
	f := newClientsListFixture(t)
	exporter := &fakeWorkspaceExporter{payload: []byte(`{"ok":true}`)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /workspaces/{workspaceId}/settings/export/download", transfer.New(f.service, exporter, slog.Default()).ExportWorkspace)
	path := "/workspaces/" + f.owner.WorkspaceID.String() + "/settings/export/download"
	for _, tc := range []struct {
		name, secret string
		want         int
	}{
		{"signed out", "", http.StatusSeeOther},
		{"non-reader", f.viewer, http.StatusForbidden},
		{"non-member", f.outsider, http.StatusNotFound},
		{"owner", f.secret, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter.called = false
			req := httptest.NewRequest(http.MethodGet, path, nil)
			if tc.secret != "" {
				req.AddCookie(&http.Cookie{Name: "session", Value: tc.secret})
				req.AddCookie(&http.Cookie{Name: "csrf", Value: "present"})
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}
			if tc.want == http.StatusOK {
				if !exporter.called || response.Body.String() != `{"ok":true}` || response.Header().Get("Content-Type") != "application/json" {
					t.Fatalf("export response = %s, %q", response.Body.String(), response.Header().Get("Content-Type"))
				}
			} else if exporter.called {
				t.Fatal("export ran for unauthorized request")
			}
		})
	}
}

type failedExportWriter struct{ *httptest.ResponseRecorder }

func (w failedExportWriter) Write([]byte) (int, error) {
	return 0, errors.New("private stream error")
}

func TestExtractedExportLogsInterruptedDownloadWithoutSecrets(t *testing.T) {
	f := newClientsListFixture(t)
	exporter := &fakeWorkspaceExporter{payload: []byte("private export payload")}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /workspaces/{workspaceId}/settings/export/download", transfer.New(f.service, exporter, logger).ExportWorkspace)
	req := httptest.NewRequest(http.MethodGet, "/workspaces/"+f.owner.WorkspaceID.String()+"/settings/export/download", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: f.secret})
	req.AddCookie(&http.Cookie{Name: "csrf", Value: "present"})
	mux.ServeHTTP(failedExportWriter{httptest.NewRecorder()}, req)
	if !strings.Contains(logs.String(), "workspace export download interrupted") {
		t.Fatalf("missing interruption log: %s", logs.String())
	}
	for _, secret := range []string{f.secret, "private stream error", "private export payload"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("log exposed %q", secret)
		}
	}
}

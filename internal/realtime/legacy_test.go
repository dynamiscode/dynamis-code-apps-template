package realtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type streamRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

func (w *streamRecorder) Flush() {
	w.ResponseRecorder.Flush()
	select {
	case w.flushed <- struct{}{}:
	default:
	}
}

func TestLegacyStreamAuthenticationAndSharedLimit(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "streams.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	h := New(service, config.HTTP{SSEMaxConnections: 1, SSEMaxPerUser: 1, SSEPollInterval: time.Second, SSEHeartbeat: time.Second, SSEMaxLifetime: time.Second})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /notifications/events", h.Notifications)
	mux.HandleFunc("GET /workspaces/{workspaceId}/clients/events", h.Clients(clients.NewService(db, config.SQLite, service, 50)))
	mux.HandleFunc("GET /_internal/ui/v1/notifications/events", h.Notifications)
	mux.HandleFunc("GET /_internal/ui/v1/workspaces/{workspaceId}/clients/events", h.Clients(clients.NewService(db, config.SQLite, service, 50)))
	for _, path := range []string{"/notifications/events", "/workspaces/" + owner.WorkspaceID.String() + "/clients/events"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login" {
			t.Fatalf("%s missing csrf: %d %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	streamCtx, cancel := context.WithCancel(ctx)
	req := httptest.NewRequest(http.MethodGet, "/notifications/events", nil).WithContext(streamCtx)
	req.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	req.AddCookie(&http.Cookie{Name: "csrf", Value: session.CSRFSecret})
	w := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	invalidWorkspace := httptest.NewRequest(http.MethodGet, "/workspaces/not-an-id/clients/events", nil)
	invalidWorkspace.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	invalidWorkspace.AddCookie(&http.Cookie{Name: "csrf", Value: session.CSRFSecret})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalidWorkspace)
	if invalidResponse.Code != http.StatusNotFound {
		t.Fatalf("invalid workspace = %d", invalidResponse.Code)
	}
	invalidPrivate := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/notifications/events", nil)
	invalidPrivate.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	invalidPrivate.AddCookie(&http.Cookie{Name: "csrf", Value: session.CSRFSecret})
	privateResponse := httptest.NewRecorder()
	mux.ServeHTTP(privateResponse, invalidPrivate)
	if privateResponse.Code != http.StatusUnauthorized || privateResponse.Header().Get("Content-Type") != "application/problem+json" || privateResponse.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("private extra cookie = %d %v", privateResponse.Code, privateResponse.Header())
	}
	badID := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/nope/clients/events", nil)
	badID.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	badIDResponse := httptest.NewRecorder()
	mux.ServeHTTP(badIDResponse, badID)
	if badIDResponse.Code != http.StatusBadRequest || badIDResponse.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("private invalid workspace = %d %v", badIDResponse.Code, badIDResponse.Header())
	}
	done := make(chan struct{})
	go func() { mux.ServeHTTP(w, req); close(done) }()
	select {
	case <-w.flushed:
	case <-time.After(2 * time.Second):
		cancel()
		<-done
		t.Fatal("stream did not start")
	}
	private := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/notifications/events", nil)
	private.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	limited := httptest.NewRecorder()
	mux.ServeHTTP(limited, private)
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "30" {
		t.Errorf("shared limit = %d", limited.Code)
	}
	cancel()
	<-done
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("legacy stream = %d", w.Code)
	}
	privateCtx, stopPrivate := context.WithCancel(ctx)
	privateRequest := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/notifications/events?after=", nil).WithContext(privateCtx)
	privateRequest.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	privateStream := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	privateDone := make(chan struct{})
	go func() { mux.ServeHTTP(privateStream, privateRequest); close(privateDone) }()
	select {
	case <-privateStream.flushed:
	case <-time.After(2 * time.Second):
		stopPrivate()
		<-privateDone
		t.Fatal("private stream did not start")
	}
	stopPrivate()
	<-privateDone
	if privateStream.Code != http.StatusOK || privateStream.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("private stream = %d %v", privateStream.Code, privateStream.Header())
	}
}

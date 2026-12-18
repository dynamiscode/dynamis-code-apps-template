package uiapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

type fakeWorkspaceExporter struct {
	payload []byte
	err     error
	called  bool
}

func (f *fakeWorkspaceExporter) Export(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ identity.AuditContext) ([]byte, error) {
	f.called = true
	return f.payload, f.err
}

type workspaceExportFixture struct {
	handler  http.Handler
	owner    identity.BootstrapResult
	secret   string
	viewer   string
	outsider string
	export   *fakeWorkspaceExporter
}

func newWorkspaceExportFixture(t *testing.T, exporter *fakeWorkspaceExporter) workspaceExportFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insertUser := func(email string) identity.UserID {
		t.Helper()
		var id int64
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "unused-hash", now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return identity.UserID(id)
	}
	sessionFor := func(userID identity.UserID) string {
		t.Helper()
		session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return session.Secret
	}
	viewerID := insertUser("viewer@example.com")
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, owner.WorkspaceID, viewerID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	opts := []Option{}
	if exporter != nil {
		opts = append(opts, WithWorkspaceExport(exporter))
	}
	return workspaceExportFixture{
		handler:  New(service, "service-secret", "https://app.example", opts...),
		owner:    owner,
		secret:   sessionFor(owner.UserID),
		viewer:   sessionFor(viewerID),
		outsider: sessionFor(insertUser("outsider@example.com")),
		export:   exporter,
	}
}

func (f workspaceExportFixture) request(path, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f workspaceExportFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/export%s", f.owner.WorkspaceID, suffix)
}

func TestWorkspaceExportSettingsRead(t *testing.T) {
	fixture := newWorkspaceExportFixture(t, &fakeWorkspaceExporter{payload: []byte(`{"ok":true}`)})
	response := fixture.request(fixture.path(""), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("owner export settings = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{`"workspaceName":"Alpha"`, `"canExport":true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("export settings missing %s: %s", want, body)
		}
	}
	if response := fixture.request(fixture.path(""), fixture.viewer); response.Code != http.StatusForbidden {
		t.Fatalf("viewer export settings = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(""), fixture.outsider); response.Code != http.StatusNotFound {
		t.Fatalf("outsider export settings = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(""), ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out export settings = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request("/workspaces/nope/settings/export", fixture.secret); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace export settings = %d, body=%s", response.Code, response.Body.String())
	}
}

func TestWorkspaceExportDownload(t *testing.T) {
	exporter := &fakeWorkspaceExporter{payload: []byte(`{"formatVersion":1}`)}
	fixture := newWorkspaceExportFixture(t, exporter)
	response := fixture.request(fixture.path("/download"), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("owner download = %d, body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Disposition"); got != `attachment; filename="workspace-export.json"` {
		t.Fatalf("disposition = %q", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache-control = %q", got)
	}
	if response.Body.String() != `{"formatVersion":1}` || !exporter.called {
		t.Fatalf("download body=%q called=%v", response.Body.String(), exporter.called)
	}

	exporter.called = false
	if response := fixture.request(fixture.path("/download"), fixture.viewer); response.Code != http.StatusForbidden {
		t.Fatalf("viewer download = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path("/download"), fixture.outsider); response.Code != http.StatusNotFound {
		t.Fatalf("outsider download = %d, body=%s", response.Code, response.Body.String())
	}
	if exporter.called {
		t.Fatal("exporter called for unauthorized user")
	}
}

func TestWorkspaceExportDownloadErrorsAndUnconfigured(t *testing.T) {
	limited := newWorkspaceExportFixture(t, &fakeWorkspaceExporter{payload: []byte("partial data"), err: portability.ErrLimit})
	if response := limited.request(limited.path("/download"), limited.secret); response.Code != http.StatusConflict || strings.Contains(response.Body.String(), "partial data") {
		t.Fatalf("over-limit download = %d, body=%s", response.Code, response.Body.String())
	}
	forbidden := newWorkspaceExportFixture(t, &fakeWorkspaceExporter{err: identity.ErrForbidden})
	if response := forbidden.request(forbidden.path("/download"), forbidden.secret); response.Code != http.StatusForbidden {
		t.Fatalf("revoked-at-export download = %d, body=%s", response.Code, response.Body.String())
	}
	failing := newWorkspaceExportFixture(t, &fakeWorkspaceExporter{err: errors.New("boom")})
	response := failing.request(failing.path("/download"), failing.secret)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "boom") {
		t.Fatalf("failing download = %d, body=%s", response.Code, response.Body.String())
	}
	unconfigured := newWorkspaceExportFixture(t, nil)
	for _, suffix := range []string{"", "/download"} {
		if response := unconfigured.request(unconfigured.path(suffix), unconfigured.secret); response.Code != http.StatusNotFound {
			t.Fatalf("unconfigured export %s = %d, body=%s", suffix, response.Code, response.Body.String())
		}
	}
}

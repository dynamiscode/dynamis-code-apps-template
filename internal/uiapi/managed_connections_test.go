package uiapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

// stubManagedConnections stands in for the workspaceemail service at the
// private-API boundary: the real service's grant, review-token, and
// snapshot semantics are covered by its own tests, while these tests pin
// the adapter's session gate, CSRF, error mapping, and JSON shape.
type stubManagedConnections struct {
	view        workspaceemail.ManagedView
	forbidden   bool
	applyErr    error
	removeErr   error
	appliedTok  string
	removedTok  string
	applyCalls  int
	removeCalls int
}

func (s *stubManagedConnections) Managed(_ context.Context, actor identity.Principal, _ identity.WorkspaceID) (workspaceemail.ManagedView, error) {
	if s.forbidden {
		return workspaceemail.ManagedView{}, identity.ErrForbidden
	}
	view := s.view
	view.Target = actor.WorkspaceID + 1000
	return view, nil
}

func (s *stubManagedConnections) ApplyManaged(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, token string, _ identity.AuditContext) error {
	s.applyCalls++
	s.appliedTok = token
	return s.applyErr
}

func (s *stubManagedConnections) RemoveManaged(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, token string, _ identity.AuditContext) error {
	s.removeCalls++
	s.removedTok = token
	return s.removeErr
}

type managedConnectionsFixture struct {
	handler http.Handler
	service *identity.Service
	db      *sql.DB
	owner   identity.BootstrapResult
	target  identity.WorkspaceID
	secret  string
	csrf    string
	stub    *stubManagedConnections
}

func newManagedConnectionsFixture(t *testing.T) managedConnectionsFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target := seedManagedTarget(t, db, owner.WorkspaceID, "Managed WS")
	source := workspaceemail.ConnectionSummary{
		Configured: true, Provider: "smtp", SenderAddress: "mailer@example.com", SenderName: "Alpha Mail",
		ManagerID: owner.WorkspaceID, ManagerName: "Alpha", Locked: true,
	}
	stub := &stubManagedConnections{view: workspaceemail.ManagedView{
		TargetName:   "Managed WS",
		ReviewToken:  "review-token-1",
		Effective:    source,
		Source:       source,
		AfterApply:   source,
		AfterRemoval: workspaceemail.ConnectionSummary{},
	}}
	return managedConnectionsFixture{
		handler: New(service, "service-secret", "https://app.example", WithManagedConnections(stub)),
		service: service, db: db, owner: owner, target: target,
		secret: session.Secret, csrf: session.CSRFSecret, stub: stub,
	}
}

func (f managedConnectionsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+path, reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f managedConnectionsFixture) connectionsPath() string {
	return fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/%d/connections", f.owner.WorkspaceID, f.target)
}

func TestManagedConnectionsLoadApplyRemove(t *testing.T) {
	f := newManagedConnectionsFixture(t)
	path := f.connectionsPath()

	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("load status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["targetId"] != float64(f.target) || body["targetName"] != "Managed WS" || body["workspaceId"] != float64(f.owner.WorkspaceID) {
		t.Fatalf("load target: %v", body)
	}
	if body["reviewToken"] != "review-token-1" {
		t.Fatalf("reviewToken = %v", body["reviewToken"])
	}
	source, _ := body["source"].(map[string]any)
	if source["configured"] != true || source["senderAddress"] != "mailer@example.com" || source["locked"] != true {
		t.Fatalf("source summary: %v", source)
	}
	if applied, present := body["applied"]; !present || applied != nil {
		t.Fatalf("applied = %v (present %v), want null", applied, present)
	}
	if body["appliedOutdated"] != false || body["deliveryFailed"] != false {
		t.Fatalf("flags: %v", body)
	}

	// Mutation without CSRF is denied and never reaches the service.
	response = f.request(http.MethodPost, path+"/apply", `{"reviewToken":"review-token-1"}`, f.secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("apply without CSRF status = %d: %s", response.Code, response.Body.String())
	}
	if f.stub.applyCalls != 0 {
		t.Fatal("apply without CSRF reached the service")
	}

	response = f.request(http.MethodPost, path+"/apply", `{"reviewToken":"review-token-1"}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("apply status = %d: %s", response.Code, response.Body.String())
	}
	if result := decodeJSON(t, response); result["status"] != "applied" {
		t.Fatalf("apply result: %v", result)
	}
	if f.stub.appliedTok != "review-token-1" {
		t.Fatalf("service saw token %q", f.stub.appliedTok)
	}

	response = f.request(http.MethodPost, path+"/remove", `{"reviewToken":"review-token-1"}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("remove status = %d: %s", response.Code, response.Body.String())
	}
	if result := decodeJSON(t, response); result["status"] != "removed" {
		t.Fatalf("remove result: %v", result)
	}
	if f.stub.removedTok != "review-token-1" {
		t.Fatalf("service saw token %q", f.stub.removedTok)
	}
}

func TestManagedConnectionsErrors(t *testing.T) {
	f := newManagedConnectionsFixture(t)
	path := f.connectionsPath()
	ctx := context.Background()

	// Signed out.
	response := f.request(http.MethodGet, path, "", "", "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d: %s", response.Code, response.Body.String())
	}

	// Malformed target ids are the invalid-target state.
	for _, suffix := range []string{"/abc", "/0", "/-1"} {
		bad := fmt.Sprintf("/workspaces/%d/settings/managed-workspaces%s/connections", f.owner.WorkspaceID, suffix)
		response := f.request(http.MethodGet, bad, "", f.secret, "")
		if response.Code != http.StatusBadRequest || problemCode(t, response) != "invalid-target" {
			t.Fatalf("GET %s status = %d code = %s: %s", bad, response.Code, problemCode(t, response), response.Body.String())
		}
	}

	// Grant revoked for a real managed target: denied, not invalid.
	f.stub.forbidden = true
	response = f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusForbidden || problemCode(t, response) != "managed-connections-denied" {
		t.Fatalf("revoked grant status = %d code = %s: %s", response.Code, problemCode(t, response), response.Body.String())
	}

	// Target not managed here: invalid-target.
	bogus := fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/999999/connections", f.owner.WorkspaceID)
	response = f.request(http.MethodGet, bogus, "", f.secret, "")
	if response.Code != http.StatusForbidden || problemCode(t, response) != "target-invalid" {
		t.Fatalf("bogus target status = %d code = %s: %s", response.Code, problemCode(t, response), response.Body.String())
	}
	f.stub.forbidden = false

	// Member without read access to the managing workspace is denied at the gate.
	viewerID := insertHomeViewer(t, f.db, f.owner.WorkspaceID, "viewer@example.com", nil)
	viewerSession, err := f.service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = f.request(http.MethodGet, path, "", viewerSession.Secret, "")
	if response.Code != http.StatusForbidden || problemCode(t, response) != "managed-connections-denied" {
		t.Fatalf("viewer status = %d code = %s: %s", response.Code, problemCode(t, response), response.Body.String())
	}

	// Stale review token on apply changes nothing.
	f.stub.applyErr = workspaceemail.ErrManagedReviewStale
	response = f.request(http.MethodPost, path+"/apply", `{"reviewToken":"old"}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict || problemCode(t, response) != "connection-stale" {
		t.Fatalf("stale apply status = %d code = %s: %s", response.Code, problemCode(t, response), response.Body.String())
	}

	// No valid fallback on remove is the unavailable state.
	f.stub.removeErr = appmail.ErrNotConfigured
	response = f.request(http.MethodPost, path+"/remove", `{"reviewToken":"review-token-1"}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict || problemCode(t, response) != "connection-unavailable" {
		t.Fatalf("unavailable remove status = %d code = %s: %s", response.Code, problemCode(t, response), response.Body.String())
	}

	// Authority lost mid-review on apply is forbidden-stale guidance.
	f.stub.applyErr = identity.ErrForbidden
	f.stub.forbidden = true
	response = f.request(http.MethodPost, path+"/apply", `{"reviewToken":"review-token-1"}`, f.secret, f.csrf)
	if response.Code != http.StatusForbidden || problemCode(t, response) != "managed-connections-denied" {
		t.Fatalf("forbidden apply status = %d code = %s: %s", response.Code, problemCode(t, response), response.Body.String())
	}
}

func TestManagedConnectionsUnavailableWithoutService(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target := seedManagedTarget(t, db, owner.WorkspaceID, "Managed WS")
	handler := New(service, "service-secret", "https://app.example")
	request := httptest.NewRequest(http.MethodGet, fmt.Sprintf("%s/workspaces/%d/settings/managed-workspaces/%d/connections", prefix, owner.WorkspaceID, target), nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 without a connection service: %s", response.Code, response.Body.String())
	}
}

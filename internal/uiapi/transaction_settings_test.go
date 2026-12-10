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
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type fakeTransactionSettings struct{}

func (fakeTransactionSettings) Categories(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) ([]transactions.Category, error) {
	return nil, nil
}

func (fakeTransactionSettings) ListMethods(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) ([]transactions.Method, error) {
	return nil, nil
}

type transactionSettingsFixture struct {
	handler  http.Handler
	owner    identity.BootstrapResult
	secret   string
	viewer   string
	outsider string
	db       *sql.DB
}

func newTransactionSettingsFixture(t *testing.T, composed bool) transactionSettingsFixture {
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
	if composed {
		opts = append(opts, WithTransactionSettings(fakeTransactionSettings{}))
	}
	return transactionSettingsFixture{
		handler:  New(service, "service-secret", "https://app.example", opts...),
		owner:    owner,
		secret:   sessionFor(owner.UserID),
		viewer:   sessionFor(viewerID),
		outsider: sessionFor(insertUser("outsider@example.com")),
		db:       db,
	}
}

func (f transactionSettingsFixture) request(path, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f transactionSettingsFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/settings/transactions", f.owner.WorkspaceID)
}

func TestTransactionSettingsRead(t *testing.T) {
	fixture := newTransactionSettingsFixture(t, true)
	response := fixture.request(fixture.path(), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("owner transaction settings = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{
		`"workspaceName":"Alpha"`, `"transactionsEnabled":true`,
		`"canReadMethods":true`, `"canCreateMethod":true`, `"canUpdateMethod":true`,
		`"canReadCategories":true`, `"canCreateCategory":true`, `"canUpdateCategory":true`, `"canArchiveCategory":true`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("transaction settings missing %s: %s", want, body)
		}
	}
	if response := fixture.request(fixture.path(), fixture.viewer); response.Code != http.StatusForbidden {
		t.Fatalf("viewer transaction settings = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(), fixture.outsider); response.Code != http.StatusNotFound {
		t.Fatalf("outsider transaction settings = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(), ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out transaction settings = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request("/workspaces/nope/settings/transactions", fixture.secret); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace transaction settings = %d, body=%s", response.Code, response.Body.String())
	}
}
func TestTransactionSettingsUncomposedAndDisabled(t *testing.T) {
	fixture := newTransactionSettingsFixture(t, false)
	if response := fixture.request(fixture.path(), fixture.secret); response.Code != http.StatusNotFound {
		t.Fatalf("uncomposed transaction settings = %d, body=%s", response.Code, response.Body.String())
	}

	fixture = newTransactionSettingsFixture(t, true)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var manager int64
	if err := fixture.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Manager", now).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, fixture.owner.WorkspaceID, manager, now, `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":true},"connections":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, ?)`, fixture.owner.WorkspaceID, "transactions"); err != nil {
		t.Fatal(err)
	}
	response := fixture.request(fixture.path(), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("disabled transaction settings = %d, body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"transactionsEnabled":false`) {
		t.Fatalf("disabled transaction settings body = %s", response.Body.String())
	}
}

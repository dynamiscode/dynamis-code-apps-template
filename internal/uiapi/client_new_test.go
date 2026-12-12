package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type clientNewFixture struct {
	handler       http.Handler
	auth          *identity.Service
	db            *sql.DB
	owner         identity.BootstrapResult
	secret        string
	csrf          string
	viewerSecret  string
	creatorID     identity.UserID
	creatorSecret string
	creatorCSRF   string
}

func newClientNewFixture(t *testing.T) clientNewFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("owner-session: %v", err)
	}
	_ = db
	handler := New(service, "service-secret", "https://app.example",
		WithNewClient(appclients.NewService(db, config.SQLite, service, 50)))
	addMember := func(roleID, email string) (identity.UserID, string, string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, '%s', 1, '%s', '[]', '%s')`, roleID, roleID, map[string]string{
			"client-reader":  `[{"Permission":"clients:read"}]`,
			"client-creator": `[{"Permission":"clients:create"}]`,
		}[roleID]), owner.WorkspaceID); err != nil {
			t.Fatalf("role %s: %v", roleID, err)
		}
		var userID identity.UserID
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, email).Scan(&userID); err != nil {
			t.Fatalf("user %s: %v", email, err)
		}
		ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
		if err != nil {
			t.Fatalf("owner authorize: %v", err)
		}
		if err := service.AddMember(ctx, ownerActor, userID, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID(roleID)); err != nil {
			t.Fatalf("add member %s: %v", roleID, err)
		}
		memberSession, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatalf("member session %s: %v", roleID, err)
		}
		return userID, memberSession.Secret, memberSession.CSRFSecret
	}
	_, viewerSecret, _ := addMember("client-reader", "viewer@example.com")
	creatorID, creatorSecret, creatorCSRF := addMember("client-creator", "creator@example.com") //nolint
	return clientNewFixture{
		handler: handler, auth: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSecret, creatorID: creatorID, creatorSecret: creatorSecret, creatorCSRF: creatorCSRF,
	}
}

func (f clientNewFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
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
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, request)
	return rec
}

func (f clientNewFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/clients/new", f.owner.WorkspaceID)
}

type clientNewProblem struct {
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields"`
}

func TestNewClientContextGatesOnCreate(t *testing.T) {
	f := newClientNewFixture(t)
	ownerActor, err := f.auth.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	fieldSvc := appclients.NewService(f.db, config.SQLite, f.auth, 50)
	if _, err := fieldSvc.DefineField(context.Background(), ownerActor, f.owner.WorkspaceID, appclients.FieldInput{Label: "Source", Type: appclients.FieldTypeText}, identity.AuditContext{}); err != nil {
		t.Fatalf("define field: %v", err)
	}
	ok := f.request(http.MethodGet, f.path(), "", f.secret, "")
	if ok.Code != http.StatusOK {
		t.Fatalf("owner context = %d: %s", ok.Code, ok.Body.String())
	}
	var ctxBody struct {
		WorkspaceID     int64 `json:"workspaceId"`
		CanReadClients  bool  `json:"canReadClients"`
		CanManageFields bool  `json:"canManageFields"`
		Fields          []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
			Type  string `json:"type"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(ok.Body.Bytes(), &ctxBody); err != nil {
		t.Fatal(err)
	}
	if ctxBody.WorkspaceID != int64(f.owner.WorkspaceID) || !ctxBody.CanReadClients || !ctxBody.CanManageFields {
		t.Fatalf("owner context = %+v", ctxBody)
	}
	if len(ctxBody.Fields) != 1 || ctxBody.Fields[0].Label != "Source" || ctxBody.Fields[0].Type != "text" || ctxBody.Fields[0].ID == "" {
		t.Fatalf("owner context fields = %+v", ctxBody.Fields)
	}
	denied := f.request(http.MethodGet, f.path(), "", f.viewerSecret, "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("reader-only context = %d: %s", denied.Code, denied.Body.String())
	}
	var problem clientNewProblem
	if err := json.Unmarshal(denied.Body.Bytes(), &problem); err != nil || problem.Code != "new-client-denied" {
		t.Fatalf("reader-only problem = %+v err=%v", problem, err)
	}
	creatorCtx := f.request(http.MethodGet, f.path(), "", f.creatorSecret, "")
	if creatorCtx.Code != http.StatusOK {
		t.Fatalf("creator-only context = %d: %s", creatorCtx.Code, creatorCtx.Body.String())
	}
	var creatorCtxBody struct {
		Fields []struct {
			Label string `json:"label"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(creatorCtx.Body.Bytes(), &creatorCtxBody); err != nil || len(creatorCtxBody.Fields) != 0 {
		t.Fatalf("creator-only fields = %+v err=%v", creatorCtxBody, err)
	}
	if anon := f.request(http.MethodGet, f.path(), "", "", ""); anon.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out context = %d", anon.Code)
	}
}

func TestCreateClientValidationAndPersistence(t *testing.T) {
	f := newClientNewFixture(t)
	blank := f.request(http.MethodPost, f.path(), `{"displayName":"  "}`, f.secret, f.csrf)
	if blank.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank create = %d: %s", blank.Code, blank.Body.String())
	}
	var problem clientNewProblem
	if err := json.Unmarshal(blank.Body.Bytes(), &problem); err != nil || problem.Fields["displayName"] == "" {
		t.Fatalf("blank problem = %+v err=%v", problem, err)
	}
	badEmail := f.request(http.MethodPost, f.path(), `{"displayName":"Ada","email":"Ada <ada@example.com>"}`, f.secret, f.csrf)
	if badEmail.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad email create = %d: %s", badEmail.Code, badEmail.Body.String())
	}
	if err := json.Unmarshal(badEmail.Body.Bytes(), &problem); err != nil || problem.Fields["email"] == "" {
		t.Fatalf("bad email problem = %+v err=%v", problem, err)
	}
	created := f.request(http.MethodPost, f.path(),
		`{"displayName":" Ada Lovelace ","email":"ada@example.com","phone":"123","notes":"hi"}`, f.secret, f.csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", created.Code, created.Body.String())
	}
	var result struct {
		Client struct {
			ID                string `json:"id"`
			DisplayName       string `json:"displayName"`
			Email             string `json:"email"`
			PossibleDuplicate bool   `json:"possibleDuplicate"`
		} `json:"client"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Client.ID == "" || result.Client.DisplayName != "Ada Lovelace" || result.Client.Email != "ada@example.com" {
		t.Fatalf("created client = %+v", result.Client)
	}
	viewer := f.request(http.MethodPost, f.path(), `{"displayName":"Blocked"}`, f.viewerSecret, "x")
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("reader-only create = %d: %s", viewer.Code, viewer.Body.String())
	}
	noCSRF := f.request(http.MethodPost, f.path(), `{"displayName":"NoCSRF"}`, f.secret, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("no-csrf create = %d", noCSRF.Code)
	}
}

func TestCreateClientWriteOnlyConcealsID(t *testing.T) {
	f := newClientNewFixture(t)
	created := f.request(http.MethodPost, f.path(), `{"displayName":"Hidden client"}`, f.creatorSecret, f.creatorCSRF)
	if created.Code != http.StatusCreated {
		t.Fatalf("write-only create = %d: %s", created.Code, created.Body.String())
	}
	var result struct {
		Client struct {
			ID string `json:"id"`
		} `json:"client"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Client.ID != "" {
		t.Fatalf("write-only client id = %q, want concealed empty", result.Client.ID)
	}
}

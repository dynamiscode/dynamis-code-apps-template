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
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type engagementNewFixture struct {
	handler      http.Handler
	auth         *identity.Service
	db           *sql.DB
	eng          *engagement.Service
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	viewerSecret string
	viewerCSRF   string
	client       appclients.Client
	openStage    engagement.Stage
	wonStage     engagement.Stage
}

func newEngagementNewFixture(t *testing.T) engagementNewFixture {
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
	eng := engagement.NewService(db, config.SQLite, service)
	clientsSvc := appclients.NewService(db, config.SQLite, service, 50)
	handler := NewWithEngagement(service, eng, "service-secret", "https://app.example",
		WithNewEngagement(eng, clientsSvc))

	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "engagements:create")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	openStage, err := eng.CreateStage(ctx, ownerActor, owner.WorkspaceID, engagement.StageInput{Name: "Intake open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("seed open stage: %v", err)
	}
	wonStage, err := eng.CreateStage(ctx, ownerActor, owner.WorkspaceID, engagement.StageInput{Name: "Won", Kind: "won"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("seed won stage: %v", err)
	}
	clientActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatalf("owner client authorize: %v", err)
	}
	client, err := clientsSvc.Create(ctx, clientActor, owner.WorkspaceID, appclients.Input{DisplayName: "Ada Lovelace"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("seed client: %v", err)
	}

	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'eng-reader', 1, 'eng-reader', '[]', '[{"Permission":"engagements:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatalf("role: %v", err)
	}
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('viewer@example.com', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&viewerID); err != nil {
		t.Fatalf("viewer user: %v", err)
	}
	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("inviter: %v", err)
	}
	if err := service.AddMember(ctx, inviter, viewerID, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("eng-reader")); err != nil {
		t.Fatalf("add viewer: %v", err)
	}
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("viewer session: %v", err)
	}
	return engagementNewFixture{
		handler: handler, auth: service, db: db, eng: eng, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSession.Secret, viewerCSRF: viewerSession.CSRFSecret,
		client: client, openStage: openStage, wonStage: wonStage,
	}
}

func (f engagementNewFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f engagementNewFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/engagements/new", f.owner.WorkspaceID)
}

type engagementNewProblem struct {
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields"`
}

type engagementNewContextBody struct {
	WorkspaceID     int64 `json:"workspaceId"`
	CanManageFields bool  `json:"canManageFields"`
	InvalidClient   bool  `json:"invalidClient"`
	SelectedClient  *struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	} `json:"selectedClient"`
	Stages []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"stages"`
	Clients []struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	} `json:"clients"`
	Total int `json:"total"`
	Page  int `json:"page"`
}

func TestNewEngagementContextGatesAndFacts(t *testing.T) {
	f := newEngagementNewFixture(t)
	ok := f.request(http.MethodGet, f.path()+"?client="+f.client.ID.String(), "", f.secret, "")
	if ok.Code != http.StatusOK {
		t.Fatalf("owner context = %d: %s", ok.Code, ok.Body.String())
	}
	var body engagementNewContextBody
	if err := json.Unmarshal(ok.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.WorkspaceID != int64(f.owner.WorkspaceID) || !body.CanManageFields || body.InvalidClient {
		t.Fatalf("owner context = %+v", body)
	}
	if body.SelectedClient == nil || body.SelectedClient.ID != f.client.ID.String() || body.SelectedClient.DisplayName != "Ada Lovelace" {
		t.Fatalf("selected client = %+v", body.SelectedClient)
	}
	foundOpen, foundWon := false, false
	for _, stage := range body.Stages {
		if stage.ID == f.openStage.ID.String() {
			foundOpen = true
		}
		if stage.ID == f.wonStage.ID.String() {
			foundWon = true
		}
	}
	if !foundOpen || foundWon {
		t.Fatalf("stages = %+v, want open only present, won absent", body.Stages)
	}
	if len(body.Clients) != 1 || body.Clients[0].ID != f.client.ID.String() || body.Total != 1 {
		t.Fatalf("clients = %+v total=%d", body.Clients, body.Total)
	}

	badSelected := f.request(http.MethodGet, f.path()+"?client=not-a-client", "", f.secret, "")
	if badSelected.Code != http.StatusOK {
		t.Fatalf("bad selected context = %d: %s", badSelected.Code, badSelected.Body.String())
	}
	var badBody engagementNewContextBody
	if err := json.Unmarshal(badSelected.Body.Bytes(), &badBody); err != nil {
		t.Fatal(err)
	}
	if !badBody.InvalidClient || badBody.SelectedClient != nil {
		t.Fatalf("bad selected context = %+v", badBody)
	}

	denied := f.request(http.MethodGet, f.path(), "", f.viewerSecret, "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("reader-only context = %d: %s", denied.Code, denied.Body.String())
	}
	var problem engagementNewProblem
	if err := json.Unmarshal(denied.Body.Bytes(), &problem); err != nil || problem.Code != "new-engagement-denied" {
		t.Fatalf("reader-only problem = %+v err=%v", problem, err)
	}
	if anon := f.request(http.MethodGet, f.path(), "", "", ""); anon.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out context = %d", anon.Code)
	}
	badPage := f.request(http.MethodGet, f.path()+"?page=0", "", f.secret, "")
	if badPage.Code != http.StatusBadRequest {
		t.Fatalf("bad page context = %d: %s", badPage.Code, badPage.Body.String())
	}
}

func TestNewEngagementContextNoOpenStage(t *testing.T) {
	f := newEngagementNewFixture(t)
	ctx := context.Background()
	ownerActor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "engagement_stages:update")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	stages, err := f.eng.ListStages(ctx, ownerActor, f.owner.WorkspaceID)
	if err != nil {
		t.Fatalf("list stages: %v", err)
	}
	for _, stage := range stages {
		if stage.Kind == "open" && !stage.Archived {
			if err := f.eng.ArchiveStage(ctx, ownerActor, f.owner.WorkspaceID, stage.ID, identity.AuditContext{}); err != nil {
				t.Fatalf("archive stage %s: %v", stage.ID, err)
			}
		}
	}
	ok := f.request(http.MethodGet, f.path(), "", f.secret, "")
	if ok.Code != http.StatusOK {
		t.Fatalf("no-open-stage context = %d: %s", ok.Code, ok.Body.String())
	}
	var body engagementNewContextBody
	if err := json.Unmarshal(ok.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Stages) != 0 {
		t.Fatalf("stages = %+v, want none open", body.Stages)
	}
}

func TestCreateNewEngagementValidationAndPersistence(t *testing.T) {
	f := newEngagementNewFixture(t)
	cases := []struct {
		name  string
		body  string
		field string
	}{
		{"blank name", fmt.Sprintf(`{"name":"  ","clientId":%q,"stageId":%q}`, f.client.ID.String(), f.openStage.ID.String()), "name"},
		{"no client", fmt.Sprintf(`{"name":"Tax 2026","clientId":"","stageId":%q}`, f.openStage.ID.String()), "client"},
		{"unknown client", fmt.Sprintf(`{"name":"Tax 2026","clientId":"bad","stageId":%q}`, f.openStage.ID.String()), "client"},
		{"won stage", fmt.Sprintf(`{"name":"Tax 2026","clientId":%q,"stageId":%q}`, f.client.ID.String(), f.wonStage.ID.String()), "stage"},
		{"no stage", fmt.Sprintf(`{"name":"Tax 2026","clientId":%q,"stageId":""}`, f.client.ID.String()), "stage"},
		{"long notes", fmt.Sprintf(`{"name":"Tax 2026","clientId":%q,"stageId":%q,"notes":%q}`, f.client.ID.String(), f.openStage.ID.String(), strings.Repeat("x", 5001)), "notes"},
	}
	for _, tc := range cases {
		rec := f.request(http.MethodPost, f.path(), tc.body, f.secret, f.csrf)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s create = %d: %s", tc.name, rec.Code, rec.Body.String())
		}
		var problem engagementNewProblem
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || problem.Fields[tc.field] == "" {
			t.Fatalf("%s problem = %+v err=%v", tc.name, problem, err)
		}
	}

	created := f.request(http.MethodPost, f.path(),
		fmt.Sprintf(`{"name":" Tax 2026 ","clientId":%q,"stageId":%q,"notes":"file by Friday"}`, f.client.ID.String(), f.openStage.ID.String()),
		f.secret, f.csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", created.Code, created.Body.String())
	}
	var result struct {
		Engagement struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Notes string `json:"notes"`
		} `json:"engagement"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Engagement.ID == "" || result.Engagement.Name != "Tax 2026" || result.Engagement.Notes != "file by Friday" {
		t.Fatalf("created engagement = %+v", result.Engagement)
	}
	ownerActor, err := f.auth.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, "engagements:read")
	if err != nil {
		t.Fatalf("owner read authorize: %v", err)
	}
	persisted, err := f.eng.Get(context.Background(), ownerActor, f.owner.WorkspaceID, engagement.ParseID(result.Engagement.ID))
	if err != nil {
		t.Fatalf("persisted get: %v", err)
	}
	if persisted.Name != "Tax 2026" || persisted.Notes != "file by Friday" || persisted.ClientID != f.client.ID || persisted.StageID != f.openStage.ID {
		t.Fatalf("persisted = %+v", persisted)
	}

	viewer := f.request(http.MethodPost, f.path(),
		fmt.Sprintf(`{"name":"Blocked","clientId":%q,"stageId":%q}`, f.client.ID.String(), f.openStage.ID.String()),
		f.viewerSecret, f.viewerCSRF)
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("reader-only create = %d: %s", viewer.Code, viewer.Body.String())
	}
	noCSRF := f.request(http.MethodPost, f.path(), `{"name":"NoCSRF"}`, f.secret, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("no-csrf create = %d", noCSRF.Code)
	}
}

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

type engagementBoardFixture struct {
	handler      http.Handler
	auth         *identity.Service
	db           *sql.DB
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	viewerSecret string
	engagements  *engagement.Service
	clientID     appclients.ClientID
	openStage    engagement.StageID
	emptyStage   engagement.StageID
	wonStage     engagement.StageID
	item         engagement.ID
}

func newEngagementBoardFixture(t *testing.T) engagementBoardFixture {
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
	engagements := engagement.NewService(db, config.SQLite, service)
	handler := NewWithEngagement(service, engagements, "service-secret", "https://app.example")
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'board-reader', 1, 'Board reader', '[]', '[{"Permission":"engagements:read"},{"Permission":"engagement_stages:read"},{"Permission":"clients:read"}]') RETURNING id`, owner.WorkspaceID).Scan(new(string)); err != nil {
		t.Fatalf("reader role: %v", err)
	}
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "viewer@example.com").Scan(&viewerID); err != nil {
		t.Fatalf("viewer user: %v", err)
	}
	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	if err := service.AddMember(ctx, ownerActor, viewerID, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("board-reader")); err != nil {
		t.Fatalf("add viewer: %v", err)
	}
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("viewer session: %v", err)
	}
	writeActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatalf("writer authorize: %v", err)
	}
	adminActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatalf("admin authorize: %v", err)
	}
	client, err := appclients.NewService(db, config.SQLite, service, 50).Create(ctx, writeActor, owner.WorkspaceID, appclients.Input{DisplayName: "Board client"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	mkStage := func(name, kind string) engagement.StageID {
		t.Helper()
		stage, err := engagements.CreateStage(ctx, adminActor, owner.WorkspaceID, engagement.StageInput{Name: name, Kind: kind}, identity.AuditContext{})
		if err != nil {
			t.Fatalf("create stage %s: %v", name, err)
		}
		return stage.ID
	}
	openStage := mkStage("Board open", "open")
	emptyStage := mkStage("Board empty", "open")
	wonStage := mkStage("Board won", "won")
	item, err := engagements.Create(ctx, writeActor, owner.WorkspaceID, engagement.Input{Name: "Board item", ClientID: client.ID, StageID: openStage}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create engagement: %v", err)
	}
	return engagementBoardFixture{
		handler: handler, auth: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSession.Secret, engagements: engagements,
		clientID: client.ID, openStage: openStage, emptyStage: emptyStage, wonStage: wonStage, item: item.ID,
	}
}

func (f engagementBoardFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f engagementBoardFixture) boardPath(query string) string {
	return fmt.Sprintf("/workspaces/%d/engagements/board%s", f.owner.WorkspaceID, query)
}

type boardResponse struct {
	WorkspaceID int64 `json:"workspaceId"`
	Kind        string
	Columns     []struct {
		Stage struct {
			ID       string `json:"id"`
			Name     string
			Kind     string
			Archived bool
		}
		Engagements []struct {
			ID         string `json:"id"`
			Name       string
			ClientID   string `json:"clientId"`
			ClientName string `json:"clientName"`
			StageID    string `json:"stageId"`
			CanUpdate  bool   `json:"canUpdate"`
		} `json:"engagements"`
		Total int
	} `json:"columns"`
	MoveTargets []struct {
		ID   string `json:"id"`
		Name string
	} `json:"moveTargets"`
}

func boardProblemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem decode: %v (%s)", err, rec.Body.String())
	}
	return problem.Code
}

func TestEngagementBoardGroupsByStageKind(t *testing.T) {
	f := newEngagementBoardFixture(t)
	rec := f.request(http.MethodGet, f.boardPath(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("board: %d %s", rec.Code, rec.Body.String())
	}
	var board boardResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil {
		t.Fatal(err)
	}
	if board.Kind != "open" || len(board.Columns) != 2 {
		t.Fatalf("default kind columns: %+v", board)
	}
	byStage := map[string]int{}
	for _, column := range board.Columns {
		byStage[column.Stage.ID] = len(column.Engagements)
		if column.Stage.Name == "Board empty" && (column.Total != 0 || len(column.Engagements) != 0) {
			t.Fatalf("empty stage column not honest: %+v", column)
		}
		for _, item := range column.Engagements {
			if item.Name != "Board item" || item.ClientName != "Board client" || !item.CanUpdate {
				t.Fatalf("owner item: %+v", item)
			}
		}
	}
	if byStage[f.openStage.String()] != 1 || byStage[f.emptyStage.String()] != 0 {
		t.Fatalf("grouping: %v", byStage)
	}
	if len(board.MoveTargets) != 3 {
		t.Fatalf("move targets: %+v", board.MoveTargets)
	}
	won := f.request(http.MethodGet, f.boardPath("?kind=won"), "", f.secret, "")
	if won.Code != http.StatusOK || !strings.Contains(won.Body.String(), f.wonStage.String()) || strings.Contains(won.Body.String(), `"name":"Board item"`) {
		t.Fatalf("won board: %d %s", won.Code, won.Body.String())
	}
	invalid := f.request(http.MethodGet, f.boardPath("?kind=invalid"), "", f.secret, "")
	if invalid.Code != http.StatusBadRequest || boardProblemCode(t, invalid) != "invalid-engagement-board-query" {
		t.Fatalf("invalid kind: %d %s", invalid.Code, invalid.Body.String())
	}
	viewer := f.request(http.MethodGet, f.boardPath(""), "", f.viewerSecret, "")
	if viewer.Code != http.StatusOK {
		t.Fatalf("viewer board: %d %s", viewer.Code, viewer.Body.String())
	}
	var viewerBoard boardResponse
	if err := json.Unmarshal(viewer.Body.Bytes(), &viewerBoard); err != nil {
		t.Fatal(err)
	}
	for _, column := range viewerBoard.Columns {
		for _, item := range column.Engagements {
			if item.CanUpdate {
				t.Fatalf("viewer offered update fact: %+v", item)
			}
		}
	}
}

func TestEngagementBoardMovePersistsAndRejectsStaleAndViewer(t *testing.T) {
	f := newEngagementBoardFixture(t)
	ctx := context.Background()
	current := f.ownerStageOf(t, ctx)
	movePath := fmt.Sprintf("/workspaces/%d/engagements/board/move", f.owner.WorkspaceID)
	body := func(expected engagement.StageID) string {
		return fmt.Sprintf(`{"engagementId":%q,"stageId":%q,"expectedStageId":%q}`, f.item.String(), f.wonStage.String(), expected.String())
	}
	viewerMove := f.request(http.MethodPost, movePath, body(current), f.viewerSecret, "viewer-csrf")
	if viewerMove.Code != http.StatusForbidden {
		t.Fatalf("viewer move: %d %s", viewerMove.Code, viewerMove.Body.String())
	}
	noCSRF := f.request(http.MethodPost, movePath, body(current), f.secret, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("move without csrf: %d", noCSRF.Code)
	}
	moved := f.request(http.MethodPost, movePath, body(current), f.secret, f.csrf)
	if moved.Code != http.StatusOK {
		t.Fatalf("owner move: %d %s", moved.Code, moved.Body.String())
	}
	if got := f.ownerStageOf(t, ctx); got != f.wonStage {
		t.Fatalf("stage after move: %v want %v", got, f.wonStage)
	}
	stale := f.request(http.MethodPost, movePath, body(current), f.secret, f.csrf)
	if stale.Code != http.StatusConflict || boardProblemCode(t, stale) != "engagement-board-stale" {
		t.Fatalf("stale move: %d %s", stale.Code, stale.Body.String())
	}
	if got := f.ownerStageOf(t, ctx); got != f.wonStage {
		t.Fatalf("stage after stale move: %v", got)
	}
}

func (f engagementBoardFixture) ownerStageOf(t *testing.T, ctx context.Context) engagement.StageID {
	t.Helper()
	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	item, err := f.engagements.Get(ctx, actor, f.owner.WorkspaceID, f.item)
	if err != nil {
		t.Fatal(err)
	}
	return item.StageID
}

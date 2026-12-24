package uiapi

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"

	"modernc.org/sqlite"
)

type engagementsListFixture struct {
	handler    http.Handler
	service    *identity.Service
	eng        *engagement.Service
	clients    *clients.Service
	owner      identity.BootstrapResult
	secret     string
	csrf       string
	viewer     string
	viewerCSRF string
	outsider   string
	stage1     engagement.Stage
	stage2     engagement.Stage
	alpha      engagement.Engagement
	beta       engagement.Engagement
}

func newEngagementsListFixture(t *testing.T) engagementsListFixture {
	t.Helper()
	service, db := testIdentity(t)
	return newEngagementsListFixtureOn(t, service, db)
}

func newEngagementsListFixtureOn(t *testing.T, service *identity.Service, db *sql.DB) engagementsListFixture {
	t.Helper()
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
	sessionFor := func(userID identity.UserID) identity.NewSession {
		t.Helper()
		session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	eng := engagement.NewService(db, config.SQLite, service)
	clientSvc := clients.NewService(db, config.SQLite, service, 10)
	handler := New(service, "service-secret", "https://app.example", WithEngagementsList(eng))

	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "engagements:create")
	if err != nil {
		t.Fatal(err)
	}
	s1, err := eng.CreateStage(ctx, ownerActor, owner.WorkspaceID, engagement.StageInput{Name: "Intake", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := eng.CreateStage(ctx, ownerActor, owner.WorkspaceID, engagement.StageInput{Name: "Proposal", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	acme, err := clientSvc.Create(ctx, ownerActor, owner.WorkspaceID, clients.Input{DisplayName: "Acme Corp"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	betaClient, err := clientSvc.Create(ctx, ownerActor, owner.WorkspaceID, clients.Input{DisplayName: "Beta LLC"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := eng.Create(ctx, ownerActor, owner.WorkspaceID, engagement.Input{Name: "Alpha", ClientID: acme.ID, StageID: s1.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.SetAssignee(ctx, ownerActor, owner.WorkspaceID, alpha.ID, owner.UserID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	beta, err := eng.Create(ctx, ownerActor, owner.WorkspaceID, engagement.Input{Name: "Beta work", ClientID: betaClient.ID, StageID: s2.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 3; i <= 26; i++ {
		if _, err := eng.Create(ctx, ownerActor, owner.WorkspaceID, engagement.Input{Name: fmt.Sprintf("E%02d", i), ClientID: acme.ID, StageID: s1.ID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}

	viewerID := insertUser("viewer@example.com")
	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "engagement-reader", Grants: []identity.RoleGrant{
		{Permission: "clients:read"}, {Permission: "engagements:read"}, {Permission: "engagement_stages:read"}, {Permission: "members:read"},
	}}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, inviter, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, inviter, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	writer, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, writer)
	if err != nil {
		t.Fatal(err)
	}
	var viewerRoleID identity.WorkspaceRoleID
	for _, candidate := range roles {
		if candidate.Name == "engagement-reader" {
			viewerRoleID = candidate.ID
		}
	}
	if viewerRoleID == "" {
		t.Fatal("viewer role not found")
	}
	if err := service.AddMember(ctx, writer, viewerID, identity.Member, identity.AuditContext{}, viewerRoleID); err != nil {
		t.Fatal(err)
	}
	ownerSession := sessionFor(owner.UserID)
	viewerSession := sessionFor(viewerID)
	return engagementsListFixture{
		handler: handler, service: service, eng: eng, clients: clientSvc, owner: owner,
		secret: ownerSession.Secret, csrf: ownerSession.CSRFSecret,
		viewer: viewerSession.Secret, viewerCSRF: viewerSession.CSRFSecret,
		outsider: sessionFor(insertUser("outsider@example.com")).Secret,
		stage1:   s1, stage2: s2, alpha: alpha, beta: beta,
	}
}

func (f engagementsListFixture) request(method, suffix, body, secret, csrf string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, prefix+f.path(suffix), strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://app.example")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f engagementsListFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/engagements%s", f.owner.WorkspaceID, suffix)
}

type engagementListCtxJSON struct {
	WorkspaceID   int64 `json:"workspaceId"`
	Total         int   `json:"total"`
	TotalAll      int   `json:"totalAll"`
	Page          int   `json:"page"`
	Limit         int   `json:"limit"`
	CanCreate     bool  `json:"canCreate"`
	CanReadStages bool  `json:"canReadStages"`
	Selectable    bool  `json:"selectable"`
	Engagements   []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		ClientID   string `json:"clientId"`
		ClientName string `json:"clientName"`
		StageID    string `json:"stageId"`
		AssigneeID string `json:"assigneeId"`
		CanUpdate  bool   `json:"canUpdate"`
	} `json:"engagements"`
	Stages []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		Archived bool   `json:"archived"`
	} `json:"stages"`
	Members []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"members"`
	Facets map[string][]facetCountJSON `json:"facets"`
}

func facetSumOf(entries []facetCountJSON) int {
	total := 0
	for _, entry := range entries {
		total += entry.Count
	}
	return total
}

func facetCountOf(entries []facetCountJSON, value string) int {
	for _, entry := range entries {
		if entry.Value == value {
			return entry.Count
		}
	}
	return 0
}

func (f engagementsListFixture) get(t *testing.T, suffix, secret string) engagementListCtxJSON {
	t.Helper()
	rec := f.request(http.MethodGet, suffix, "", secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", suffix, rec.Code, rec.Body.String())
	}
	var out engagementListCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEngagementsListConditionalCreateControl(t *testing.T) {
	f := newClientsListFixture(t)
	var memberID int64
	if err := f.db.QueryRow(`SELECT m.id FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = ? AND m.workspace_id = ?`, "viewer@example.com", f.owner.WorkspaceID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'eng-create', 1, 'Engagement create', '[]', '[{"Permission":"clients:read"},{"Permission":"engagement_stages:read"},{"Permission":"engagements:read"},{"Permission":"engagements:create","Conditions":["assigned_to_current_member"]}]')`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'eng-create')`, f.owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	svc := engagement.NewService(f.db, config.SQLite, f.service)
	f.handler = New(f.service, "service-secret", "https://app.example", WithEngagementsList(svc))
	path := fmt.Sprintf("/workspaces/%d/engagements", f.owner.WorkspaceID)
	for _, tc := range []struct {
		secret string
		want   bool
	}{{f.viewer, false}, {f.secret, true}} {
		rec := f.request(path, tc.secret)
		var got engagementListCtxJSON
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.CanCreate != tc.want {
			t.Fatalf("create control want %v: %d %s", tc.want, rec.Code, rec.Body.String())
		}
	}
	rec := f.request(path, f.outsider)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("outsider response: %d %s", rec.Code, rec.Body.String())
	}
	ctx := context.Background()
	viewer, err := f.service.AuthenticateSessionForWorkspace(ctx, f.viewer, f.owner.WorkspaceID, "engagements:read")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, viewer, f.owner.WorkspaceID, engagement.Input{Name: "Denied"}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("conditional create: %v", err)
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM engagements WHERE workspace_id = ?`, f.owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("denied create persisted %d engagements: %v", count, err)
	}
}

func TestEngagementsListScopedFacets(t *testing.T) {
	testEngagementsListScopedFacets(t, newClientsListFixture(t), config.SQLite)
}

func testEngagementsListScopedFacets(t *testing.T, f clientsListFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	svc := engagement.NewService(f.db, driver, f.service)
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	client, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	stage1, err := svc.CreateStage(ctx, actor, f.owner.WorkspaceID, engagement.StageInput{Name: "Visible stage", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	stage2, err := svc.CreateStage(ctx, actor, f.owner.WorkspaceID, engagement.StageInput{Name: "Hidden stage", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	visible, err := svc.Create(ctx, actor, f.owner.WorkspaceID, engagement.Input{Name: "Visible engagement", ClientID: client.ID, StageID: stage1.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := svc.Create(ctx, actor, f.owner.WorkspaceID, engagement.Input{Name: "Hidden engagement", ClientID: client.ID, StageID: stage2.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var userID, memberID int64
	if err := f.db.QueryRow(database.Rebind(driver, `SELECT u.id, m.id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = ? AND m.workspace_id = ?`), "viewer@example.com", f.owner.WorkspaceID).Scan(&userID, &memberID); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAssignee(ctx, actor, f.owner.WorkspaceID, visible.ID, identity.UserID(userID), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'eng-scope', 1, 'Engagement scope', '[]', '[{"Permission":"clients:read"},{"Permission":"engagement_stages:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"engagements:update","Conditions":["assigned_to_current_member"]}]')`), f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(database.Rebind(driver, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, 'eng-scope')`), f.owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	f.handler = New(f.service, "service-secret", "https://app.example", WithEngagementsList(svc))
	rec := f.request(fmt.Sprintf("/workspaces/%d/engagements?stage=%s", f.owner.WorkspaceID, stage2.ID.String()), f.viewer)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped list: %d %s", rec.Code, rec.Body.String())
	}
	var got engagementListCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 0 || got.TotalAll != 1 || facetCountOf(got.Facets["stage"], stage1.ID.String()) != 1 || facetCountOf(got.Facets["stage"], stage2.ID.String()) != 0 || strings.Contains(rec.Body.String(), "Hidden engagement") {
		t.Fatalf("scoped filtered list = %s", rec.Body.String())
	}
	if _, ok := got.Facets["assignee"]; ok {
		t.Fatalf("assignee facets exposed without members:read: %s", rec.Body.String())
	}
	for _, sort := range []string{"", "&sort=name&direction=desc"} {
		rec := f.request(fmt.Sprintf("/workspaces/%d/engagements?stage=%s%s", f.owner.WorkspaceID, stage1.ID.String(), sort), f.viewer)
		if rec.Code != http.StatusOK {
			t.Fatalf("scoped visible stage: %d %s", rec.Code, rec.Body.String())
		}
		var visiblePage engagementListCtxJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &visiblePage); err != nil {
			t.Fatal(err)
		}
		if visiblePage.Total != 1 || len(visiblePage.Engagements) != 1 || visiblePage.Engagements[0].ID != visible.ID.String() || !visiblePage.Engagements[0].CanUpdate || strings.Contains(rec.Body.String(), "Hidden engagement") {
			t.Fatalf("scoped visible stage = %s", rec.Body.String())
		}
	}
	session, err := f.service.CreateSession(ctx, identity.UserID(userID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	bulk := engagementsListFixture{handler: f.handler, owner: f.owner}
	move := func(ids ...string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]any{"engagementIds": ids, "stageId": stage2.ID.String(), "confirm": true})
		if err != nil {
			t.Fatal(err)
		}
		return bulk.request(http.MethodPost, "/bulk-move", string(body), session.Secret, session.CSRFSecret)
	}
	if rec := move(visible.ID.String(), hidden.ID.String()); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("mixed authorized and unauthorized move: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(fmt.Sprintf("/workspaces/%d/engagements", f.owner.WorkspaceID), f.secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner list: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	stages := make(map[string]string)
	for _, item := range got.Engagements {
		stages[item.ID] = item.StageID
	}
	if stages[visible.ID.String()] != stage1.ID.String() || stages[hidden.ID.String()] != stage2.ID.String() {
		t.Fatalf("denied move changed records: %s", rec.Body.String())
	}
	if rec := move(visible.ID.String()); rec.Code != http.StatusOK {
		t.Fatalf("authorized scoped move: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(fmt.Sprintf("/workspaces/%d/engagements", f.owner.WorkspaceID), f.secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner list after move: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	clear(stages)
	for _, item := range got.Engagements {
		stages[item.ID] = item.StageID
	}
	if stages[visible.ID.String()] != stage2.ID.String() || stages[hidden.ID.String()] != stage2.ID.String() {
		t.Fatalf("authorized move did not persist: %s", rec.Body.String())
	}
}

func TestEngagementsListSearchFilterSortPage(t *testing.T) {
	f := newEngagementsListFixture(t)

	got := f.get(t, "", f.secret)
	if got.Total != 26 || got.TotalAll != 26 || got.Page != 1 || got.Limit != 25 || len(got.Engagements) != 25 {
		t.Fatalf("default = %+v", got)
	}
	if !got.CanCreate || !got.CanReadStages || !got.Selectable {
		t.Fatalf("facts = %+v", got)
	}
	// Facets over the full filtered set: stage1 holds Alpha + E03..E26 (25),
	// stage2 holds Beta (1); Alpha is the only owner-assigned row.
	if facetCountOf(got.Facets["stage"], f.stage1.ID.String()) != 25 || facetCountOf(got.Facets["stage"], f.stage2.ID.String()) != 1 || facetSumOf(got.Facets["stage"]) != 26 {
		t.Fatalf("stage facets = %+v", got.Facets["stage"])
	}
	if facetCountOf(got.Facets["assignee"], "unassigned") != 25 || facetCountOf(got.Facets["assignee"], f.owner.UserID.String()) != 1 || facetSumOf(got.Facets["assignee"]) != 26 {
		t.Fatalf("assignee facets = %+v", got.Facets["assignee"])
	}
	if len(got.Stages) != 2 || got.Stages[0].ID != f.stage1.ID.String() || got.Stages[1].Name != "Proposal" {
		t.Fatalf("stages = %+v", got.Stages)
	}
	foundOwner := false
	for _, m := range got.Members {
		if m.Email == "owner@example.com" && m.ID == f.owner.UserID.String() {
			foundOwner = true
		}
	}
	if !foundOwner {
		t.Fatalf("members = %+v", got.Members)
	}
	// Default order is newest first; page 2 holds the oldest (Alpha).
	page2 := f.get(t, "?page=2", f.secret)
	if len(page2.Engagements) != 1 || page2.Engagements[0].Name != "Alpha" || !page2.Engagements[0].CanUpdate {
		t.Fatalf("page2 = %+v", page2.Engagements)
	}
	if page2.Engagements[0].AssigneeID != f.owner.UserID.String() || page2.Engagements[0].StageID != f.stage1.ID.String() || page2.Engagements[0].ClientName != "Acme Corp" {
		t.Fatalf("alpha item = %+v", page2.Engagements[0])
	}

	if got := f.get(t, "?q=alpha", f.secret); got.Total != 1 || got.Engagements[0].Name != "Alpha" {
		t.Fatalf("search name = %+v", got)
	}
	if got := f.get(t, "?q=beta", f.secret); got.Total != 1 || got.Engagements[0].ClientName != "Beta LLC" {
		t.Fatalf("search client = %+v", got)
	}
	if got := f.get(t, "?stage="+f.stage2.ID.String(), f.secret); got.Total != 1 || got.Engagements[0].Name != "Beta work" {
		t.Fatalf("stage filter = %+v", got)
	}
	// Exclude-self: stage facets still sum to the unfiltered total (26)
	// while assignee facets keep the stage filter (sum to Total = 1).
	stageFiltered := f.get(t, "?stage="+f.stage2.ID.String(), f.secret)
	if facetSumOf(stageFiltered.Facets["stage"]) != 26 || facetSumOf(stageFiltered.Facets["assignee"]) != stageFiltered.Total {
		t.Fatalf("filtered facets = %+v", stageFiltered.Facets)
	}
	if got := f.get(t, "?assignee=unassigned", f.secret); got.Total != 25 {
		t.Fatalf("unassigned = %d", got.Total)
	}
	if got := f.get(t, "?assignee="+f.owner.UserID.String(), f.secret); got.Total != 1 || got.Engagements[0].Name != "Alpha" {
		t.Fatalf("assignee filter = %+v", got)
	}
	if got := f.get(t, "?sort=name&direction=asc", f.secret); len(got.Engagements) == 0 || got.Engagements[0].Name != "Alpha" || got.Engagements[1].Name != "Beta work" {
		t.Fatalf("sort name asc = %+v", got.Engagements[:2])
	}
	if got := f.get(t, "?sort=name&direction=desc", f.secret); got.Engagements[0].Name != "E26" {
		t.Fatalf("sort name desc first = %q", got.Engagements[0].Name)
	}
	// Filtered-empty keeps totalAll so the UI can tell empty from no-matches.
	if got := f.get(t, "?q=no-such-thing", f.secret); got.Total != 0 || got.TotalAll != 26 {
		t.Fatalf("no matches = %+v", got)
	}

	for _, q := range []string{
		"?bogus=1", "?sort=nope&direction=asc", "?direction=asc", "?sort=name&direction=up",
		"?page=0", "?page=abc", "?page=1&page=2", "?stage=garbage", "?assignee=garbage",
		"?q=" + strings.Repeat("a", 201),
	} {
		rec := f.request(http.MethodGet, q, "", f.secret, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Alpha") {
			t.Fatalf("%s leaked engagement data", q)
		}
	}

	// Read-only member sees the list but no create/select/update facts.
	got = f.get(t, "", f.viewer)
	if got.Total != 26 || got.CanCreate || got.Selectable {
		t.Fatalf("viewer = %+v", got)
	}
	for _, item := range got.Engagements {
		if item.CanUpdate {
			t.Fatalf("viewer item canUpdate: %+v", item)
		}
	}
	// Non-member concealed; signed-out rejected. Concealment carries no facets.
	if rec := f.request(http.MethodGet, "", "", f.outsider, ""); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "Alpha") || strings.Contains(rec.Body.String(), `"facets"`) {
		t.Fatalf("outsider: %d", rec.Code)
	}
	if rec := f.request(http.MethodGet, "", "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out: %d", rec.Code)
	}
}

type countingDriver struct {
	inner driver.Driver
	count *atomic.Int64
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.inner.Open(name)
	if err != nil {
		return nil, err
	}
	return &countingConn{conn: conn, count: d.count}, nil
}

type countingConn struct {
	conn  driver.Conn
	count *atomic.Int64
}

func (c *countingConn) Prepare(query string) (driver.Stmt, error) { return c.conn.Prepare(query) }
func (c *countingConn) Close() error                              { return c.conn.Close() }
func (c *countingConn) Begin() (driver.Tx, error)                 { return c.conn.Begin() }
func (c *countingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if b, ok := c.conn.(driver.ConnBeginTx); ok {
		return b.BeginTx(ctx, opts)
	}
	return c.conn.Begin()
}
func (c *countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.count.Add(1)
	if q, ok := c.conn.(driver.QueryerContext); ok {
		return q.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}
func (c *countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.count.Add(1)
	if e, ok := c.conn.(driver.ExecerContext); ok {
		return e.ExecContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func countingIdentity(t *testing.T, count *atomic.Int64) (*identity.Service, *sql.DB) {
	t.Helper()
	driverName := fmt.Sprintf("counting-sqlite-%d", time.Now().UnixNano())
	sql.Register(driverName, &countingDriver{inner: &sqlite.Driver{}, count: count})
	db, err := sql.Open(driverName, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	return service, db
}

func TestEngagementsListQueryCountIndependentOfPageSize(t *testing.T) {
	count := &atomic.Int64{}
	service, db := countingIdentity(t, count)
	f := newEngagementsListFixtureOn(t, service, db)

	count.Store(0)
	full := f.get(t, "", f.secret)
	fullQueries := count.Load()
	if len(full.Engagements) != 25 {
		t.Fatalf("full page = %d items", len(full.Engagements))
	}
	count.Store(0)
	small := f.get(t, "?page=2", f.secret)
	smallQueries := count.Load()
	if len(small.Engagements) != 1 {
		t.Fatalf("one-item page = %d items", len(small.Engagements))
	}
	if fullQueries != smallQueries {
		t.Fatalf("query count depends on page size: 25 items=%d, 1 item=%d", fullQueries, smallQueries)
	}
	if fullQueries > 100 {
		t.Fatalf("engagement list query count = %d, want bounded <= 100", fullQueries)
	}
}

func TestEngagementsListArchivedStages(t *testing.T) {
	f := newEngagementsListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "engagement_stages:archive")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.eng.ArchiveStage(ctx, actor, f.owner.WorkspaceID, f.stage2.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	got := f.get(t, "", f.secret)
	archived := map[string]bool{}
	for _, stage := range got.Stages {
		archived[stage.ID] = stage.Archived
	}
	if !archived[f.stage2.ID.String()] || archived[f.stage1.ID.String()] || !got.Selectable {
		t.Fatalf("partially archived stages = %+v selectable=%v", got.Stages, got.Selectable)
	}
	if err := f.eng.ArchiveStage(ctx, actor, f.owner.WorkspaceID, f.stage1.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	got = f.get(t, "", f.secret)
	if got.Selectable {
		t.Fatalf("selectable with all stages archived")
	}
}

func TestEngagementsBulkMove(t *testing.T) {
	f := newEngagementsListFixture(t)
	move := func(ids []string, stage string, confirm bool, secret, csrf string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"engagementIds": ids, "stageId": stage, "confirm": confirm})
		return f.request(http.MethodPost, "/bulk-move", string(body), secret, csrf)
	}
	alphaID, betaID := f.alpha.ID.String(), f.beta.ID.String()

	// Unconfirmed and malformed selections never move anything.
	if rec := move([]string{alphaID}, f.stage2.ID.String(), false, f.secret, f.csrf); rec.Code != http.StatusBadRequest {
		t.Fatalf("unconfirmed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := move([]string{"garbage"}, f.stage2.ID.String(), true, f.secret, f.csrf); rec.Code != http.StatusBadRequest {
		t.Fatalf("garbage id: %d", rec.Code)
	}
	if rec := move([]string{alphaID}, "garbage", true, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("garbage stage: %d %s", rec.Code, rec.Body.String())
	}
	if rec := move([]string{engagement.ID(999999999).String()}, f.stage2.ID.String(), true, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Fatalf("missing engagement: %d", rec.Code)
	}
	if rec := move([]string{alphaID, engagement.ID(999999999).String()}, f.stage2.ID.String(), true, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Fatalf("mixed existing and missing engagements: %d %s", rec.Code, rec.Body.String())
	}
	// No CSRF: forbidden before any move.
	if rec := move([]string{alphaID}, f.stage2.ID.String(), true, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("no csrf: %d", rec.Code)
	}
	// Read-only viewer: denied, nothing persists.
	if rec := move([]string{alphaID}, f.stage2.ID.String(), true, f.viewer, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer move: %d %s", rec.Code, rec.Body.String())
	}
	if got := f.get(t, "?stage="+f.stage2.ID.String(), f.secret); got.Total != 1 {
		t.Fatalf("stage2 after denied moves = %d", got.Total)
	}
	// Outsider: concealed.
	if rec := move([]string{alphaID}, f.stage2.ID.String(), true, f.outsider, "x"); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("outsider move: %d", rec.Code)
	}

	// Authorized bulk move persists (duplicates deduped like the legacy form).
	rec := move([]string{alphaID, betaID, alphaID}, f.stage2.ID.String(), true, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk move: %d %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Moved   int    `json:"moved"`
		StageID string `json:"stageId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Moved != 2 || result.StageID != f.stage2.ID.String() {
		t.Fatalf("result = %+v", result)
	}
	if got := f.get(t, "?stage="+f.stage2.ID.String(), f.secret); got.Total != 2 {
		t.Fatalf("stage2 after move = %d", got.Total)
	}
	if got := f.get(t, "?stage="+f.stage1.ID.String(), f.secret); got.Total != 24 {
		t.Fatalf("stage1 after move = %d", got.Total)
	}
}

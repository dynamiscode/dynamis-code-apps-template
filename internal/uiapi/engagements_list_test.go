package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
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

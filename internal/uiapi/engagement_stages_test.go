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

type engagementStagesFixture struct {
	handler      http.Handler
	withoutSvc   http.Handler
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	viewerSecret string
	viewerCSRF   string
	stages       []engagement.Stage // A, B, C open
	auth         *identity.Service
	db           *sql.DB
	eng          *engagement.Service
}

func newEngagementStagesFixture(t *testing.T) engagementStagesFixture {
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
		t.Fatalf("session: %v", err)
	}
	eng := engagement.NewService(db, config.SQLite, service)
	handler := NewWithEngagement(service, eng, "service-secret", "https://app.example")
	withoutSvc := New(service, "service-secret", "https://app.example")

	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "engagement_stages:create")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	var stages []engagement.Stage
	for _, name := range []string{"Alpha open", "Beta open", "Gamma open"} {
		stage, err := eng.CreateStage(ctx, ownerActor, owner.WorkspaceID, engagement.StageInput{Name: name, Kind: "open"}, identity.AuditContext{})
		if err != nil {
			t.Fatalf("seed stage %q: %v", name, err)
		}
		stages = append(stages, stage)
	}

	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("inviter authorize: %v", err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "stage-viewer", Grants: []identity.RoleGrant{{Permission: "engagement_stages:read"}}}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, inviter, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatalf("preview viewer role: %v", err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, inviter, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatalf("apply viewer role: %v", err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, inviter)
	if err != nil {
		t.Fatalf("list viewer roles: %v", err)
	}
	var viewerRoleID identity.WorkspaceRoleID
	for _, candidate := range roles {
		if candidate.Name == "stage-viewer" {
			viewerRoleID = candidate.ID
		}
	}
	if viewerRoleID == "" {
		t.Fatal("viewer role not found")
	}
	invitation, err := service.CreateInvitation(ctx, inviter, "viewer@example.com", identity.Member, time.Hour, identity.AuditContext{}, viewerRoleID)
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	proof, err := service.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatalf("begin proof: %v", err)
	}
	viewerID, _, err := service.CreateInvitedLocalUser(ctx, proof.Secret, "viewer-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatalf("create invited user: %v", err)
	}
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("viewer session: %v", err)
	}
	return engagementStagesFixture{
		handler: handler, withoutSvc: withoutSvc, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSession.Secret, viewerCSRF: viewerSession.CSRFSecret,
		stages: stages, auth: service, db: db, eng: eng,
	}
}

func (f engagementStagesFixture) requestOn(h http.Handler, method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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
	h.ServeHTTP(rec, request)
	return rec
}

func (f engagementStagesFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	return f.requestOn(f.handler, method, path, body, secret, csrf)
}

func (f engagementStagesFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/engagement-stages%s", f.owner.WorkspaceID, suffix)
}

type engagementStageTestJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
	Count    *int   `json:"count"`
}

type engagementStagesTestContext struct {
	WorkspaceID    int64                     `json:"workspaceId"`
	Label          string                    `json:"label"`
	CanCreate      bool                      `json:"canCreate"`
	CanUpdate      bool                      `json:"canUpdate"`
	CanArchive     bool                      `json:"canArchive"`
	CanManageLabel bool                      `json:"canManageLabel"`
	Stages         []engagementStageTestJSON `json:"stages"`
	Snapshot       string                    `json:"snapshot"`
}

func decodeStagesContext(t *testing.T, rec *httptest.ResponseRecorder) engagementStagesTestContext {
	t.Helper()
	var body engagementStagesTestContext
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode context: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func (f engagementStagesFixture) getContext(t *testing.T, secret string) engagementStagesTestContext {
	t.Helper()
	rec := f.request(http.MethodGet, f.path(""), "", secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	return decodeStagesContext(t, rec)
}

func stageProblemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v (body %q)", err, rec.Body.String())
	}
	return problem.Code
}

func TestEngagementStages(t *testing.T) {
	f := newEngagementStagesFixture(t)

	if rec := f.requestOn(f.withoutSvc, http.MethodGet, f.path(""), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET without engagement service = %d, want 404", rec.Code)
	}
	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}

	// Viewer reads but holds no mutation permission.
	rec := f.request(http.MethodGet, f.path(""), "", f.viewerSecret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET = %d (%s)", rec.Code, rec.Body.String())
	}
	viewerCtx := decodeStagesContext(t, rec)
	if viewerCtx.CanCreate || viewerCtx.CanUpdate || viewerCtx.CanArchive || viewerCtx.CanManageLabel {
		t.Fatalf("viewer facts = %+v, want all mutation facts false", viewerCtx)
	}
	if len(viewerCtx.Stages) != 3 || viewerCtx.Snapshot == "" {
		t.Fatalf("viewer context = %+v, want 3 seeded stages + snapshot", viewerCtx)
	}

	ownerCtx := f.getContext(t, f.secret)
	if !ownerCtx.CanCreate || !ownerCtx.CanUpdate || !ownerCtx.CanArchive || !ownerCtx.CanManageLabel {
		t.Fatalf("owner facts = %+v, want all true", ownerCtx)
	}
	a, b := f.stages[0], f.stages[1]

	// Viewer mutations are denied and persist nothing.
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Blocked","kind":"open"}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path("/label"), `{"label":"Blocked"}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer label = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	// Missing CSRF is forbidden.
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Delta","kind":"open"}`, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF = %d, want 403", rec.Code)
	}

	// Invalid create is a field 422.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"","kind":"open"}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity || stageProblemCode(t, rec) != "stage-invalid" {
		t.Fatalf("blank create = %d (%s), want 422 stage-invalid", rec.Code, rec.Body.String())
	}

	// Create persists and appears in a fresh snapshot.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Delta open","kind":"open"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner create = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx = f.getContext(t, f.secret)
	if len(ownerCtx.Stages) != 4 {
		t.Fatalf("after create stages = %+v, want 4", ownerCtx.Stages)
	}
	staleSnapshot := ownerCtx.Snapshot

	// Reorder within kind (B before A) using the current snapshot persists.
	body, _ := json.Marshal(map[string]any{
		"stageId": b.ID.String(), "kind": "open", "beforeId": a.ID.String(),
		"snapshot": staleSnapshot, "confirmMove": false, "count": 0,
	})
	rec = f.request(http.MethodPost, f.path("/reorder"), string(body), f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner reorder = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx = f.getContext(t, f.secret)
	if len(ownerCtx.Stages) != 4 || ownerCtx.Stages[0].ID != b.ID.String() || ownerCtx.Stages[1].ID != a.ID.String() {
		t.Fatalf("after reorder = %+v, want B first then A", ownerCtx.Stages)
	}

	// The pre-reorder snapshot is now stale and must be rejected with 409.
	body, _ = json.Marshal(map[string]any{
		"stageId": a.ID.String(), "kind": "open", "beforeId": "",
		"snapshot": staleSnapshot, "confirmMove": false, "count": 0,
	})
	rec = f.request(http.MethodPost, f.path("/reorder"), string(body), f.secret, f.csrf)
	if rec.Code != http.StatusConflict || stageProblemCode(t, rec) != "engagement-stages-stale" {
		t.Fatalf("stale reorder = %d (%s), want 409 engagement-stages-stale", rec.Code, rec.Body.String())
	}

	// Kind change without confirmation returns the confirmation preview, not a write.
	body, _ = json.Marshal(map[string]any{
		"stageId": b.ID.String(), "kind": "won", "beforeId": "",
		"snapshot": ownerCtx.Snapshot, "confirmMove": false, "count": 0,
	})
	rec = f.request(http.MethodPost, f.path("/reorder"), string(body), f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("kind-change preview = %d (%s)", rec.Code, rec.Body.String())
	}
	var preview struct {
		Saved                bool `json:"saved"`
		ConfirmationRequired bool `json:"confirmationRequired"`
		Count                int  `json:"count"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if preview.Saved || !preview.ConfirmationRequired {
		t.Fatalf("preview = %+v, want confirmationRequired without save", preview)
	}
	// Viewer cannot reorder either.
	body, _ = json.Marshal(map[string]any{
		"stageId": b.ID.String(), "kind": "open", "beforeId": a.ID.String(),
		"snapshot": ownerCtx.Snapshot, "confirmMove": false, "count": 0,
	})
	if rec := f.request(http.MethodPost, f.path("/reorder"), string(body), f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer reorder = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	// Confirmed kind change persists.
	body, _ = json.Marshal(map[string]any{
		"stageId": b.ID.String(), "kind": "won", "beforeId": "",
		"snapshot": ownerCtx.Snapshot, "confirmMove": true, "count": preview.Count,
	})
	rec = f.request(http.MethodPost, f.path("/reorder"), string(body), f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("confirmed kind change = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx = f.getContext(t, f.secret)
	var moved engagementStageTestJSON
	for _, stage := range ownerCtx.Stages {
		if stage.ID == b.ID.String() {
			moved = stage
		}
	}
	if moved.Kind != "won" {
		t.Fatalf("after kind change B = %+v, want kind won", moved)
	}

	// Label editing persists; over-long label is a field 422.
	rec = f.request(http.MethodPost, f.path("/label"), `{"label":"Matter"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner label = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := f.getContext(t, f.secret); got.Label != "Matter" {
		t.Fatalf("label after save = %q, want Matter", got.Label)
	}
	long := strings.Repeat("x", 101)
	rec = f.request(http.MethodPost, f.path("/label"), fmt.Sprintf(`{"label":%q}`, long), f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity || stageProblemCode(t, rec) != "stage-label-invalid" {
		t.Fatalf("long label = %d (%s), want 422 stage-label-invalid", rec.Code, rec.Body.String())
	}

	// Archive needs explicit confirmation, then persists as archived.
	rec = f.request(http.MethodPost, f.path("/"+a.ID.String()+"/archive"), `{"confirm":false}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity || stageProblemCode(t, rec) != "archive-confirmation-required" {
		t.Fatalf("unconfirmed archive = %d (%s), want 422 archive-confirmation-required", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path("/"+a.ID.String()+"/archive"), `{"confirm":true}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer archive = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+a.ID.String()+"/archive"), `{"confirm":true}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner archive = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx = f.getContext(t, f.secret)
	archived := false
	for _, stage := range ownerCtx.Stages {
		if stage.ID == a.ID.String() {
			archived = stage.Archived
		}
	}
	if !archived {
		t.Fatalf("after archive A not archived: %+v", ownerCtx.Stages)
	}
}

func stagePositionsByID(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID) map[engagement.StageID]int {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), `SELECT id, position FROM engagement_stages WHERE workspace_id = ?`, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	positions := map[engagement.StageID]int{}
	for rows.Next() {
		var id int64
		var position int
		if err := rows.Scan(&id, &position); err != nil {
			t.Fatal(err)
		}
		positions[engagement.StageID(id)] = position
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return positions
}

func TestEngagementStageBatchConfiguration(t *testing.T) {
	f := newEngagementStagesFixture(t)
	for _, stage := range f.stages {
		rec := f.request(http.MethodPost, f.path("/"+stage.ID.String()+"/archive"), `{"confirm":true}`, f.secret, f.csrf)
		if rec.Code != http.StatusOK {
			t.Fatalf("archive seed %s = %d (%s)", stage.Name, rec.Code, rec.Body.String())
		}
	}
	archivedPositions := stagePositionsByID(t, f.db, f.owner.WorkspaceID)
	body := func(stages []map[string]string) string {
		raw, err := json.Marshal(map[string]any{"stages": stages})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	validStages := []map[string]string{
		{"name": "Open A", "kind": "open"},
		{"name": "Open B", "kind": "open"},
		{"name": "Won C", "kind": "won"},
	}
	if rec := f.request(http.MethodPost, f.path("/batch"), body(validStages), f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer batch = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path("/batch"), body(validStages), f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("batch without CSRF = %d, want 403", rec.Code)
	}
	invalidBodies := []string{
		`{"stages":[]}`,
		`{"stages":[{"name":"Won only","kind":"won"}]}`,
		body([]map[string]string{{"name": "Bad kind", "kind": "other"}}),
		body([]map[string]string{{"name": "   ", "kind": "open"}}),
		body([]map[string]string{{"name": strings.Repeat("界", 201), "kind": "open"}}),
	}
	for _, invalid := range invalidBodies {
		rec := f.request(http.MethodPost, f.path("/batch"), invalid, f.secret, f.csrf)
		if rec.Code != http.StatusUnprocessableEntity || stageProblemCode(t, rec) != "stage-invalid" {
			t.Fatalf("invalid batch %s = %d (%s), want 422 stage-invalid", invalid, rec.Code, rec.Body.String())
		}
	}
	validBody := body(validStages)
	rec := f.request(http.MethodPost, f.path("/batch"), validBody, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner batch = %d (%s)", rec.Code, rec.Body.String())
	}
	var result struct {
		Saved  bool                      `json:"saved"`
		Stages []engagementStageTestJSON `json:"stages"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.Saved || len(result.Stages) != len(validStages) {
		t.Fatalf("batch result = %+v, want saved 3 stages", result)
	}
	for i, stage := range result.Stages {
		if stage.ID == "" || stage.Name != validStages[i]["name"] || stage.Kind != validStages[i]["kind"] || stage.Archived || stage.Count != nil {
			t.Fatalf("batch stage[%d] = %+v, want active without count", i, stage)
		}
	}
	stagesContext := f.getContext(t, f.secret)
	if len(stagesContext.Stages) != 6 || strings.Contains(stagesContext.Snapshot, `"count"`) {
		t.Fatalf("context after batch = %+v, snapshot = %s", stagesContext.Stages, stagesContext.Snapshot)
	}
	for i, stage := range stagesContext.Stages {
		if stage.Count == nil {
			t.Fatalf("context stage[%d] = %+v, want count present", i, stage)
		}
	}
	for stageID, position := range archivedPositions {
		if got := stagePositionsByID(t, f.db, f.owner.WorkspaceID)[stageID]; got != position {
			t.Fatalf("archived stage %s position = %d, want %d", stageID, got, position)
		}
	}
	retried := f.request(http.MethodPost, f.path("/batch"), validBody, f.secret, f.csrf)
	if retried.Code != http.StatusOK {
		t.Fatalf("retry batch = %d (%s)", retried.Code, retried.Body.String())
	}
	var retryResult struct {
		Saved  bool                      `json:"saved"`
		Stages []engagementStageTestJSON `json:"stages"`
	}
	if err := json.NewDecoder(retried.Body).Decode(&retryResult); err != nil {
		t.Fatal(err)
	}
	for i := range result.Stages {
		if retryResult.Stages[i].ID != result.Stages[i].ID || retryResult.Stages[i].Name != result.Stages[i].Name {
			t.Fatalf("retry stage[%d] = %+v, want %+v", i, retryResult.Stages[i], result.Stages[i])
		}
	}
	for _, stale := range []string{
		body([]map[string]string{{"name": "Open B", "kind": "open"}, {"name": "Open A", "kind": "open"}, {"name": "Won C", "kind": "won"}}),
		body([]map[string]string{{"name": "Open A", "kind": "open"}, {"name": "Open B", "kind": "open"}, {"name": "Won C", "kind": "open"}}),
	} {
		staleRec := f.request(http.MethodPost, f.path("/batch"), stale, f.secret, f.csrf)
		if staleRec.Code != http.StatusConflict || stageProblemCode(t, staleRec) != "engagement-stages-stale" {
			t.Fatalf("stale batch %s = %d (%s), want 409 engagement-stages-stale", stale, staleRec.Code, staleRec.Body.String())
		}
	}
	var auditCount int
	if err := f.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'engagement_stage.created'`, f.owner.WorkspaceID).Scan(&auditCount); err != nil || auditCount != 6 {
		t.Fatalf("stage created audits = %d, %v, want 6", auditCount, err)
	}
	if got := len(stagePositionsByID(t, f.db, f.owner.WorkspaceID)); got != 6 {
		t.Fatalf("stage row count = %d, want 6", got)
	}
}

func TestEngagementStageRename(t *testing.T) {
	f := newEngagementStagesFixture(t)
	a, b := f.stages[0], f.stages[1]
	body := func(name string) string {
		raw, err := json.Marshal(map[string]string{"name": name})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if rec := f.request(http.MethodPost, f.path("/"+b.ID.String()+"/rename"), body("Denied"), f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer rename = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path("/"+b.ID.String()+"/rename"), body("No CSRF"), f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("rename without CSRF = %d, want 403", rec.Code)
	}
	for _, invalid := range []string{"", "   ", strings.Repeat("界", 201)} {
		rec := f.request(http.MethodPost, f.path("/"+b.ID.String()+"/rename"), body(invalid), f.secret, f.csrf)
		if rec.Code != http.StatusUnprocessableEntity || stageProblemCode(t, rec) != "stage-invalid" {
			t.Fatalf("invalid rename %q = %d (%s), want 422 stage-invalid", invalid, rec.Code, rec.Body.String())
		}
	}
	if rec := f.request(http.MethodPost, f.path("/not-a-stage/rename"), body("Bad id"), f.secret, f.csrf); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid stage id rename = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	rec := f.request(http.MethodPost, f.path("/"+b.ID.String()+"/rename"), body("Qualified"), f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner rename = %d (%s)", rec.Code, rec.Body.String())
	}
	var result struct {
		Saved bool                     `json:"saved"`
		Stage *engagementStageTestJSON `json:"stage"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.Saved || result.Stage == nil || result.Stage.ID != b.ID.String() || result.Stage.Name != "Qualified" || result.Stage.Kind != "open" || result.Stage.Archived {
		t.Fatalf("rename result = %+v, want saved active Qualified", result)
	}
	stagesContext := f.getContext(t, f.secret)
	for _, stage := range stagesContext.Stages {
		if stage.ID == b.ID.String() && stage.Name != "Qualified" {
			t.Fatalf("context stage after rename = %+v", stage)
		}
		if stage.ID == a.ID.String() && stage.Name != a.Name {
			t.Fatalf("other stage changed by rename: %+v", stage)
		}
	}
	var auditCount int
	if err := f.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'engagement_stage.renamed'`, f.owner.WorkspaceID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("rename audits = %d, %v, want 1", auditCount, err)
	}
	if rec := f.request(http.MethodPost, f.path("/"+a.ID.String()+"/archive"), `{"confirm":true}`, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("archive before rename = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+a.ID.String()+"/rename"), body("Archived rename"), f.secret, f.csrf)
	if rec.Code != http.StatusConflict || stageProblemCode(t, rec) != "engagement-stages-stale" {
		t.Fatalf("archived rename = %d (%s), want 409 engagement-stages-stale", rec.Code, rec.Body.String())
	}
	stagesContext = f.getContext(t, f.secret)
	for _, stage := range stagesContext.Stages {
		if stage.ID == a.ID.String() && (stage.Name != a.Name || !stage.Archived) {
			t.Fatalf("archived stage after rejected rename = %+v", stage)
		}
	}
	if err := f.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'engagement_stage.renamed'`, f.owner.WorkspaceID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("rename audits after archive rename = %d, %v, want 1", auditCount, err)
	}
}

func TestEngagementStageContextCounts(t *testing.T) {
	f := newEngagementStagesFixture(t)
	before := f.getContext(t, f.secret)
	ownerActor, err := f.auth.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	client, err := appclients.NewService(f.db, config.SQLite, f.auth, 50).Create(context.Background(), ownerActor, f.owner.WorkspaceID, appclients.Input{DisplayName: "Count client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.eng.Create(context.Background(), ownerActor, f.owner.WorkspaceID, engagement.Input{Name: "Counted", ClientID: client.ID, StageID: f.stages[1].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	after := f.getContext(t, f.secret)
	if before.Snapshot != after.Snapshot {
		t.Fatalf("counts changed snapshot: before %s after %s", before.Snapshot, after.Snapshot)
	}
	for _, stage := range after.Stages {
		if stage.Count == nil {
			t.Fatalf("owner context stage = %+v, want count", stage)
		}
		if stage.ID == f.stages[1].ID.String() && *stage.Count != 1 {
			t.Fatalf("counted stage = %+v, want count 1", stage)
		}
		if stage.ID != f.stages[1].ID.String() && *stage.Count != 0 {
			t.Fatalf("uncounted stage = %+v, want count 0", stage)
		}
	}
	viewer := f.getContext(t, f.viewerSecret)
	for _, stage := range viewer.Stages {
		if stage.Count == nil || *stage.Count != 0 {
			t.Fatalf("viewer stage = %+v, want present zero count", stage)
		}
	}
}

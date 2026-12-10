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
		stages: stages,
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

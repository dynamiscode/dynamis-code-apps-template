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

	"example.com/dynamis-code/apps-template/internal/identity"
)

type auditHistoryTestEvent struct {
	CreatedAt        string `json:"createdAt"`
	EventType        string `json:"eventType"`
	ActorUserID      int64  `json:"actorUserId"`
	ActorEmail       string `json:"actorEmail"`
	AuthMethod       string `json:"authMethod"`
	Action           string `json:"action"`
	Outcome          string `json:"outcome"`
	TargetType       string `json:"targetType"`
	TargetLabel      string `json:"targetLabel"`
	AIAction         bool   `json:"aiAction"`
	Operation        string `json:"operation"`
	ApprovalDecision string `json:"approvalDecision"`
	ActionMode       string `json:"actionMode"`
	ExceptionUsed    bool   `json:"exceptionUsed"`
}

type auditHistoryFixture struct {
	handler  http.Handler
	owner    identity.BootstrapResult
	secret   string
	viewer   string
	outsider string
}

func newAuditHistoryFixture(t *testing.T) auditHistoryFixture {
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
	if err := service.RecordAudit(ctx, identity.AuditEvent{
		EventType: "audit.fixture.visible", ActorUserID: owner.UserID, AuthMethod: "local",
		WorkspaceID: owner.WorkspaceID, TargetType: "workspace", Action: "audit.fixture.read",
		Outcome: "success", CreatedAt: time.Date(2026, 1, 2, 15, 4, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.RecordAudit(ctx, identity.AuditEvent{
		EventType: "audit.fixture.system", AuthMethod: "system",
		WorkspaceID: owner.WorkspaceID, TargetType: "file", Action: "audit.fixture.system",
		Outcome: "failure", CreatedAt: time.Date(2026, 1, 3, 10, 30, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.RecordAudit(ctx, identity.AuditEvent{
		EventType: "assistant.approval.executed", ActorUserID: owner.UserID, AuthMethod: "local",
		WorkspaceID: owner.WorkspaceID, TargetType: "ai_approval", TargetKey: 3, Action: "clients_update_v1",
		Outcome: "success", CreatedAt: time.Date(2026, 1, 4, 9, 15, 0, 0, time.UTC),
		Metadata: `{"operation":"clients_update_v1","targetSummary":"Client Synthetic (3)","mode":"auto","decision":"approve","exceptionUsed":false,"prompt":"PROMPT-BODY-SECRET","completion":"COMPLETION-BODY-SECRET","arguments":"ARGUMENT-SECRET"}`,
	}); err != nil {
		t.Fatal(err)
	}
	return auditHistoryFixture{
		handler:  New(service, "service-secret", "https://app.example"),
		owner:    owner,
		secret:   sessionFor(owner.UserID),
		viewer:   sessionFor(viewerID),
		outsider: sessionFor(insertUser("outsider@example.com")),
	}
}

func (f auditHistoryFixture) request(path, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f auditHistoryFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/settings/audit", f.owner.WorkspaceID)
}

func TestAuditHistoryRead(t *testing.T) {
	fixture := newAuditHistoryFixture(t)
	response := fixture.request(fixture.path(), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("owner audit history = %d, body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("cache-control = %q, want private, no-store", got)
	}
	var body struct {
		WorkspaceID int64                   `json:"workspaceId"`
		Events      []auditHistoryTestEvent `json:"events"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.WorkspaceID != int64(fixture.owner.WorkspaceID) {
		t.Fatalf("workspaceId = %d, want %d", body.WorkspaceID, fixture.owner.WorkspaceID)
	}
	var visible, system, assistant *auditHistoryTestEvent
	for i := range body.Events {
		switch body.Events[i].EventType {
		case "audit.fixture.visible":
			visible = &body.Events[i]
		case "audit.fixture.system":
			system = &body.Events[i]
		case "assistant.approval.executed":
			assistant = &body.Events[i]
		}
	}
	if visible == nil || system == nil || assistant == nil {
		t.Fatalf("fixture events missing from %+v", body.Events)
	}
	if visible.ActorEmail != "owner@example.com" || visible.ActorUserID != int64(fixture.owner.UserID) {
		t.Fatalf("visible actor = %q id=%d, want owner email and id", visible.ActorEmail, visible.ActorUserID)
	}
	if visible.CreatedAt != "2026-01-02T15:04:00Z" || visible.AuthMethod != "local" || visible.Action != "audit.fixture.read" || visible.Outcome != "success" || visible.TargetType != "workspace" {
		t.Fatalf("visible event = %+v", *visible)
	}
	if system.ActorUserID != 0 || system.ActorEmail != "" {
		t.Fatalf("system actor leaked: id=%d email=%q", system.ActorUserID, system.ActorEmail)
	}
	// Newest first, matching the legacy listing: the later fixture precedes
	// the earlier one (bootstrap events are newer than both fixtures).
	visibleAt, systemAt := -1, -1
	for i := range body.Events {
		if body.Events[i].EventType == "audit.fixture.visible" {
			visibleAt = i
		}
		if body.Events[i].EventType == "audit.fixture.system" {
			systemAt = i
		}
	}
	if systemAt < 0 || visibleAt < 0 || systemAt > visibleAt {
		t.Fatalf("events not newest-first: system at %d, visible at %d", systemAt, visibleAt)
	}
	if strings.Contains(response.Body.String(), "metadata") || strings.Contains(response.Body.String(), "sourceAddress") {
		t.Fatalf("audit history leaked hidden fields: %s", response.Body.String())
	}
	for _, forbidden := range []string{"PROMPT-BODY-SECRET", "COMPLETION-BODY-SECRET", "ARGUMENT-SECRET"} {
		if strings.Contains(response.Body.String(), forbidden) {
			t.Fatalf("audit history leaked %q: %s", forbidden, response.Body.String())
		}
	}
	if !assistant.AIAction || assistant.Operation != "clients_update_v1" || assistant.TargetLabel != "Client Synthetic (3)" ||
		assistant.ApprovalDecision != "approved" || assistant.ActionMode != "auto" || assistant.ExceptionUsed || assistant.Outcome != "success" {
		t.Fatalf("assistant audit entry = %+v", *assistant)
	}
	if visible.AIAction || visible.Operation != "" || visible.ApprovalDecision != "" || visible.ActionMode != "" || visible.ExceptionUsed {
		t.Fatalf("non-assistant event gained AI fields: %+v", *visible)
	}

	if response := fixture.request(fixture.path(), fixture.viewer); response.Code != http.StatusForbidden {
		t.Fatalf("viewer audit history = %d, body=%s", response.Code, response.Body.String())
	} else if strings.Contains(response.Body.String(), "audit.fixture.visible") {
		t.Fatal("viewer received audit events")
	}
	if response := fixture.request(fixture.path(), fixture.outsider); response.Code != http.StatusNotFound {
		t.Fatalf("outsider audit history = %d, body=%s", response.Code, response.Body.String())
	} else if strings.Contains(response.Body.String(), "audit.fixture.visible") {
		t.Fatal("outsider received audit events")
	}
	if response := fixture.request(fixture.path(), ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out audit history = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request("/workspaces/nope/settings/audit", fixture.secret); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace audit history = %d, body=%s", response.Code, response.Body.String())
	}
}

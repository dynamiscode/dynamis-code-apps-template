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

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type dueActionsFixture struct {
	handler       http.Handler
	auth          *identity.Service
	owner         identity.BootstrapResult
	secret        string
	csrf          string
	viewerSecret  string
	viewerCSRF    string
	outsideSecret string
	engagements   *engagement.Service
	overdue       engagement.ID
	today         engagement.ID
	upcoming      engagement.ID
	undated       engagement.ID
}

func newDueActionsFixture(t *testing.T) dueActionsFixture {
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
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'queue-reader', 1, 'Queue reader', '[]', '[{"Permission":"engagements:read"},{"Permission":"engagement_stages:read"},{"Permission":"clients:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatalf("reader role: %v", err)
	}
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "viewer@example.com").Scan(&viewerID); err != nil {
		t.Fatalf("viewer user: %v", err)
	}
	var outsideID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "outside@example.com").Scan(&outsideID); err != nil {
		t.Fatalf("outside user: %v", err)
	}
	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	if err := service.AddMember(ctx, ownerActor, viewerID, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID("queue-reader")); err != nil {
		t.Fatalf("add viewer: %v", err)
	}
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("viewer session: %v", err)
	}
	outsideSession, err := service.CreateSession(ctx, outsideID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("outside session: %v", err)
	}
	writeActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatalf("writer authorize: %v", err)
	}
	adminActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatalf("admin authorize: %v", err)
	}
	client, err := appclients.NewService(db, config.SQLite, service, 50).Create(ctx, writeActor, owner.WorkspaceID, appclients.Input{DisplayName: "Queue client"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	stage, err := engagements.CreateStage(ctx, adminActor, owner.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create stage: %v", err)
	}
	day := time.Now().UTC().Truncate(24 * time.Hour)
	seed := func(name, due string, ownerID identity.UserID) engagement.ID {
		t.Helper()
		item, err := engagements.Create(ctx, writeActor, owner.WorkspaceID, engagement.Input{Name: name, ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
		if err != nil {
			t.Fatalf("create engagement: %v", err)
		}
		if err := engagements.SetNextAction(ctx, writeActor, owner.WorkspaceID, item.ID, engagement.NextAction{Text: "Action " + name, DueDate: due, OwnerID: ownerID}, identity.AuditContext{}); err != nil {
			t.Fatalf("seed action: %v", err)
		}
		return item.ID
	}
	return dueActionsFixture{
		handler: handler, auth: service, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSession.Secret, viewerCSRF: viewerSession.CSRFSecret,
		outsideSecret: outsideSession.Secret,
		engagements:   engagements,
		overdue:       seed("Overdue item", day.AddDate(0, 0, -1).Format("2006-01-02"), owner.UserID),
		today:         seed("Today item", day.Format("2006-01-02"), owner.UserID),
		upcoming:      seed("Upcoming item", day.AddDate(0, 0, 7).Format("2006-01-02"), 0),
		undated:       seed("Undated item", "", owner.UserID),
	}
}

func (f dueActionsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f dueActionsFixture) actionsPath(query string) string {
	return fmt.Sprintf("/workspaces/%d/engagements/actions%s", f.owner.WorkspaceID, query)
}

type dueActionsResponse struct {
	WorkspaceID int64  `json:"workspaceId"`
	Filter      string `json:"filter"`
	Owner       string `json:"owner"`
	Page        int    `json:"page"`
	HasMore     bool   `json:"hasMore"`
	Entries     []struct {
		ClientID       string `json:"clientId"`
		ClientName     string `json:"clientName"`
		EngagementID   string `json:"engagementId"`
		EngagementName string `json:"engagementName"`
		StageID        string `json:"stageId"`
		StageName      string `json:"stageName"`
		ActionText     string `json:"actionText"`
		DueDate        string `json:"dueDate"`
		OwnerID        string `json:"ownerId"`
		OwnerEmail     string `json:"ownerEmail"`
		Version        int64  `json:"version"`
		HistoryID      int64  `json:"historyId"`
		CompletedAt    string `json:"completedAt"`
		CanUpdate      bool   `json:"canUpdate"`
	} `json:"entries"`
	Members []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"members"`
}

func dueActionsProblemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem decode: %v (%s)", err, rec.Body.String())
	}
	return problem.Code
}

func (f dueActionsFixture) list(t *testing.T, query, secret string) dueActionsResponse {
	t.Helper()
	rec := f.request(http.MethodGet, f.actionsPath(query), "", secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list %s: %d %s", query, rec.Code, rec.Body.String())
	}
	var out dueActionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func entryIDs(out dueActionsResponse) map[string]bool {
	ids := map[string]bool{}
	for _, e := range out.Entries {
		ids[e.EngagementID] = true
	}
	return ids
}

func TestDueActionsBucketsAndOwnerFilter(t *testing.T) {
	f := newDueActionsFixture(t)
	overdue := f.list(t, "?filter=overdue", f.secret)
	if len(overdue.Entries) != 1 || overdue.Entries[0].EngagementID != f.overdue.String() || overdue.Entries[0].StageName != "Open" || !overdue.Entries[0].CanUpdate {
		t.Fatalf("overdue bucket: %+v", overdue.Entries)
	}
	if got := entryIDs(f.list(t, "?filter=today", f.secret)); len(got) != 1 || !got[f.today.String()] {
		t.Fatalf("today bucket: %v", got)
	}
	if got := entryIDs(f.list(t, "", f.secret)); len(got) != 2 || !got[f.overdue.String()] || !got[f.today.String()] {
		t.Fatalf("urgent bucket: %v", got)
	}
	if got := entryIDs(f.list(t, "?filter=upcoming", f.secret)); len(got) != 1 || !got[f.upcoming.String()] {
		t.Fatalf("upcoming bucket: %v", got)
	}
	if got := entryIDs(f.list(t, "?filter=undated", f.secret)); len(got) != 1 || !got[f.undated.String()] {
		t.Fatalf("undated bucket: %v", got)
	}
	if got := entryIDs(f.list(t, "?filter=upcoming&owner=unassigned", f.secret)); len(got) != 1 || !got[f.upcoming.String()] {
		t.Fatalf("unassigned filter: %v", got)
	}
	if got := f.list(t, "?filter=overdue&owner="+f.owner.UserID.String(), f.secret); len(got.Entries) != 1 {
		t.Fatalf("owner filter: %+v", got.Entries)
	}
	for _, query := range []string{"?filter=bogus", "?page=0", "?page=abc", "?owner=bogus"} {
		rec := f.request(http.MethodGet, f.actionsPath(query), "", f.secret, "")
		if rec.Code != http.StatusBadRequest || dueActionsProblemCode(t, rec) != "invalid-due-actions-query" {
			t.Fatalf("invalid query %s: %d %s", query, rec.Code, rec.Body.String())
		}
	}
	viewer := f.list(t, "?filter=overdue", f.viewerSecret)
	if len(viewer.Entries) != 1 || viewer.Entries[0].CanUpdate {
		t.Fatalf("viewer entries: %+v", viewer.Entries)
	}
	if len(viewer.Members) != 0 {
		t.Fatalf("viewer without members read sees member emails: %+v", viewer.Members)
	}
	outside := f.request(http.MethodGet, f.actionsPath(""), "", f.outsideSecret, "")
	if outside.Code != http.StatusNotFound || dueActionsProblemCode(t, outside) != "due-actions-not-found" {
		t.Fatalf("outside: %d %s", outside.Code, outside.Body.String())
	}
}

func TestDueActionsMutationsPersistAndRejectStale(t *testing.T) {
	f := newDueActionsFixture(t)
	future := time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
	reschedule := func(id engagement.ID, version int64, due, secret, csrf string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"engagementId":%q,"version":%d,"dueDate":%q}`, id.String(), version, due)
		return f.request(http.MethodPost, f.actionsPath("/reschedule"), body, secret, csrf)
	}
	overdueEntry := f.list(t, "?filter=overdue", f.secret).Entries[0]
	if rec := reschedule(f.overdue, overdueEntry.Version, "not-a-date", f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity || dueActionsProblemCode(t, rec) != "due-actions-invalid-date" {
		t.Fatalf("invalid reschedule: %d %s", rec.Code, rec.Body.String())
	}
	if rec := reschedule(f.overdue, overdueEntry.Version, future, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer reschedule: %d %s", rec.Code, rec.Body.String())
	}
	if rec := reschedule(f.overdue, overdueEntry.Version, future, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("reschedule without csrf: %d", rec.Code)
	}
	if rec := reschedule(f.overdue, overdueEntry.Version, future, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("reschedule: %d %s", rec.Code, rec.Body.String())
	}
	if got := entryIDs(f.list(t, "?filter=overdue", f.secret)); len(got) != 0 {
		t.Fatalf("overdue after reschedule: %v", got)
	}
	upcoming := f.list(t, "?filter=upcoming", f.secret)
	if !entryIDs(upcoming)[f.upcoming.String()] || !entryIDs(upcoming)[f.overdue.String()] {
		t.Fatalf("upcoming after reschedule: %v", entryIDs(upcoming))
	}
	for _, e := range upcoming.Entries {
		if e.EngagementID == f.overdue.String() && e.DueDate != future {
			t.Fatalf("rescheduled due date: %+v", e)
		}
	}
	recoveryPath := f.actionsPath("/" + f.overdue.String() + "/recovery")
	recovery := f.request(http.MethodGet, recoveryPath, "", f.secret, "")
	var current struct {
		ActionText string `json:"actionText"`
		DueDate    string `json:"dueDate"`
		Version    int64  `json:"version"`
	}
	if recovery.Code != http.StatusOK || json.Unmarshal(recovery.Body.Bytes(), &current) != nil || current.DueDate != future || current.Version <= overdueEntry.Version || current.ActionText == "" {
		t.Fatalf("current action recovery: %d %s", recovery.Code, recovery.Body.String())
	}
	viewerRecovery := f.request(http.MethodGet, recoveryPath, "", f.viewerSecret, "")
	if viewerRecovery.Code != http.StatusForbidden && viewerRecovery.Code != http.StatusNotFound {
		t.Fatalf("viewer recovery: %d %s", viewerRecovery.Code, viewerRecovery.Body.String())
	}

	todayEntry := f.list(t, "?filter=today", f.secret).Entries[0]
	completeBody := func(version int64) string {
		return fmt.Sprintf(`{"engagementId":%q,"version":%d}`, f.today.String(), version)
	}
	stale := f.request(http.MethodPost, f.actionsPath("/complete"), completeBody(todayEntry.Version+99), f.secret, f.csrf)
	if stale.Code != http.StatusConflict || dueActionsProblemCode(t, stale) != "due-actions-stale" {
		t.Fatalf("stale complete: %d %s", stale.Code, stale.Body.String())
	}
	if got := entryIDs(f.list(t, "?filter=today", f.secret)); !got[f.today.String()] {
		t.Fatalf("today after stale complete: %v", got)
	}
	done := f.request(http.MethodPost, f.actionsPath("/complete"), completeBody(todayEntry.Version), f.secret, f.csrf)
	if done.Code != http.StatusOK {
		t.Fatalf("complete: %d %s", done.Code, done.Body.String())
	}
	if got := entryIDs(f.list(t, "?filter=today", f.secret)); len(got) != 0 {
		t.Fatalf("today after complete: %v", got)
	}
	completed := f.list(t, "?filter=completed", f.secret)
	if len(completed.Entries) != 1 || completed.Entries[0].EngagementID != f.today.String() || completed.Entries[0].HistoryID < 1 || completed.Entries[0].CompletedAt == "" {
		t.Fatalf("completed bucket: %+v", completed.Entries)
	}
	reopened := completed.Entries[0]
	reopenBody := fmt.Sprintf(`{"engagementId":%q,"version":%d,"historyId":%d}`, f.today.String(), reopened.Version, reopened.HistoryID)
	rec := f.request(http.MethodPost, f.actionsPath("/reopen"), reopenBody, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("reopen: %d %s", rec.Code, rec.Body.String())
	}
	if got := entryIDs(f.list(t, "?filter=today", f.secret)); !got[f.today.String()] {
		t.Fatalf("today after reopen: %v", got)
	}
	staleReopen := f.request(http.MethodPost, f.actionsPath("/reopen"), reopenBody, f.secret, f.csrf)
	if staleReopen.Code != http.StatusConflict || dueActionsProblemCode(t, staleReopen) != "due-actions-stale" {
		t.Fatalf("stale reopen: %d %s", staleReopen.Code, staleReopen.Body.String())
	}
}

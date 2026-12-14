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

type engagementDetailFixture struct {
	handler     http.Handler
	auth        *identity.Service
	db          *sql.DB
	owner       identity.BootstrapResult
	secret      string
	csrf        string
	reader      string
	readerCSRF  string
	plainReader string
	outsider    string
	stranger    string
	engagements *engagement.Service
	clientID    appclients.ClientID
	openStage   engagement.StageID
	wonStage    engagement.StageID
	item        engagement.ID
}

func newEngagementDetailFixture(t *testing.T) engagementDetailFixture {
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
	clientsSvc := appclients.NewService(db, config.SQLite, service, 50)
	engagementsSvc := engagement.NewService(db, config.SQLite, service)
	handler := NewWithEngagement(service, engagementsSvc, "service-secret", "https://app.example",
		WithEngagementDetail(engagementsSvc, clientsSvc, nil))
	addMember := func(roleID, email, grants string) (string, string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, '%s', 1, '%s', '[]', '%s')`, roleID, roleID, grants), owner.WorkspaceID); err != nil {
			t.Fatalf("role %s: %v", roleID, err)
		}
		var userID identity.UserID
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, email).Scan(&userID); err != nil {
			t.Fatalf("user: %v", err)
		}
		ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
		if err != nil {
			t.Fatalf("owner authorize: %v", err)
		}
		if err := service.AddMember(ctx, ownerActor, userID, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID(roleID)); err != nil {
			t.Fatalf("add member: %v", err)
		}
		memberSession, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatalf("member session: %v", err)
		}
		return memberSession.Secret, memberSession.CSRFSecret
	}
	reader, readerCSRF := addMember("detail-reader", "reader@example.com", `[{"Permission":"engagements:read"},{"Permission":"engagement_stages:read"},{"Permission":"clients:read"}]`)
	plainReader, _ := addMember("detail-plain", "plain@example.com", `[{"Permission":"engagements:read"},{"Permission":"clients:read"}]`)
	outsider, _ := addMember("detail-outsider", "outsider@example.com", `[{"Permission":"clients:read"}]`)
	var strangerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "stranger@example.com").Scan(&strangerID); err != nil {
		t.Fatalf("stranger: %v", err)
	}
	strangerSession, err := service.CreateSession(ctx, strangerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("stranger session: %v", err)
	}
	writeActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatalf("writer authorize: %v", err)
	}
	adminActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatalf("admin authorize: %v", err)
	}
	client, err := clientsSvc.Create(ctx, writeActor, owner.WorkspaceID, appclients.Input{DisplayName: "Detail client"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	mkStage := func(name, kind string) engagement.StageID {
		t.Helper()
		stage, err := engagementsSvc.CreateStage(ctx, adminActor, owner.WorkspaceID, engagement.StageInput{Name: name, Kind: kind}, identity.AuditContext{})
		if err != nil {
			t.Fatalf("create stage: %v", err)
		}
		return stage.ID
	}
	openStage := mkStage("Detail open", "open")
	wonStage := mkStage("Detail won", "won")
	item, err := engagementsSvc.Create(ctx, writeActor, owner.WorkspaceID, engagement.Input{Name: "Detail item", ClientID: client.ID, StageID: openStage, Notes: "first notes"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create engagement: %v", err)
	}
	return engagementDetailFixture{
		handler: handler, auth: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		reader: reader, readerCSRF: readerCSRF, plainReader: plainReader, outsider: outsider,
		stranger: strangerSession.Secret, engagements: engagementsSvc,
		clientID: client.ID, openStage: openStage, wonStage: wonStage, item: item.ID,
	}
}

func (f engagementDetailFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f engagementDetailFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/engagements/%s/detail", f.owner.WorkspaceID, f.item.String())
}

type engagementDetailBody struct {
	WorkspaceID int64  `json:"workspaceId"`
	Locale      string `json:"locale"`
	Engagement  struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ClientID      string `json:"clientId"`
		ClientName    string `json:"clientName"`
		StageID       string `json:"stageId"`
		Notes         string `json:"notes"`
		NotesRevision string `json:"notesRevision"`
		NextAction    struct {
			Text    string `json:"text"`
			DueDate string `json:"dueDate"`
			OwnerID int64  `json:"ownerId"`
			Version int64  `json:"version"`
		} `json:"nextAction"`
		ActionVersion int64 `json:"actionVersion"`
		Quote         struct {
			Status   string `json:"status"`
			Amount   string `json:"amount"`
			DateSent string `json:"dateSent"`
		} `json:"quote"`
		AssigneeID int64 `json:"assigneeId"`
		Agreement  struct {
			Recorded bool   `json:"recorded"`
			FileID   string `json:"fileId"`
		} `json:"agreement"`
	} `json:"engagement"`
	CanUpdate     bool `json:"canUpdate"`
	CanReadStages bool `json:"canReadStages"`
	Stages        []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"stages"`
	Members []struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
	} `json:"members"`
	Activity []struct {
		Kind    string `json:"kind"`
		Text    string `json:"text"`
		Outcome string `json:"outcome"`
	} `json:"activity"`
}

func (f engagementDetailFixture) load(t *testing.T, secret string) engagementDetailBody {
	t.Helper()
	rec := f.request(http.MethodGet, f.path(), "", secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("load detail: %d %s", rec.Code, rec.Body.String())
	}
	var body engagementDetailBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func engagementDetailProblem(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var problem struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem decode: %v (%s)", err, rec.Body.String())
	}
	return problem.Code, problem.Fields
}

func TestEngagementDetailUsesUserLocale(t *testing.T) {
	f := newEngagementDetailFixture(t)
	var readerID identity.UserID
	if err := f.db.QueryRow(`SELECT id FROM users WHERE email = ?`, "reader@example.com").Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ user, workspace string }{{"es", "en"}, {"en", "es"}} {
		t.Run(tc.user, func(t *testing.T) {
			if err := f.auth.SetUserLocale(context.Background(), readerID, tc.user, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.db.Exec(`UPDATE workspaces SET locale = ? WHERE id = ?`, tc.workspace, f.owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			body := f.load(t, f.reader)
			if body.Locale != tc.user {
				t.Fatalf("locale = %q, want %q", body.Locale, tc.user)
			}
			if body.CanUpdate || !body.CanReadStages {
				t.Fatalf("restricted reader permissions changed: update=%t read stages=%t", body.CanUpdate, body.CanReadStages)
			}
		})
	}
}

func TestEngagementDetailScopedReadAndUpdate(t *testing.T) {
	f := newEngagementDetailFixture(t)
	ctx := context.Background()
	var userID identity.UserID
	if err := f.db.QueryRow(`SELECT id FROM users WHERE email = ?`, "reader@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = ?`,
		`[{"Permission":"clients:read"},{"Permission":"engagements:read","Conditions":["assigned_to_current_member"]},{"Permission":"engagements:update","Conditions":["assigned_to_current_member"]},{"Permission":"engagement_stages:read"}]`,
		f.owner.WorkspaceID, "detail-reader"); err != nil {
		t.Fatal(err)
	}
	actor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.engagements.SetAssignee(ctx, actor, f.owner.WorkspaceID, f.item, userID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	hidden, err := f.engagements.Create(ctx, actor, f.owner.WorkspaceID, engagement.Input{Name: "Hidden detail", ClientID: f.clientID, StageID: f.openStage}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	body := f.load(t, f.reader)
	if body.Engagement.Name != "Detail item" || !body.CanUpdate {
		t.Fatalf("assigned engagement: %+v", body)
	}
	hiddenPath := fmt.Sprintf("/workspaces/%d/engagements/%s/detail", f.owner.WorkspaceID, hidden.ID.String())
	if rec := f.request(http.MethodGet, hiddenPath, "", f.reader, ""); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "Hidden detail") {
		t.Fatalf("hidden engagement read: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, hiddenPath+"/name", `{"name":"Unauthorized"}`, f.reader, f.readerCSRF); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("hidden engagement update: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path()+"/name", `{"name":"Updated detail"}`, f.reader, f.readerCSRF); rec.Code != http.StatusOK {
		t.Fatalf("assigned engagement update: %d %s", rec.Code, rec.Body.String())
	}
	if got := f.load(t, f.secret).Engagement.Name; got != "Updated detail" {
		t.Fatalf("assigned engagement name = %q", got)
	}
	hiddenItem, err := f.engagements.Get(ctx, actor, f.owner.WorkspaceID, hidden.ID)
	if err != nil || hiddenItem.Name != "Hidden detail" {
		t.Fatalf("hidden engagement changed: %+v, %v", hiddenItem, err)
	}
}

func TestEngagementDetailReadGatesAndConcealment(t *testing.T) {
	f := newEngagementDetailFixture(t)

	owner := f.load(t, f.secret)
	if owner.Engagement.Name != "Detail item" || owner.Engagement.ClientName != "Detail client" ||
		owner.Engagement.StageID != f.openStage.String() || !owner.CanUpdate || !owner.CanReadStages {
		t.Fatalf("owner read: %+v", owner.Engagement)
	}
	if owner.Engagement.Notes != "first notes" || owner.Engagement.NotesRevision != engagement.NotesRevision("first notes") {
		t.Fatalf("owner notes facts: %+v", owner.Engagement)
	}
	if len(owner.Stages) != 2 || len(owner.Members) == 0 {
		t.Fatalf("owner stages/members: stages=%d members=%d", len(owner.Stages), len(owner.Members))
	}

	reader := f.load(t, f.reader)
	if reader.CanUpdate || reader.Engagement.Name != "Detail item" {
		t.Fatalf("reader read: canUpdate=%v name=%q", reader.CanUpdate, reader.Engagement.Name)
	}
	write := f.request(http.MethodPost, f.path()+"/name", `{"name":"Reader rename"}`, f.reader, f.readerCSRF)
	if write.Code != http.StatusForbidden {
		t.Fatalf("reader write: %d %s", write.Code, write.Body.String())
	}
	if got := f.load(t, f.secret).Engagement.Name; got != "Detail item" {
		t.Fatalf("reader write persisted: %q", got)
	}

	plain := f.load(t, f.plainReader)
	if plain.CanReadStages || plain.Engagement.StageID != "" || len(plain.Stages) != 0 {
		t.Fatalf("plain reader stage concealment: canReadStages=%v stage=%q stages=%d", plain.CanReadStages, plain.Engagement.StageID, len(plain.Stages))
	}

	outsider := f.request(http.MethodGet, f.path(), "", f.outsider, "")
	if outsider.Code != http.StatusForbidden {
		t.Fatalf("outsider read: %d %s", outsider.Code, outsider.Body.String())
	}
	if code, _ := engagementDetailProblem(t, outsider); code != "engagement-detail-denied" {
		t.Fatalf("outsider code: %q", code)
	}
	stranger := f.request(http.MethodGet, f.path(), "", f.stranger, "")
	if stranger.Code != http.StatusNotFound || strings.Contains(stranger.Body.String(), "Detail item") {
		t.Fatalf("stranger read must conceal: %d %s", stranger.Code, stranger.Body.String())
	}
	unknown := f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/engagements/%s/detail", f.owner.WorkspaceID, engagement.ID(999999).String()), "", f.secret, "")
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown engagement: %d", unknown.Code)
	}
	badPage := f.request(http.MethodGet, f.path()+"?activity_page=nope", "", f.secret, "")
	if badPage.Code != http.StatusBadRequest {
		t.Fatalf("bad activity page: %d", badPage.Code)
	}
}

func TestEngagementDetailMutationsPersistAndRejectStaleAndInvalid(t *testing.T) {
	f := newEngagementDetailFixture(t)
	initial := f.load(t, f.secret)

	post := func(suffix, body string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, f.path()+suffix, body, f.secret, f.csrf)
	}
	noCSRF := f.request(http.MethodPost, f.path()+"/name", `{"name":"No CSRF"}`, f.secret, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("name without csrf: %d", noCSRF.Code)
	}

	renamed := post("/name", `{"name":"Renamed item"}`)
	if renamed.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", renamed.Code, renamed.Body.String())
	}
	invalidName := post("/name", `{"name":"  "}`)
	if invalidName.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank name: %d %s", invalidName.Code, invalidName.Body.String())
	}
	if code, fields := engagementDetailProblem(t, invalidName); code != "engagement-invalid" || fields["name"] == "" {
		t.Fatalf("blank name problem: %q %v", code, fields)
	}

	staleNotes := post("/notes", fmt.Sprintf(`{"notes":"stale draft","revision":%q}`, engagement.NotesRevision("other")))
	if staleNotes.Code != http.StatusConflict {
		t.Fatalf("stale notes: %d %s", staleNotes.Code, staleNotes.Body.String())
	}
	if code, _ := engagementDetailProblem(t, staleNotes); code != "engagement-notes-conflict" {
		t.Fatalf("stale notes code: %q", code)
	}
	savedNotes := post("/notes", fmt.Sprintf(`{"notes":"updated notes","revision":%q}`, initial.Engagement.NotesRevision))
	if savedNotes.Code != http.StatusOK {
		t.Fatalf("save notes: %d %s", savedNotes.Code, savedNotes.Body.String())
	}

	staleStage := post("/stage", fmt.Sprintf(`{"stageId":%q,"expectedStageId":%q}`, f.wonStage.String(), f.wonStage.String()))
	if staleStage.Code != http.StatusConflict {
		t.Fatalf("stale stage: %d %s", staleStage.Code, staleStage.Body.String())
	}
	moved := post("/stage", fmt.Sprintf(`{"stageId":%q,"expectedStageId":%q}`, f.wonStage.String(), f.openStage.String()))
	if moved.Code != http.StatusOK {
		t.Fatalf("move stage: %d %s", moved.Code, moved.Body.String())
	}
	invalidStage := post("/stage", `{"stageId":""}`)
	if invalidStage.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid stage: %d %s", invalidStage.Code, invalidStage.Body.String())
	}

	ownerID := int64(f.owner.UserID)
	actionBody := fmt.Sprintf(`{"text":"Call client","dueDate":"2026-01-02","ownerId":%d,"version":%d}`, ownerID, initial.Engagement.ActionVersion)
	savedAction := post("/next-action", actionBody)
	if savedAction.Code != http.StatusOK {
		t.Fatalf("save action: %d %s", savedAction.Code, savedAction.Body.String())
	}
	staleAction := post("/next-action", actionBody)
	if staleAction.Code != http.StatusConflict {
		t.Fatalf("stale action: %d %s", staleAction.Code, staleAction.Body.String())
	}
	if code, _ := engagementDetailProblem(t, staleAction); code != "engagement-action-conflict" {
		t.Fatalf("stale action code: %q", code)
	}
	invalidAction := post("/next-action", fmt.Sprintf(`{"text":"","dueDate":"2026-01-02","ownerId":%d,"version":%d}`, ownerID, initial.Engagement.ActionVersion+10))
	if invalidAction.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid action: %d %s", invalidAction.Code, invalidAction.Body.String())
	}
	if _, fields := engagementDetailProblem(t, invalidAction); fields["text"] == "" {
		t.Fatalf("invalid action fields: %v", fields)
	}

	invalidQuote := post("/quote", `{"status":"sent","amount":"12.345","dateSent":"2026-01-02"}`)
	if invalidQuote.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid quote: %d %s", invalidQuote.Code, invalidQuote.Body.String())
	}
	if _, fields := engagementDetailProblem(t, invalidQuote); fields["amount"] == "" {
		t.Fatalf("invalid quote fields: %v", fields)
	}
	savedQuote := post("/quote", `{"status":"sent","amount":"250.50","dateSent":"2026-01-02"}`)
	if savedQuote.Code != http.StatusOK {
		t.Fatalf("save quote: %d %s", savedQuote.Code, savedQuote.Body.String())
	}

	invalidAssignee := post("/assignee", `{"assigneeId":999999}`)
	if invalidAssignee.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid assignee: %d %s", invalidAssignee.Code, invalidAssignee.Body.String())
	}
	savedAssignee := post("/assignee", fmt.Sprintf(`{"assigneeId":%d}`, ownerID))
	if savedAssignee.Code != http.StatusOK {
		t.Fatalf("save assignee: %d %s", savedAssignee.Code, savedAssignee.Body.String())
	}

	invalidAgreement := post("/agreement", `{"recorded":true,"fileId":"bogus-file"}`)
	if invalidAgreement.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid agreement: %d %s", invalidAgreement.Code, invalidAgreement.Body.String())
	}
	if _, fields := engagementDetailProblem(t, invalidAgreement); fields["fileId"] == "" {
		t.Fatalf("invalid agreement fields: %v", fields)
	}
	savedAgreement := post("/agreement", `{"recorded":true,"fileId":""}`)
	if savedAgreement.Code != http.StatusOK {
		t.Fatalf("save agreement: %d %s", savedAgreement.Code, savedAgreement.Body.String())
	}

	// Activity records the replaced action and the stage move.
	after := f.load(t, f.secret)
	if after.Engagement.Name != "Renamed item" || after.Engagement.Notes != "updated notes" ||
		after.Engagement.StageID != f.wonStage.String() {
		t.Fatalf("persisted core fields: %+v", after.Engagement)
	}
	if after.Engagement.NextAction.Text != "Call client" || after.Engagement.NextAction.OwnerID != ownerID {
		t.Fatalf("persisted action: %+v", after.Engagement.NextAction)
	}
	if after.Engagement.Quote.Status != "sent" || after.Engagement.Quote.Amount != "250.50" {
		t.Fatalf("persisted quote: %+v", after.Engagement.Quote)
	}
	if after.Engagement.AssigneeID != ownerID || !after.Engagement.Agreement.Recorded {
		t.Fatalf("persisted assignee/agreement: assignee=%d agreement=%+v", after.Engagement.AssigneeID, after.Engagement.Agreement)
	}
	sawStageMove := false
	for _, entry := range after.Activity {
		if entry.Kind == "stage" {
			sawStageMove = true
		}
	}
	if !sawStageMove {
		t.Fatalf("activity missing stage move: %+v", after.Activity)
	}

	// Clearing the action persists and records history.
	current := f.load(t, f.secret)
	cleared := post("/next-action", fmt.Sprintf(`{"text":"","dueDate":"","ownerId":0,"version":%d,"clear":true}`, current.Engagement.ActionVersion))
	if cleared.Code != http.StatusOK {
		t.Fatalf("clear action: %d %s", cleared.Code, cleared.Body.String())
	}
	if got := f.load(t, f.secret).Engagement.NextAction.Text; got != "" {
		t.Fatalf("cleared action persisted text: %q", got)
	}
}

func TestEngagementDetailConcurrentMoves(t *testing.T) {
	f := newEngagementDetailFixture(t)
	f.db.SetMaxOpenConns(4)
	body := fmt.Sprintf(`{"stageId":%q,"expectedStageId":%q}`, f.wonStage.String(), f.openStage.String())
	start := make(chan struct{})
	results := make(chan int, 2)
	for range 2 {
		go func() {
			<-start
			results <- f.request(http.MethodPost, f.path()+"/stage", body, f.secret, f.csrf).Code
		}()
	}
	close(start)
	first, second := <-results, <-results
	if !((first == http.StatusOK && second == http.StatusConflict) || (first == http.StatusConflict && second == http.StatusOK)) {
		t.Fatalf("concurrent moves: got %d and %d, want one success and one conflict", first, second)
	}
	detail := f.load(t, f.secret)
	if detail.Engagement.StageID != f.wonStage.String() || len(detail.Activity) != 1 {
		t.Fatalf("concurrent moves persisted unexpected stage or activity: %+v", detail)
	}
}

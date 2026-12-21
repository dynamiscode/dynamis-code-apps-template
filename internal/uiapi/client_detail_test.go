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

type clientDetailFixture struct {
	handler    http.Handler
	auth       *identity.Service
	db         *sql.DB
	owner      identity.BootstrapResult
	secret     string
	csrf       string
	reader     string // clients:read + client_fields:read, no update
	readerCSRF string
	plain      string // clients:read only (no client_fields:read, no update)
	outsider   string // workspace member without clients:read
	stranger   string // user in no workspace
	client     appclients.Client
	engSvc     *engagement.Service
	clientsSvc *appclients.Service
}

type clientDetailProblem struct {
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields"`
}

func newClientDetailFixture(t *testing.T) clientDetailFixture {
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
	engSvc := engagement.NewService(db, config.SQLite, service)
	handler := NewWithEngagement(service, engSvc, "service-secret", "https://app.example",
		WithClientDetail(clientsSvc))
	addMember := func(roleID, email, grants string) (string, string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, '%s', 1, '%s', '[]', '%s')`, roleID, roleID, grants), owner.WorkspaceID); err != nil {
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
		return memberSession.Secret, memberSession.CSRFSecret
	}
	reader, readerCSRF := addMember("client-reader-full", "reader@example.com", `[{"Permission":"clients:read"},{"Permission":"client_fields:read"}]`)
	plain, _ := addMember("client-reader-plain", "plain@example.com", `[{"Permission":"clients:read"}]`)
	outsider, _ := addMember("engagement-only", "outsider@example.com", `[{"Permission":"engagements:read"}]`)
	var strangerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, "stranger@example.com").Scan(&strangerID); err != nil {
		t.Fatalf("stranger: %v", err)
	}
	strangerSession, err := service.CreateSession(ctx, strangerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("stranger session: %v", err)
	}
	ownerActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	created, err := clientsSvc.Create(ctx, ownerActor, owner.WorkspaceID, appclients.Input{
		DisplayName: "Ada Lovelace", Email: "ada@example.com", Phone: "123", Notes: "first notes",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	return clientDetailFixture{
		handler: handler, auth: service, db: db, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		reader: reader, readerCSRF: readerCSRF, plain: plain, outsider: outsider,
		stranger: strangerSession.Secret, client: created, engSvc: engSvc, clientsSvc: clientsSvc,
	}
}

func (f clientDetailFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f clientDetailFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/clients/%s/detail", f.owner.WorkspaceID, f.client.ID.String())
}

func TestClientDetailScopedMutations(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	grants := `[{"Permission":"clients:read"},{"Permission":"clients:update","Conditions":["created_by_current_member"]},{"Permission":"clients:archive","Conditions":["created_by_current_member"]},{"Permission":"clients:restore","Conditions":["created_by_current_member"]}]`
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, grants, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE clients SET created_by_user_id = (SELECT id FROM users WHERE email = 'reader@example.com') WHERE id = ?`, f.client.ID); err != nil {
		t.Fatal(err)
	}
	owner, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := appclients.NewService(f.db, config.SQLite, f.auth, 50).Create(ctx, owner, f.owner.WorkspaceID, appclients.Input{DisplayName: "Other client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherPath := fmt.Sprintf("/workspaces/%d/clients/%s/detail", f.owner.WorkspaceID, hidden.ID.String())
	for _, tc := range []struct {
		name, grants             string
		update, archive, restore bool
	}{
		{"update", `[{"Permission":"clients:read"},{"Permission":"clients:update","Conditions":["created_by_current_member"]}]`, true, false, false},
		{"archive", `[{"Permission":"clients:read"},{"Permission":"clients:archive","Conditions":["created_by_current_member"]}]`, false, true, false},
		{"restore", `[{"Permission":"clients:read"},{"Permission":"clients:restore","Conditions":["created_by_current_member"]}]`, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, tc.grants, f.owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			for _, target := range []struct {
				path  string
				owned bool
			}{{f.path(), true}, {otherPath, false}} {
				rec := f.request(http.MethodGet, target.path, "", f.reader, "")
				if rec.Code != http.StatusOK {
					t.Fatalf("detail %s: %d %s", target.path, rec.Code, rec.Body.String())
				}
				body := decodeDetail(t, rec)
				if body.CanUpdate != (target.owned && tc.update) || body.CanArchive != (target.owned && tc.archive) || body.CanRestore != (target.owned && tc.restore) {
					t.Fatalf("detail %s action flags: update=%v archive=%v restore=%v", target.path, body.CanUpdate, body.CanArchive, body.CanRestore)
				}
			}
		})
	}
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, grants, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []struct {
		suffix string
		body   string
	}{
		{"", fmt.Sprintf(`{"version":%d,"displayName":"Changed","email":"","phone":"","notes":""}`, f.client.Version)},
		{"/archive", `{}`},
		{"/unarchive", `{}`},
	} {
		denied := f.request(http.MethodPost, otherPath+action.suffix, action.body, f.reader, f.readerCSRF)
		if denied.Code != http.StatusNotFound && denied.Code != http.StatusForbidden {
			t.Fatalf("other client %s: %d %s", action.suffix, denied.Code, denied.Body.String())
		}
		allowed := f.request(http.MethodPost, f.path()+action.suffix, action.body, f.reader, f.readerCSRF)
		if allowed.Code != http.StatusOK {
			t.Fatalf("owned client %s: %d %s", action.suffix, allowed.Code, allowed.Body.String())
		}
	}
	var name string
	var archivedAt sql.NullString
	if err := f.db.QueryRow(`SELECT display_name, archived_at FROM clients WHERE id = ?`, hidden.ID).Scan(&name, &archivedAt); err != nil {
		t.Fatal(err)
	}
	if name != "Other client" || archivedAt.Valid {
		t.Fatalf("other client changed: name=%q archived=%v", name, archivedAt.Valid)
	}
}

func TestClientDetailScopedReader(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"clients:read","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'client-reader-plain'`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE clients SET created_by_user_id = (SELECT id FROM users WHERE email = 'plain@example.com') WHERE id = ?`, f.client.ID); err != nil {
		t.Fatal(err)
	}
	rec := f.request(http.MethodGet, f.path(), "", f.plain, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Ada Lovelace") {
		t.Fatalf("owned detail: %d %s", rec.Code, rec.Body.String())
	}
	owner, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := appclients.NewService(f.db, config.SQLite, f.auth, 50).Create(ctx, owner, f.owner.WorkspaceID, appclients.Input{DisplayName: "Hidden client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/workspaces/%d/clients/%s/detail", f.owner.WorkspaceID, hidden.ID.String())
	rec = f.request(http.MethodGet, path, "", f.plain, "")
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "Hidden client") {
		t.Fatalf("hidden detail: %d %s", rec.Code, rec.Body.String())
	}
}

type clientDetailBody struct {
	WorkspaceID int64 `json:"workspaceId"`
	Client      struct {
		ID          string  `json:"id"`
		DisplayName string  `json:"displayName"`
		Email       string  `json:"email"`
		Version     int64   `json:"version"`
		ArchivedAt  *string `json:"archivedAt"`
	} `json:"client"`
	CustomValuesVisible bool `json:"customValuesVisible"`
	CustomValues        []struct {
		FieldID      string  `json:"fieldId"`
		Label        string  `json:"label"`
		Type         string  `json:"type"`
		Value        *string `json:"value"`
		DisplayValue string  `json:"displayValue"`
		Choices      []struct {
			Value string `json:"value"`
			Label string `json:"label"`
		} `json:"choices"`
	} `json:"customValues"`
	Timeline []struct {
		ID          string `json:"id"`
		Type        string `json:"type"`
		Text        string `json:"text"`
		AuthorEmail string `json:"authorEmail"`
	} `json:"timeline"`
	EngagementsEnabled bool `json:"engagementsEnabled"`
	Engagements        []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		StageName string `json:"stageName"`
	} `json:"engagements"`
	HasOpenStage        bool `json:"hasOpenStage"`
	CanCreateEngagement bool `json:"canCreateEngagement"`
	CanUpdate           bool `json:"canUpdate"`
	CanArchive          bool `json:"canArchive"`
	CanRestore          bool `json:"canRestore"`
}

func decodeDetail(t *testing.T, rec *httptest.ResponseRecorder) clientDetailBody {
	t.Helper()
	var body clientDetailBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode detail: %v (%s)", err, rec.Body.String())
	}
	return body
}

func TestClientDetailReadAndCustomValuesGate(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	ownerActor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	clientsSvc := appclients.NewService(f.db, config.SQLite, f.auth, 50)
	field, err := clientsSvc.DefineField(ctx, ownerActor, f.owner.WorkspaceID, appclients.FieldInput{Label: "Source", Type: appclients.FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("define field: %v", err)
	}
	choice, err := clientsSvc.DefineField(ctx, ownerActor, f.owner.WorkspaceID, appclients.FieldInput{Label: "Tier", Type: appclients.FieldTypeSingleChoice}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("define choice field: %v", err)
	}
	option, err := clientsSvc.AddOption(ctx, ownerActor, f.owner.WorkspaceID, choice.ID, "Gold", identity.AuditContext{})
	if err != nil {
		t.Fatalf("add option: %v", err)
	}
	current, err := clientsSvc.Get(ctx, ownerActor, f.owner.WorkspaceID, f.client.ID)
	if err != nil {
		t.Fatalf("get client: %v", err)
	}
	if _, err := clientsSvc.SetValue(ctx, ownerActor, f.owner.WorkspaceID, f.client.ID, current.Version, field.ID, "Referral", identity.AuditContext{}); err != nil {
		t.Fatalf("set text value: %v", err)
	}
	current, err = clientsSvc.Get(ctx, ownerActor, f.owner.WorkspaceID, f.client.ID)
	if err != nil {
		t.Fatalf("get client 2: %v", err)
	}
	if _, err := clientsSvc.SetValue(ctx, ownerActor, f.owner.WorkspaceID, f.client.ID, current.Version, choice.ID, option.ID.String(), identity.AuditContext{}); err != nil {
		t.Fatalf("set choice value: %v", err)
	}
	if _, err := clientsSvc.AddTimelineEntry(ctx, ownerActor, f.owner.WorkspaceID, f.client.ID, appclients.TimelineInput{Type: "call", Channel: "phone", Text: "Called Ada"}, identity.AuditContext{}); err != nil {
		t.Fatalf("add timeline: %v", err)
	}
	stage, err := f.engSvc.CreateStage(ctx, ownerActor, f.owner.WorkspaceID, engagement.StageInput{Name: "Discovery", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create stage: %v", err)
	}
	if _, err := f.engSvc.Create(ctx, ownerActor, f.owner.WorkspaceID, engagement.Input{Name: "Website redo", ClientID: f.client.ID, StageID: stage.ID}, identity.AuditContext{}); err != nil {
		t.Fatalf("create engagement: %v", err)
	}

	rec := f.request(http.MethodGet, f.path(), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reader detail = %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeDetail(t, rec)
	if body.Client.DisplayName != "Ada Lovelace" || !body.CustomValuesVisible {
		t.Fatalf("reader detail = %+v", body)
	}
	if len(body.CustomValues) != 2 {
		t.Fatalf("custom values = %+v", body.CustomValues)
	}
	if body.CustomValues[0].Value == nil || *body.CustomValues[0].Value != "Referral" {
		t.Fatalf("text value = %+v", body.CustomValues[0])
	}
	if body.CustomValues[1].DisplayValue != "Gold" || len(body.CustomValues[1].Choices) != 1 {
		t.Fatalf("choice value = %+v", body.CustomValues[1])
	}
	if len(body.Timeline) != 1 || body.Timeline[0].Text != "Called Ada" || body.Timeline[0].AuthorEmail != "owner@example.com" {
		t.Fatalf("timeline = %+v", body.Timeline)
	}
	if !body.EngagementsEnabled || len(body.Engagements) != 1 || body.Engagements[0].Name != "Website redo" || body.Engagements[0].StageName != "Discovery" {
		t.Fatalf("engagements = %+v enabled=%v", body.Engagements, body.EngagementsEnabled)
	}
	if !body.HasOpenStage {
		t.Fatalf("hasOpenStage = false")
	}
	// Numeric id form (workspace-home links) resolves the same client.
	numeric := f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/clients/%d/detail", f.owner.WorkspaceID, int64(f.client.ID)), "", f.reader, "")
	if numeric.Code != http.StatusOK {
		t.Fatalf("numeric detail = %d: %s", numeric.Code, numeric.Body.String())
	}

	plain := f.request(http.MethodGet, f.path(), "", f.plain, "")
	if plain.Code != http.StatusOK {
		t.Fatalf("plain reader detail = %d: %s", plain.Code, plain.Body.String())
	}
	plainBody := decodeDetail(t, plain)
	if plainBody.CustomValuesVisible || len(plainBody.CustomValues) != 0 {
		t.Fatalf("plain reader custom values leaked: %+v", plainBody)
	}
	if plainBody.Client.DisplayName != "Ada Lovelace" {
		t.Fatalf("plain reader client = %+v", plainBody.Client)
	}

	denied := f.request(http.MethodGet, f.path(), "", f.outsider, "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("outsider detail = %d: %s", denied.Code, denied.Body.String())
	}
	if strings.Contains(denied.Body.String(), "Ada Lovelace") {
		t.Fatalf("outsider response leaked client: %s", denied.Body.String())
	}
	concealed := f.request(http.MethodGet, f.path(), "", f.stranger, "")
	if concealed.Code != http.StatusNotFound {
		t.Fatalf("stranger detail = %d: %s", concealed.Code, concealed.Body.String())
	}
	if strings.Contains(concealed.Body.String(), "Ada Lovelace") {
		t.Fatalf("stranger response leaked client: %s", concealed.Body.String())
	}
	if anon := f.request(http.MethodGet, f.path(), "", "", ""); anon.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out detail = %d", anon.Code)
	}
}

func TestClientDetailMutations(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	ownerActor, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	clientsSvc := appclients.NewService(f.db, config.SQLite, f.auth, 50)
	field, err := clientsSvc.DefineField(ctx, ownerActor, f.owner.WorkspaceID, appclients.FieldInput{Label: "Source", Type: appclients.FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("define field: %v", err)
	}
	version := f.client.Version

	stale := f.request(http.MethodPost, f.path(), `{"version":99,"displayName":"Ada","email":"","phone":"","notes":""}`, f.secret, f.csrf)
	if stale.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale update = %d: %s", stale.Code, stale.Body.String())
	}
	var problem clientDetailProblem
	if err := json.Unmarshal(stale.Body.Bytes(), &problem); err != nil || problem.Code != "client-changed" {
		t.Fatalf("stale problem = %+v err=%v", problem, err)
	}
	badEmail := f.request(http.MethodPost, f.path(), fmt.Sprintf(`{"version":%d,"displayName":"Ada","email":"bad <a@b>","phone":"","notes":""}`, version), f.secret, f.csrf)
	if badEmail.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad email update = %d: %s", badEmail.Code, badEmail.Body.String())
	}
	var badEmailProblem clientDetailProblem
	if err := json.Unmarshal(badEmail.Body.Bytes(), &badEmailProblem); err != nil {
		t.Fatalf("bad email body: %v %s", err, badEmail.Body.String())
	}
	if badEmailProblem.Fields["email"] == "" {
		t.Fatalf("bad email problem = %+v", badEmailProblem)
	}
	updated := f.request(http.MethodPost, f.path(), fmt.Sprintf(`{"version":%d,"displayName":"Ada L.","email":"ada@example.com","phone":"9","notes":"edited"}`, version), f.secret, f.csrf)
	if updated.Code != http.StatusOK {
		t.Fatalf("update = %d: %s", updated.Code, updated.Body.String())
	}
	type clientDetailVersionBody struct {
		Client struct {
			DisplayName string `json:"displayName"`
			Version     int64  `json:"version"`
		} `json:"client"`
	}
	var updatedBody clientDetailVersionBody
	if err := json.Unmarshal(updated.Body.Bytes(), &updatedBody); err != nil {
		t.Fatal(err)
	}
	if updatedBody.Client.DisplayName != "Ada L." || updatedBody.Client.Version != version+1 {
		t.Fatalf("updated = %+v", updatedBody)
	}
	version = updatedBody.Client.Version

	readOnly := f.request(http.MethodPost, f.path(), fmt.Sprintf(`{"version":%d,"displayName":"Nope","email":"","phone":"","notes":""}`, version), f.reader, f.readerCSRF)
	if readOnly.Code != http.StatusForbidden {
		t.Fatalf("read-only update = %d: %s", readOnly.Code, readOnly.Body.String())
	}
	noCSRF := f.request(http.MethodPost, f.path(), fmt.Sprintf(`{"version":%d,"displayName":"Nope","email":"","phone":"","notes":""}`, version), f.secret, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("no-csrf update = %d", noCSRF.Code)
	}

	inline := f.request(http.MethodPost, f.path()+"/field", fmt.Sprintf(`{"field":"phone","value":"555","version":%d}`, version), f.secret, f.csrf)
	if inline.Code != http.StatusOK {
		t.Fatalf("inline field = %d: %s", inline.Code, inline.Body.String())
	}
	updatedBody = clientDetailVersionBody{}
	if err := json.Unmarshal(inline.Body.Bytes(), &updatedBody); err != nil {
		t.Fatalf("inline field body: %v %s", err, inline.Body.String())
	}
	version = updatedBody.Client.Version

	setValue := f.request(http.MethodPost, fmt.Sprintf("%s/values/%s", f.path(), field.ID.String()), fmt.Sprintf(`{"value":"Referral","version":%d}`, version), f.secret, f.csrf)
	if setValue.Code != http.StatusOK {
		t.Fatalf("set value = %d: %s", setValue.Code, setValue.Body.String())
	}
	updatedBody = clientDetailVersionBody{}
	if err := json.Unmarshal(setValue.Body.Bytes(), &updatedBody); err != nil {
		t.Fatalf("set value body: %v %s", err, setValue.Body.String())
	}
	version = updatedBody.Client.Version
	clearValue := f.request(http.MethodPost, fmt.Sprintf("%s/values/%s/clear", f.path(), field.ID.String()), fmt.Sprintf(`{"version":%d}`, version), f.secret, f.csrf)
	if clearValue.Code != http.StatusOK {
		t.Fatalf("clear value = %d: %s", clearValue.Code, clearValue.Body.String())
	}

	added := f.request(http.MethodPost, f.path()+"/timeline", `{"type":"note","channel":"","text":"  "}`, f.secret, f.csrf)
	if added.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank timeline = %d: %s", added.Code, added.Body.String())
	}
	added = f.request(http.MethodPost, f.path()+"/timeline", `{"type":"note","channel":"email","text":"Sent summary"}`, f.secret, f.csrf)
	if added.Code != http.StatusCreated {
		t.Fatalf("add timeline = %d: %s", added.Code, added.Body.String())
	}
	message := `{"type":"message","direction":"incoming","channel":"email","text":"Manual message","requestKey":"request-1","correctsId":null}`
	added = f.request(http.MethodPost, f.path()+"/timeline", message, f.secret, f.csrf)
	if added.Code != http.StatusCreated {
		t.Fatalf("record message = %d: %s", added.Code, added.Body.String())
	}
	retry := f.request(http.MethodPost, f.path()+"/timeline", message, f.secret, f.csrf)
	if retry.Code != http.StatusCreated || retry.Body.String() != added.Body.String() {
		t.Fatalf("retry = %d %s, first = %s", retry.Code, retry.Body.String(), added.Body.String())
	}
	denied := f.request(http.MethodPost, f.path()+"/timeline", message, f.reader, f.readerCSRF)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("reader record message = %d: %s", denied.Code, denied.Body.String())
	}

	archived := f.request(http.MethodPost, f.path()+"/archive", `{}`, f.secret, f.csrf)
	if archived.Code != http.StatusOK {
		t.Fatalf("archive = %d: %s", archived.Code, archived.Body.String())
	}
	var archiveBody struct {
		Client struct {
			ArchivedAt *string `json:"archivedAt"`
		} `json:"client"`
	}
	if err := json.Unmarshal(archived.Body.Bytes(), &archiveBody); err != nil || archiveBody.Client.ArchivedAt == nil {
		t.Fatalf("archive body = %+v err=%v", archiveBody, err)
	}
	restored := f.request(http.MethodPost, f.path()+"/unarchive", `{}`, f.secret, f.csrf)
	if restored.Code != http.StatusOK {
		t.Fatalf("unarchive = %d: %s", restored.Code, restored.Body.String())
	}
	if err := json.Unmarshal(restored.Body.Bytes(), &archiveBody); err != nil || archiveBody.Client.ArchivedAt != nil {
		t.Fatalf("unarchive body = %+v err=%v", archiveBody, err)
	}
	readerArchive := f.request(http.MethodPost, f.path()+"/archive", `{}`, f.reader, f.readerCSRF)
	if readerArchive.Code != http.StatusForbidden {
		t.Fatalf("reader archive = %d: %s", readerArchive.Code, readerArchive.Body.String())
	}
}

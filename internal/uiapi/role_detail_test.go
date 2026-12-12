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

type roleDetailFixture struct {
	handler  http.Handler
	without  http.Handler
	service  *identity.Service
	owner    identity.BootstrapResult
	secret   string
	csrf     string
	viewer   string
	viewerCS string
	stranger string
}

func newRoleDetailFixture(t *testing.T) roleDetailFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'role-support', 1, 'Support', '[]', '[{"Permission":"clients:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatalf("insert support role: %v", err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	handler := New(service, "service-secret", "https://app.example", WithRoleDetail(service))
	without := New(service, "service-secret", "https://app.example")
	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.MembersCreate)
	if err != nil {
		t.Fatalf("inviter authorize: %v", err)
	}
	makeUser := func(email, roleID, grants string) (string, string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, ?, '[]', ?)`, owner.WorkspaceID, roleID, roleID, grants); err != nil {
			t.Fatalf("insert role %s: %v", roleID, err)
		}
		var user identity.UserID
		if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES (?, 'now') RETURNING id`, email).Scan(&user); err != nil {
			t.Fatalf("insert user %s: %v", email, err)
		}
		if err := service.AddMember(ctx, inviter, user, identity.Member, identity.AuditContext{}, identity.WorkspaceRoleID(roleID)); err != nil {
			t.Fatalf("add member %s: %v", email, err)
		}
		s, err := service.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatalf("session %s: %v", email, err)
		}
		return s.Secret, s.CSRFSecret
	}
	viewer, viewerCS := makeUser("viewer@example.com", "role-viewer", `[{"Permission":"roles:read"}]`)
	stranger, _ := makeUser("stranger@example.com", "role-stranger", `[]`)
	return roleDetailFixture{
		handler: handler, without: without, service: service, owner: owner,
		secret: session.Secret, csrf: session.CSRFSecret,
		viewer: viewer, viewerCS: viewerCS, stranger: stranger,
	}
}

func (f roleDetailFixture) requestOn(h http.Handler, method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f roleDetailFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	return f.requestOn(f.handler, method, path, body, secret, csrf)
}

func (f roleDetailFixture) path(roleID string) string {
	return fmt.Sprintf("/workspaces/%d/settings/roles/%s/detail", f.owner.WorkspaceID, roleID)
}

type roleTestGrant struct {
	Permission string   `json:"permission"`
	Conditions []string `json:"conditions"`
}

type roleTestRole struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Version   int64           `json:"version"`
	ParentIDs []string        `json:"parentIds"`
	Grants    []roleTestGrant `json:"grants"`
}

type roleTestContext struct {
	WorkspaceID int64         `json:"workspaceId"`
	RoleID      string        `json:"roleId"`
	Role        *roleTestRole `json:"role"`
	Roles       []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"roles"`
	Catalog []struct {
		Permission string   `json:"permission"`
		Group      string   `json:"group"`
		Action     string   `json:"action"`
		Conditions []string `json:"conditions"`
	} `json:"catalog"`
	CanCreate bool `json:"canCreate"`
	CanUpdate bool `json:"canUpdate"`
	CanDelete bool `json:"canDelete"`
}

func decodeRoleTestContext(t *testing.T, rec *httptest.ResponseRecorder) roleTestContext {
	t.Helper()
	var body roleTestContext
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode context: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func decodeRoleProblem(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v (body %q)", err, rec.Body.String())
	}
	return problem.Code
}

func decodeRoleToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		PreviewToken string `json:"previewToken"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode impact: %v (body %q)", err, rec.Body.String())
	}
	if body.PreviewToken == "" {
		t.Fatalf("impact missing preview token: %q", rec.Body.String())
	}
	return body.PreviewToken
}

func TestRoleDetail(t *testing.T) {
	f := newRoleDetailFixture(t)

	if rec := f.requestOn(f.without, http.MethodGet, f.path("role-support"), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET without service = %d, want 404", rec.Code)
	}
	if rec := f.request(http.MethodGet, f.path("role-support"), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	if rec := f.request(http.MethodGet, f.path("role-support"), "", f.stranger, ""); rec.Code != http.StatusForbidden || decodeRoleProblem(t, rec) != "role-detail-denied" {
		t.Fatalf("stranger GET = %d (%s), want 403 role-detail-denied", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, f.path("missing"), "", f.secret, ""); rec.Code != http.StatusNotFound || decodeRoleProblem(t, rec) != "role-not-found" {
		t.Fatalf("unknown GET = %d (%s), want 404 role-not-found", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, f.path("owner"), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("builtin-id GET = %d, want 404", rec.Code)
	}

	rec := f.request(http.MethodGet, f.path("role-support"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	ctx := decodeRoleTestContext(t, rec)
	if ctx.Role == nil || ctx.Role.Name != "Support" || ctx.Role.Version != 1 {
		t.Fatalf("owner role = %+v, want Support v1", ctx.Role)
	}
	if len(ctx.Role.Grants) != 1 || ctx.Role.Grants[0].Permission != "clients:read" {
		t.Fatalf("owner grants = %+v, want clients:read", ctx.Role.Grants)
	}
	if !ctx.CanCreate || !ctx.CanUpdate || !ctx.CanDelete {
		t.Fatalf("owner facts = create:%v update:%v delete:%v, want all true", ctx.CanCreate, ctx.CanUpdate, ctx.CanDelete)
	}
	foundCatalog := false
	for _, e := range ctx.Catalog {
		if e.Permission == "clients:create" && e.Group == "clients" {
			foundCatalog = true
		}
	}
	if !foundCatalog || len(ctx.Catalog) == 0 {
		t.Fatalf("catalog = %d entries, want clients:create present", len(ctx.Catalog))
	}

	// Viewer: read-only facts, preview denied.
	rec = f.request(http.MethodGet, f.path("role-support"), "", f.viewer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET = %d (%s)", rec.Code, rec.Body.String())
	}
	if v := decodeRoleTestContext(t, rec); v.CanUpdate || v.CanCreate || v.CanDelete {
		t.Fatalf("viewer facts = %+v, want read-only", v)
	}
	updateBody := `{"kind":"update","expectedVersion":1,"name":"Support","parentIds":[],"grants":[{"permission":"clients:read","conditions":[]},{"permission":"clients:create","conditions":[]}]}`
	if rec := f.request(http.MethodPost, f.path("role-support")+"/preview", updateBody, f.viewer, f.viewerCS); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer preview = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path("role-support")+"/preview", updateBody, f.secret, "bogus"); rec.Code != http.StatusForbidden {
		t.Fatalf("bad CSRF preview = %d, want 403", rec.Code)
	}

	// Owner preview, confirm gate, then apply; grants persist, version bumps.
	rec = f.request(http.MethodPost, f.path("role-support")+"/preview", updateBody, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner preview = %d (%s)", rec.Code, rec.Body.String())
	}
	token := decodeRoleToken(t, rec)
	applyBase := strings.TrimSuffix(updateBody, "}")
	noConfirm := applyBase + `,"previewToken":"` + token + `","confirm":false}`
	if rec := f.request(http.MethodPost, f.path("role-support")+"/apply", noConfirm, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity || decodeRoleProblem(t, rec) != "role-change-confirm-required" {
		t.Fatalf("apply without confirm = %d (%s), want 422 confirm-required", rec.Code, rec.Body.String())
	}
	confirmed := applyBase + `,"previewToken":"` + token + `","confirm":true}`
	rec = f.request(http.MethodPost, f.path("role-support")+"/apply", confirmed, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner apply = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, f.path("role-support"), "", f.secret, "")
	got := decodeRoleTestContext(t, rec)
	if got.Role == nil || got.Role.Version != 2 {
		t.Fatalf("after apply role = %+v, want version 2", got.Role)
	}
	hasCreate := false
	for _, g := range got.Role.Grants {
		if g.Permission == "clients:create" {
			hasCreate = true
		}
	}
	if !hasCreate {
		t.Fatalf("after apply grants = %+v, want clients:create persisted", got.Role.Grants)
	}

	// Stale expected version: 409.
	rec = f.request(http.MethodPost, f.path("role-support")+"/preview", `{"kind":"update","expectedVersion":2,"name":"Support","parentIds":[],"grants":[{"permission":"clients:read","conditions":[]}]}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("second preview = %d (%s)", rec.Code, rec.Body.String())
	}
	token2 := decodeRoleToken(t, rec)
	stale := `{"kind":"update","expectedVersion":1,"name":"Support","parentIds":[],"grants":[{"permission":"clients:read","conditions":[]}],"previewToken":"` + token2 + `","confirm":true}`
	if rec := f.request(http.MethodPost, f.path("role-support")+"/apply", stale, f.secret, f.csrf); rec.Code != http.StatusConflict || decodeRoleProblem(t, rec) != "role-change-stale" {
		t.Fatalf("stale apply = %d (%s), want 409 role-change-stale", rec.Code, rec.Body.String())
	}

	// Invalid grant: 422.
	if rec := f.request(http.MethodPost, f.path("role-support")+"/preview", `{"kind":"update","expectedVersion":2,"name":"Support","parentIds":[],"grants":[{"permission":"bogus:read","conditions":[]}]}`, f.secret, f.csrf); rec.Code != http.StatusUnprocessableEntity || decodeRoleProblem(t, rec) != "role-change-invalid" {
		t.Fatalf("invalid preview = %d (%s), want 422 role-change-invalid", rec.Code, rec.Body.String())
	}

	// Create mode: GET new, preview+apply, persisted in the role list.
	rec = f.request(http.MethodGet, f.path("new"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("create GET = %d (%s)", rec.Code, rec.Body.String())
	}
	if c := decodeRoleTestContext(t, rec); c.Role != nil || c.RoleID != "new" {
		t.Fatalf("create context = role:%+v id:%q, want null role + new", c.Role, c.RoleID)
	}
	createBody := `{"kind":"create","expectedVersion":0,"name":"Analyst","parentIds":[],"grants":[{"permission":"clients:read","conditions":[]}]}`
	rec = f.request(http.MethodPost, f.path("new")+"/preview", createBody, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("create preview = %d (%s)", rec.Code, rec.Body.String())
	}
	createToken := decodeRoleToken(t, rec)
	createApply := strings.TrimSuffix(createBody, "}") + `,"previewToken":"` + createToken + `","confirm":true}`
	if rec := f.request(http.MethodPost, f.path("new")+"/apply", createApply, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("create apply = %d (%s)", rec.Code, rec.Body.String())
	}
	principal, err := f.service.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, identity.RolesRead)
	if err != nil {
		t.Fatalf("owner authorize: %v", err)
	}
	roles, err := f.service.ListWorkspaceRoles(context.Background(), principal)
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	foundAnalyst := false
	for _, r := range roles {
		if r.Name == "Analyst" {
			foundAnalyst = true
		}
	}
	if !foundAnalyst {
		t.Fatalf("created role Analyst not persisted: %+v", roles)
	}

	// Delete: preview+apply, then GET is 404.
	deleteBody := `{"kind":"delete","expectedVersion":2,"name":"","parentIds":[],"grants":[]}`
	rec = f.request(http.MethodPost, f.path("role-support")+"/preview", deleteBody, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete preview = %d (%s)", rec.Code, rec.Body.String())
	}
	deleteToken := decodeRoleToken(t, rec)
	deleteApply := strings.TrimSuffix(deleteBody, "}") + `,"previewToken":"` + deleteToken + `","confirm":true}`
	if rec := f.request(http.MethodPost, f.path("role-support")+"/apply", deleteApply, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("delete apply = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodGet, f.path("role-support"), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET after delete = %d, want 404", rec.Code)
	}
}

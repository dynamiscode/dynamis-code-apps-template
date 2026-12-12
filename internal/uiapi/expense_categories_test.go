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
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type expenseCategoriesFixture struct {
	handler      http.Handler
	owner        identity.BootstrapResult
	secret       string
	csrf         string
	viewerSecret string
	viewerCSRF   string
	withoutSvc   http.Handler
}

func newExpenseCategoriesFixture(t *testing.T) expenseCategoriesFixture {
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
	handler := New(service, "service-secret", "https://app.example",
		WithExpenseCategories(transactions.NewService(db, service)))
	withoutSvc := New(service, "service-secret", "https://app.example")

	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("inviter authorize: %v", err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "category-viewer", Grants: []identity.RoleGrant{{Permission: "expense_categories:read"}}}}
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
		if candidate.Name == "category-viewer" {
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
	return expenseCategoriesFixture{
		handler: handler, owner: owner, secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSession.Secret, viewerCSRF: viewerSession.CSRFSecret,
		withoutSvc: withoutSvc,
	}
}

func (f expenseCategoriesFixture) requestOn(h http.Handler, method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+path, reader)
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

func (f expenseCategoriesFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	return f.requestOn(f.handler, method, path, body, secret, csrf)
}

func (f expenseCategoriesFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/transactions/categories%s", f.owner.WorkspaceID, suffix)
}

type expenseCategoryTestJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type expenseCategoriesTestContextJSON struct {
	WorkspaceID int64                     `json:"workspaceId"`
	CanRead     bool                      `json:"canRead"`
	CanCreate   bool                      `json:"canCreate"`
	CanUpdate   bool                      `json:"canUpdate"`
	CanArchive  bool                      `json:"canArchive"`
	Categories  []expenseCategoryTestJSON `json:"categories"`
}

func decodeCategoriesContext(t *testing.T, rec *httptest.ResponseRecorder) expenseCategoriesTestContextJSON {
	t.Helper()
	var body expenseCategoriesTestContextJSON
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode context: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func decodeCategoryProblem(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var problem struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v (body %q)", err, rec.Body.String())
	}
	return problem.Code, problem.Fields
}

func TestExpenseCategories(t *testing.T) {
	f := newExpenseCategoriesFixture(t)

	// Without the transactions service composed the operations stay 404.
	if rec := f.requestOn(f.withoutSvc, http.MethodGet, f.path(""), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET without service = %d, want 404", rec.Code)
	}
	// Signed-out is unauthorized.
	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	// Viewer can read the list but holds no mutation permission.
	rec := f.request(http.MethodGet, f.path(""), "", f.viewerSecret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET = %d (%s)", rec.Code, rec.Body.String())
	}
	viewerCtx := decodeCategoriesContext(t, rec)
	if !viewerCtx.CanRead || viewerCtx.CanCreate || viewerCtx.CanUpdate || viewerCtx.CanArchive {
		t.Fatalf("viewer facts = %+v, want read-only", viewerCtx)
	}
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Blocked"}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	// Owner sees an empty list and all permission facts.
	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx := decodeCategoriesContext(t, rec)
	if !ownerCtx.CanRead || !ownerCtx.CanCreate || !ownerCtx.CanUpdate || !ownerCtx.CanArchive {
		t.Fatalf("owner facts = %+v, want all true", ownerCtx)
	}
	if len(ownerCtx.Categories) != 0 {
		t.Fatalf("initial categories = %+v, want none (viewer create must persist nothing)", ownerCtx.Categories)
	}
	// Missing CSRF is forbidden.
	if rec := f.request(http.MethodPost, f.path(""), `{"name":"Travel"}`, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF = %d, want 403", rec.Code)
	}
	// Create persists.
	rec = f.request(http.MethodPost, f.path(""), `{"name":"Travel"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner create = %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Category expenseCategoryTestJSON `json:"category"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Category.ID == "" || created.Category.Name != "Travel" || created.Category.Archived {
		t.Fatalf("created = %+v", created.Category)
	}
	id := created.Category.ID
	// Duplicate active name is a per-field 422.
	rec = f.request(http.MethodPost, f.path(""), `{"name":" Travel "}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate create = %d (%s)", rec.Code, rec.Body.String())
	}
	if code, fields := decodeCategoryProblem(t, rec); code != "category-duplicate" || fields["name"] == "" {
		t.Fatalf("duplicate problem = %q fields=%v", code, fields)
	}
	// Blank name is a per-field 422.
	rec = f.request(http.MethodPost, f.path(""), `{"name":" "}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank create = %d (%s)", rec.Code, rec.Body.String())
	}
	if code, fields := decodeCategoryProblem(t, rec); code != "category-invalid" || fields["name"] == "" {
		t.Fatalf("blank problem = %q fields=%v", code, fields)
	}
	// Rename persists.
	rec = f.request(http.MethodPost, f.path("/"+id+"/rename"), `{"name":"Equipment"}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner rename = %d (%s)", rec.Code, rec.Body.String())
	}
	var renamed struct {
		Category expenseCategoryTestJSON `json:"category"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&renamed); err != nil {
		t.Fatalf("decode rename: %v", err)
	}
	if renamed.Category.Name != "Equipment" {
		t.Fatalf("renamed = %+v", renamed.Category)
	}
	// Malformed category id is 400.
	if rec := f.request(http.MethodPost, f.path("/not-an-id/rename"), `{"name":"X"}`, f.secret, f.csrf); rec.Code != http.StatusBadRequest {
		t.Fatalf("rename malformed id = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	// A viewer cannot rename either.
	if rec := f.request(http.MethodPost, f.path("/"+id+"/rename"), `{"name":"Blocked"}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer rename = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	// Archive retains the category for history.
	rec = f.request(http.MethodPost, f.path("/"+id+"/archive"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner archive = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET after archive = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx = decodeCategoriesContext(t, rec)
	if len(ownerCtx.Categories) != 1 || ownerCtx.Categories[0].ID != id || ownerCtx.Categories[0].Name != "Equipment" || !ownerCtx.Categories[0].Archived {
		t.Fatalf("after archive = %+v, want retained archived Equipment", ownerCtx.Categories)
	}
	// Renaming an archived category is invalid.
	rec = f.request(http.MethodPost, f.path("/"+id+"/rename"), `{"name":"Again"}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("rename archived = %d (%s)", rec.Code, rec.Body.String())
	}
	if code, fields := decodeCategoryProblem(t, rec); code != "category-invalid" || fields["name"] == "" {
		t.Fatalf("rename archived problem = %q fields=%v", code, fields)
	}
}

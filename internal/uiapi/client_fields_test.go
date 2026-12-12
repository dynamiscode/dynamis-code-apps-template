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
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type clientFieldsFixture struct {
	handler       http.Handler
	owner         identity.BootstrapResult
	secret        string
	csrf          string
	viewerSecret  string
	viewerCSRF    string
	creatorSecret string
	creatorCSRF   string
	withoutSvc    http.Handler
}

func newClientFieldsFixture(t *testing.T) clientFieldsFixture {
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
		WithClientFields(clients.NewService(db, config.SQLite, service, 50)))
	withoutSvc := New(service, "service-secret", "https://app.example")

	inviter, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatalf("inviter authorize: %v", err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "field-viewer", Grants: []identity.RoleGrant{{Permission: "client_fields:read"}}}}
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
		if candidate.Name == "field-viewer" {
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
	creatorChange := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "field-creator", Grants: []identity.RoleGrant{{Permission: "client_fields:create"}}}}
	creatorPreview, err := service.PreviewWorkspaceRoleChange(ctx, inviter, creatorChange, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatalf("preview creator role: %v", err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, inviter, creatorChange, creatorPreview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatalf("apply creator role: %v", err)
	}
	roles, err = service.ListWorkspaceRoles(ctx, inviter)
	if err != nil {
		t.Fatalf("list creator roles: %v", err)
	}
	var creatorRoleID identity.WorkspaceRoleID
	for _, candidate := range roles {
		if candidate.Name == "field-creator" {
			creatorRoleID = candidate.ID
		}
	}
	if creatorRoleID == "" {
		t.Fatal("creator role not found")
	}
	creatorInvitation, err := service.CreateInvitation(ctx, inviter, "creator@example.com", identity.Member, time.Hour, identity.AuditContext{}, creatorRoleID)
	if err != nil {
		t.Fatalf("create creator invitation: %v", err)
	}
	creatorProof, err := service.BeginInvitationEmailVerification(ctx, creatorInvitation.Secret)
	if err != nil {
		t.Fatalf("begin creator proof: %v", err)
	}
	creatorID, _, err := service.CreateInvitedLocalUser(ctx, creatorProof.Secret, "creator-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatalf("create creator user: %v", err)
	}
	creatorSession, err := service.CreateSession(ctx, creatorID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("creator session: %v", err)
	}
	return clientFieldsFixture{
		handler: handler, owner: owner, secret: session.Secret, csrf: session.CSRFSecret,
		viewerSecret: viewerSession.Secret, viewerCSRF: viewerSession.CSRFSecret,
		creatorSecret: creatorSession.Secret, creatorCSRF: creatorSession.CSRFSecret,
		withoutSvc: withoutSvc,
	}
}

func (f clientFieldsFixture) requestOn(h http.Handler, method, path, body, secret, csrf string) *httptest.ResponseRecorder {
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

func (f clientFieldsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	return f.requestOn(f.handler, method, path, body, secret, csrf)
}

func (f clientFieldsFixture) path(suffix string) string {
	return fmt.Sprintf("/workspaces/%d/settings/client-fields%s", f.owner.WorkspaceID, suffix)
}

type clientFieldOptionTestJSON struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type clientFieldTestJSON struct {
	ID       string                      `json:"id"`
	Label    string                      `json:"label"`
	Type     string                      `json:"type"`
	Archived bool                        `json:"archived"`
	Options  []clientFieldOptionTestJSON `json:"options"`
}

type clientFieldsTestContextJSON struct {
	WorkspaceID int64                 `json:"workspaceId"`
	CanRead     bool                  `json:"canRead"`
	CanCreate   bool                  `json:"canCreate"`
	CanArchive  bool                  `json:"canArchive"`
	CanRestore  bool                  `json:"canRestore"`
	CanDelete   bool                  `json:"canDelete"`
	Fields      []clientFieldTestJSON `json:"fields"`
}

func decodeClientFieldsContext(t *testing.T, rec *httptest.ResponseRecorder) clientFieldsTestContextJSON {
	t.Helper()
	var body clientFieldsTestContextJSON
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode context: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func decodeClientFieldResult(t *testing.T, rec *httptest.ResponseRecorder) (clientFieldTestJSON, clientFieldOptionTestJSON) {
	t.Helper()
	var body struct {
		Field  clientFieldTestJSON       `json:"field"`
		Option clientFieldOptionTestJSON `json:"option"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode result: %v (body %q)", err, rec.Body.String())
	}
	return body.Field, body.Option
}

func decodeClientFieldProblem(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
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

func TestClientFields(t *testing.T) {
	f := newClientFieldsFixture(t)

	if rec := f.requestOn(f.withoutSvc, http.MethodGet, f.path(""), "", f.secret, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET without service = %d, want 404", rec.Code)
	}
	if rec := f.request(http.MethodGet, f.path(""), "", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET = %d, want 401", rec.Code)
	}
	rec := f.request(http.MethodGet, f.path(""), "", f.viewerSecret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer GET = %d (%s)", rec.Code, rec.Body.String())
	}
	viewerCtx := decodeClientFieldsContext(t, rec)
	if !viewerCtx.CanRead || viewerCtx.CanCreate || viewerCtx.CanArchive || viewerCtx.CanRestore || viewerCtx.CanDelete {
		t.Fatalf("viewer facts = %+v, want read-only", viewerCtx)
	}
	if rec := f.request(http.MethodPost, f.path(""), `{"label":"Blocked","type":"text"}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner GET = %d (%s)", rec.Code, rec.Body.String())
	}
	ownerCtx := decodeClientFieldsContext(t, rec)
	if !ownerCtx.CanRead || !ownerCtx.CanCreate || !ownerCtx.CanArchive || !ownerCtx.CanRestore || !ownerCtx.CanDelete {
		t.Fatalf("owner facts = %+v, want all true", ownerCtx)
	}
	if len(ownerCtx.Fields) != 0 {
		t.Fatalf("initial fields = %+v, want none", ownerCtx.Fields)
	}
	if rec := f.request(http.MethodPost, f.path(""), `{"label":"Note","type":"text"}`, f.secret, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF = %d, want 403", rec.Code)
	}
	// Invalid label/type is a per-field 422 and persists nothing.
	rec = f.request(http.MethodPost, f.path(""), `{"label":" ","type":"text"}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid create = %d (%s), want 422", rec.Code, rec.Body.String())
	}
	if code, fields := decodeClientFieldProblem(t, rec); code != "field-invalid" || fields["label"] == "" {
		t.Fatalf("invalid problem = %q fields=%v", code, fields)
	}
	// Create a single-choice field and an option on it.
	rec = f.request(http.MethodPost, f.path(""), `{"label":"Tier","type":"single_choice"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner create = %d (%s)", rec.Code, rec.Body.String())
	}
	field, _ := decodeClientFieldResult(t, rec)
	if field.ID == "" || field.Label != "Tier" || field.Type != "single_choice" || field.Archived {
		t.Fatalf("created field = %+v", field)
	}
	fid := field.ID
	rec = f.request(http.MethodPost, f.path("/"+fid+"/options"), `{"label":"Gold"}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add option = %d (%s)", rec.Code, rec.Body.String())
	}
	_, option := decodeClientFieldResult(t, rec)
	if option.ID == "" || option.Label != "Gold" {
		t.Fatalf("created option = %+v", option)
	}
	oid := option.ID
	// Invalid option is 422 on the label field.
	rec = f.request(http.MethodPost, f.path("/"+fid+"/options"), `{"label":""}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid option = %d (%s), want 422", rec.Code, rec.Body.String())
	}
	if code, fields := decodeClientFieldProblem(t, rec); code != "option-invalid" || fields["label"] == "" {
		t.Fatalf("option problem = %q fields=%v", code, fields)
	}
	// Delete of an active (in-use) field is rejected Go-side with 409.
	rec = f.request(http.MethodPost, f.path("/"+fid+"/delete"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete active = %d (%s), want 409", rec.Code, rec.Body.String())
	}
	if code, _ := decodeClientFieldProblem(t, rec); code != "field-not-archived" {
		t.Fatalf("delete active code = %q, want field-not-archived", code)
	}
	// Archive, then restore, then option still listed.
	rec = f.request(http.MethodPost, f.path("/"+fid+"/archive"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive = %d (%s)", rec.Code, rec.Body.String())
	}
	archived, _ := decodeClientFieldResult(t, rec)
	if !archived.Archived {
		t.Fatalf("archived field = %+v", archived)
	}
	// Adding an option to an archived field is 409.
	if rec := f.request(http.MethodPost, f.path("/"+fid+"/options"), `{"label":"Silver"}`, f.secret, f.csrf); rec.Code != http.StatusConflict {
		t.Fatalf("option on archived = %d (%s), want 409", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+fid+"/restore"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore = %d (%s)", rec.Code, rec.Body.String())
	}
	// Delete the option, archive, delete permanently.
	rec = f.request(http.MethodPost, f.path("/"+fid+"/options/"+oid+"/delete"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete option = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := f.request(http.MethodPost, f.path("/"+fid+"/archive"), `{}`, f.secret, f.csrf); rec.Code != http.StatusOK {
		t.Fatalf("re-archive = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodPost, f.path("/"+fid+"/delete"), `{}`, f.secret, f.csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete archived = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("final GET = %d (%s)", rec.Code, rec.Body.String())
	}
	if ctx := decodeClientFieldsContext(t, rec); len(ctx.Fields) != 0 {
		t.Fatalf("final fields = %+v, want none", ctx.Fields)
	}
	// Missing field is 404.
	if rec := f.request(http.MethodPost, f.path("/nope/archive"), `{}`, f.secret, f.csrf); rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
		t.Fatalf("missing field archive = %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestClientFieldBatch(t *testing.T) {
	f := newClientFieldsFixture(t)

	if rec := f.requestOn(f.withoutSvc, http.MethodPost, f.path("/batch"), `{"label":"Batch","type":"single_choice","options":["Gold"]}`, f.secret, f.csrf); rec.Code != http.StatusNotFound {
		t.Fatalf("batch without service = %d, want 404", rec.Code)
	}
	if rec := f.request(http.MethodPost, f.path("/batch"), `{"label":"Blocked","type":"single_choice","options":["Gold"]}`, f.viewerSecret, f.viewerCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer batch = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec := f.request(http.MethodPost, f.path("/batch"), `{"label":"Tier","type":"single_choice","options":["Gold","Silver"]}`, f.secret, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner batch = %d (%s)", rec.Code, rec.Body.String())
	}
	field, _ := decodeClientFieldResult(t, rec)
	if field.Label != "Tier" || len(field.Options) != 2 || field.Options[0].Label != "Gold" || field.Options[1].Label != "Silver" {
		t.Fatalf("batch field = %+v", field)
	}

	// A blank option rejects the whole batch and persists nothing.
	rec = f.request(http.MethodPost, f.path("/batch"), `{"label":"Bad","type":"single_choice","options":["Gold"," "]}`, f.secret, f.csrf)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank option batch = %d (%s), want 422", rec.Code, rec.Body.String())
	}
	if code, _ := decodeClientFieldProblem(t, rec); code != "option-invalid" {
		t.Fatalf("blank option code = %q, want option-invalid", code)
	}
	// 101 options is the option cap, also atomic.
	body := strings.Builder{}
	body.WriteString(`{"label":"Many","type":"single_choice","options":[`)
	for i := range 101 {
		if i > 0 {
			body.WriteString(",")
		}
		body.WriteString(`"Option"`)
	}
	body.WriteString(`]}`)
	rec = f.request(http.MethodPost, f.path("/batch"), body.String(), f.secret, f.csrf)
	if rec.Code != http.StatusConflict {
		t.Fatalf("over-cap batch = %d (%s), want 409", rec.Code, rec.Body.String())
	}
	if code, _ := decodeClientFieldProblem(t, rec); code != "option-limit" {
		t.Fatalf("over-cap code = %q, want option-limit", code)
	}

	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	if ctx := decodeClientFieldsContext(t, rec); len(ctx.Fields) != 1 || ctx.Fields[0].Label != "Tier" {
		t.Fatalf("fields after failed batches = %+v, want only Tier", ctx.Fields)
	}

	// A create-only editor gets blind success: no field, no options carried
	// back, but the write lands for readers.
	rec = f.request(http.MethodPost, f.path("/batch"), `{"label":"SecretTier","type":"single_choice","options":["ConcealedOption"]}`, f.creatorSecret, f.creatorCSRF)
	if rec.Code != http.StatusCreated {
		t.Fatalf("creator batch = %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SecretTier") || strings.Contains(rec.Body.String(), "ConcealedOption") {
		t.Fatalf("creator batch leaked the write: %s", rec.Body.String())
	}
	var concealed struct {
		Field  *clientFieldTestJSON       `json:"field"`
		Option *clientFieldOptionTestJSON `json:"option"`
		Saved  bool                       `json:"saved"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&concealed); err != nil {
		t.Fatalf("decode creator batch: %v", err)
	}
	if concealed.Field != nil || concealed.Option != nil || !concealed.Saved {
		t.Fatalf("creator batch = %+v, want blind success", concealed)
	}
	rec = f.request(http.MethodGet, f.path(""), "", f.secret, "")
	ctx := decodeClientFieldsContext(t, rec)
	found := false
	for _, candidate := range ctx.Fields {
		if candidate.Label == "SecretTier" && len(candidate.Options) == 1 && candidate.Options[0].Label == "ConcealedOption" {
			found = true
		}
	}
	if !found {
		t.Fatalf("creator field not visible to owner: %+v", ctx.Fields)
	}
}

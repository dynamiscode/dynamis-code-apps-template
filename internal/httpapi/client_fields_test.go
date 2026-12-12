package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestClientFieldDefineArchiveRestoreOverREST(t *testing.T) {
	handler, _, workspaceID, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID + "/client-fields"

	created := serveAuthorized(handler, http.MethodPost, base, `{"label":"Source","type":"text"}`, token, nil)
	if created.Code != http.StatusCreated || created.Header().Get("Location") == "" {
		t.Fatalf("define = %d headers %v %s", created.Code, created.Header(), created.Body.String())
	}
	var field struct {
		ID         string  `json:"id"`
		Label      string  `json:"label"`
		Type       string  `json:"type"`
		ArchivedAt *string `json:"archivedAt"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &field); err != nil {
		t.Fatal(err)
	}
	if field.Label != "Source" || field.Type != "text" || field.ArchivedAt != nil || field.ID == "" {
		t.Fatalf("define body = %+v", field)
	}
	if strings.Contains(created.Body.String(), `"slot"`) {
		t.Fatalf("slot leaks into the response: %s", created.Body.String())
	}
	if got := clients.ParseFieldIDOrZero(field.ID); got == 0 {
		t.Fatalf("response ID %q is not a client_field short ID", field.ID)
	}

	list := serveAuthorized(handler, http.MethodGet, base, "", token, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), field.ID) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}

	archived := serveAuthorized(handler, http.MethodPost, base+"/"+field.ID+"/archive", "", token, nil)
	if archived.Code != http.StatusOK || !strings.Contains(archived.Body.String(), `"archivedAt":"`) {
		t.Fatalf("archive = %d %s", archived.Code, archived.Body.String())
	}
	forms := serveAuthorized(handler, http.MethodGet, base, "", token, nil)
	if forms.Code != http.StatusOK || strings.Contains(forms.Body.String(), field.ID) {
		t.Fatalf("forms list = %d %s, want archived field absent", forms.Code, forms.Body.String())
	}
	management := serveAuthorized(handler, http.MethodGet, base+"?includeArchived=true", "", token, nil)
	if management.Code != http.StatusOK || !strings.Contains(management.Body.String(), field.ID) {
		t.Fatalf("management list = %d %s, want archived field present", management.Code, management.Body.String())
	}

	restored := serveAuthorized(handler, http.MethodPost, base+"/"+field.ID+"/restore", "", token, nil)
	if restored.Code != http.StatusOK || strings.Contains(restored.Body.String(), `"archivedAt":"`) {
		t.Fatalf("restore = %d %s", restored.Code, restored.Body.String())
	}

	number := serveAuthorized(handler, http.MethodPost, base, `{"label":"Age","type":"number"}`, token, nil)
	if number.Code != http.StatusCreated || !strings.Contains(number.Body.String(), `"type":"number"`) {
		t.Fatalf("define number = %d %s", number.Code, number.Body.String())
	}
	unsupported := serveAuthorized(handler, http.MethodPost, base, `{"label":"Tier","type":"multi_choice"}`, token, nil)
	assertProblem(t, unsupported, http.StatusBadRequest, "invalid-request")
	unknown := serveAuthorized(handler, http.MethodPost, base+"/"+clients.FieldID(999999).String()+"/archive", "", token, nil)
	assertProblem(t, unknown, http.StatusNotFound, "not-found")
	integer := serveAuthorized(handler, http.MethodPost, base+"/1/archive", "", token, nil)
	assertProblem(t, integer, http.StatusNotFound, "not-found")
}

func TestClientFieldWriteOnlyConcealsMissingTarget(t *testing.T) {
	handler, db, workspaceID, ownerToken := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID + "/client-fields"
	created := serveAuthorized(handler, http.MethodPost, base, `{"label":"Hidden","type":"text"}`, ownerToken, nil)
	var field struct {
		ID string `json:"id"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &field) != nil {
		t.Fatalf("create field = %d %s", created.Code, created.Body.String())
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var workspace identity.WorkspaceID
	if err := db.QueryRow("SELECT user_id, workspace_id FROM workspace_members LIMIT 1").Scan(&user, &workspace); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(context.Background(), user, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(context.Background(), actor, "field archive only", []identity.Permission{"client_fields:archive"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{field.ID, clients.FieldID(999999).String()} {
		response := serveAuthorized(handler, http.MethodPost, base+"/"+id+"/archive", "", token.Secret, nil)
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("ETag") != "" || response.Header().Get("Location") != "" {
			t.Fatalf("archive = %d headers %v body %q", response.Code, response.Header(), response.Body.String())
		}
	}
	deleteToken, err := auth.CreateAPIToken(context.Background(), actor, "field delete only", []identity.Permission{"client_fields:delete"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{field.ID, clients.FieldID(999999).String()} {
		assertProblem(t, serveAuthorized(handler, http.MethodDelete, base+"/"+id, "", deleteToken.Secret, nil), http.StatusForbidden, "forbidden")
	}
}

func TestClientFieldWritesRefuseMembers(t *testing.T) {
	handler, db, workspaceID, _ := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var ownerID identity.UserID
	var parsed identity.WorkspaceID
	if err := db.QueryRow("SELECT user_id FROM workspace_members LIMIT 1").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM workspaces LIMIT 1").Scan(&parsed); err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, ownerID, parsed, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var memberID identity.UserID
	if err := db.QueryRow("INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id",
		"rest-member@example.com", "2026-11-13T00:00:00Z").Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	roleID := identity.WorkspaceRoleID("client-reader")
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, ?, '[]', ?)`,
		parsed, roleID, "Client reader", `[{"Permission":"clients:read"}]`); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, owner, memberID, identity.Member, identity.AuditContext{}, roleID); err != nil {
		t.Fatal(err)
	}
	member, err := auth.Authorize(ctx, memberID, parsed, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	writeToken, err := auth.CreateAPIToken(ctx, member, "member-read", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response := serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/client-fields",
		`{"label":"Blocked","type":"text"}`, writeToken.Secret, nil)
	assertProblem(t, response, http.StatusForbidden, "insufficient-scope")

	// An admin mints a token with field creation scope, then is demoted. The
	// scope gate checks the token against the current role, so the stale scope
	// no longer counts. Service-level refusal is covered in the clients package.
	var adminID identity.UserID
	if err := db.QueryRow("INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id",
		"rest-admin@example.com", "2026-11-13T00:00:00Z").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, owner, adminID, identity.Admin, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, adminID, parsed, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	demotedToken, err := auth.CreateAPIToken(ctx, admin, "admin-field-create", []identity.Permission{"client_fields:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var adminMemberID identity.MemberID
	if err := db.QueryRow("SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?",
		parsed, adminID).Scan(&adminMemberID); err != nil {
		t.Fatal(err)
	}
	if err := auth.ChangeMemberRole(ctx, owner, adminMemberID, identity.Member, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	response = serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/client-fields",
		`{"label":"Blocked","type":"text"}`, demotedToken.Secret, nil)
	assertProblem(t, response, http.StatusForbidden, "insufficient-scope")
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM client_fields WHERE workspace_id = ?", parsed).Scan(&count); err != nil || count != 0 {
		t.Fatalf("fields after denied creates = %d, %v", count, err)
	}
}

package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

// Malformed, unknown, foreign, and integer client IDs must return the same
// not-found response as a missing client.
func TestClientPathIsShortIDOnlyAndUniform(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	created := serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/clients",
		`{"displayName":"Ada"}`, token, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var client map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &client); err != nil {
		t.Fatal(err)
	}
	shortID := client["id"].(string)
	var integerKey int64
	if err := db.QueryRow("SELECT id FROM clients").Scan(&integerKey); err != nil {
		t.Fatal(err)
	}

	probes := map[string]string{
		"malformed":          "1",
		"integer key":        strconv.FormatInt(integerKey, 10),
		"hex legacy form":    "00000000000000000000000000000000",
		"workspace short ID": workspaceID,
		"unknown short ID":   clients.ClientID(999999).String(),
	}
	var reference map[string]any
	for name, probe := range probes {
		response := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/clients/"+probe, "", token, nil)
		assertProblem(t, response, http.StatusNotFound, "not-found")
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		delete(body, "instance")
		delete(body, "requestId")
		if reference == nil {
			reference = body
			continue
		}
		if !reflect.DeepEqual(reference, body) {
			t.Fatalf("%s response = %v, want the same body as %v", name, body, reference)
		}
	}
	response := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/clients/"+shortID, "", token, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("get by short ID = %d %s", response.Code, response.Body.String())
	}
}

func TestClientCreateAndUpdateUseShortIDsAndValidation(t *testing.T) {
	handler, _, workspaceID, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID + "/clients"

	created := serveAuthorized(handler, http.MethodPost, base, `{"displayName":"Ada","email":"ada@example.com"}`, token, nil)
	if created.Code != http.StatusCreated || created.Header().Get("Location") == "" || created.Header().Get("ETag") != `"v1"` {
		t.Fatalf("create = %d headers %v %s", created.Code, created.Header(), created.Body.String())
	}
	var client struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &client); err != nil {
		t.Fatal(err)
	}
	if _, err := clients.ParseClientID(client.ID); err != nil || client.DisplayName != "Ada" {
		t.Fatalf("created client = %+v, %v", client, err)
	}

	assertProblem(t, serveAuthorized(handler, http.MethodPost, base, `{"displayName":"  "}`, token, nil), http.StatusBadRequest, "invalid-request")
	assertProblem(t, serveAuthorized(handler, http.MethodPost, base, `{"displayName":"Ada","email":"Ada <ada@example.com>"}`, token, nil), http.StatusBadRequest, "invalid-request")
	assertProblem(t, serveAuthorized(handler, http.MethodPost, base, `{"displayName":"Ada","id":7}`, token, nil), http.StatusBadRequest, "invalid-request")

	clientPath := base + "/" + client.ID
	assertProblem(t, serveAuthorized(handler, http.MethodPatch, clientPath, `{"phone":"1"}`, token, nil), http.StatusPreconditionRequired, "precondition-required")
	assertProblem(t, serveAuthorized(handler, http.MethodPatch, clientPath, `{"phone":"1"}`, token, map[string]string{"If-Match": `"v9"`}), http.StatusPreconditionFailed, "precondition-failed")
	updated := serveAuthorized(handler, http.MethodPatch, clientPath, `{"phone":"+1 555 0100"}`, token, map[string]string{"If-Match": `"v1"`})
	if updated.Code != http.StatusOK || updated.Header().Get("ETag") != `"v2"` {
		t.Fatalf("update = %d %s", updated.Code, updated.Body.String())
	}
	list := serveAuthorized(handler, http.MethodGet, base, "", token, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	var page struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil || len(page.Clients) != 1 || page.Clients[0]["id"] != client.ID || page.Clients[0]["phone"] != "+1 555 0100" {
		t.Fatalf("list page = %+v, %v", page, err)
	}
	if got := serveAuthorized(handler, http.MethodGet, base+"?limit=0", "", token, nil); got.Code != http.StatusBadRequest {
		t.Fatalf("zero limit = %d", got.Code)
	}
}

func TestClientCreateWithWriteOnlyScopeReturnsNoContent(t *testing.T) {
	handler, db, workspaceID, _ := testHandler(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	var workspaceKey identity.WorkspaceID
	if err := db.QueryRow("SELECT user_id, workspace_id FROM workspace_members LIMIT 1").Scan(&userID, &workspaceKey); err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(context.Background(), userID, workspaceKey, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(context.Background(), principal, "create-only", []identity.Permission{"clients:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response := serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/clients", `{"displayName":"Write only"}`, token.Secret, nil)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Location") != "" || response.Header().Get("ETag") != "" {
		t.Fatalf("create = %d headers %v body %q", response.Code, response.Header(), response.Body.String())
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM clients WHERE display_name = ?", "Write only").Scan(&count); err != nil || count != 1 {
		t.Fatalf("committed clients = %d, %v", count, err)
	}
	var clientID clients.ClientID
	if err := db.QueryRow("SELECT id FROM clients WHERE display_name = ?", "Write only").Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	updateToken, err := auth.CreateAPIToken(context.Background(), principal, "update-only", []identity.Permission{"clients:update"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = serveAuthorized(handler, http.MethodPatch, "/api/v1/workspaces/"+workspaceID+"/clients/"+clientID.String(), `{"phone":"123"}`, updateToken.Secret, map[string]string{"If-Match": `"v1"`})
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Location") != "" || response.Header().Get("ETag") != "" {
		t.Fatalf("update = %d headers %v body %q", response.Code, response.Header(), response.Body.String())
	}
	var phone string
	if err := db.QueryRow("SELECT phone FROM clients WHERE id = ?", clientID).Scan(&phone); err != nil || phone != "123" {
		t.Fatalf("committed phone = %q, %v", phone, err)
	}
	for _, id := range []clients.ClientID{clientID, 999999} {
		response := serveAuthorized(handler, http.MethodPatch, "/api/v1/workspaces/"+workspaceID+"/clients/"+id.String(), `{"phone":"456"}`, updateToken.Secret, map[string]string{"If-Match": `"v1"`})
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Location") != "" || response.Header().Get("ETag") != "" {
			t.Fatalf("hidden or missing update = %d headers %v body %q", response.Code, response.Header(), response.Body.String())
		}
	}
}

func TestClientConditionalWriteConcealsUnauthorizedTarget(t *testing.T) {
	handler, db, workspaceID, ownerToken := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID + "/clients"
	created := serveAuthorized(handler, http.MethodPost, base, `{"displayName":"Other"}`, ownerToken, nil)
	var client struct {
		ID string `json:"id"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &client) != nil {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var owner, member identity.UserID
	var workspace identity.WorkspaceID
	if err := db.QueryRow("SELECT user_id, workspace_id FROM workspace_members LIMIT 1").Scan(&owner, &workspace); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(context.Background(), owner, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('conditional-rest@example.com', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&member); err != nil {
		t.Fatal(err)
	}
	roleID := identity.WorkspaceRoleID("conditional-rest")
	grants := `[{"Permission":"workspace:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"clients:update","Conditions":["created_by_current_member"]}]`
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, ?, 1, ?, '[]', ?)`, workspace, roleID, "Conditional REST", grants); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(context.Background(), actor, member, identity.Member, identity.AuditContext{}, roleID); err != nil {
		t.Fatal(err)
	}
	memberActor, err := auth.Authorize(context.Background(), member, workspace, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(context.Background(), memberActor, "conditional", []identity.Permission{"clients:read", "clients:update"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{client.ID, clients.ClientID(999999).String()} {
		response := serveAuthorized(handler, http.MethodPatch, base+"/"+id, `{"phone":"456"}`, token.Secret, map[string]string{"If-Match": `"v1"`})
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("ETag") != "" {
			t.Fatalf("inaccessible update = %d headers %v body %q", response.Code, response.Header(), response.Body.String())
		}
	}
}

func TestClientWritesNeedWriteScope(t *testing.T) {
	handler, db, workspaceID, _ := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	if err := db.QueryRow("SELECT user_id FROM workspace_members LIMIT 1").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var parsed identity.WorkspaceID
	if err := db.QueryRow("SELECT id FROM workspaces LIMIT 1").Scan(&parsed); err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, userID, parsed, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	readOnly, err := auth.CreateAPIToken(ctx, principal, "read-only", []identity.Permission{identity.ResourcesRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response := serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/clients",
		`{"displayName":"Blocked"}`, readOnly.Secret, nil)
	assertProblem(t, response, http.StatusForbidden, "insufficient-scope")
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM clients WHERE workspace_id = ?", parsed).Scan(&count); err != nil || count != 0 {
		t.Fatalf("clients after denied create = %d, %v", count, err)
	}
}

// Sort and filter are query parameters on the list. Descending sorts take a
// Repeated filters combine with AND.
func TestClientListSortAndFilterParameters(t *testing.T) {
	handler, _, workspaceID, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspaceID + "/clients"
	for _, body := range []string{
		`{"displayName":"Ada","email":"ada@example.com"}`,
		`{"displayName":"Bea"}`,
		`{"displayName":"Cy","email":"cy@example.com"}`,
	} {
		if response := serveAuthorized(handler, http.MethodPost, base, body, token, nil); response.Code != http.StatusCreated {
			t.Fatalf("create %s = %d %s", body, response.Code, response.Body.String())
		}
	}
	names := func(t *testing.T, query string) (string, []string) {
		t.Helper()
		response := serveAuthorized(handler, http.MethodGet, base+query, "", token, nil)
		if response.Code != http.StatusOK {
			return response.Body.String(), nil
		}
		var page struct {
			Clients []struct {
				DisplayName string `json:"displayName"`
			} `json:"clients"`
			Total int `json:"total"`
			Page  int `json:"page"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, client := range page.Clients {
			got = append(got, client.DisplayName)
		}
		if page.Total < len(got) || page.Page < 1 {
			t.Fatalf("page %q = total %d, page %d; want a total and a page number", query, page.Total, page.Page)
		}
		return "", got
	}
	for query, want := range map[string][]string{
		"":             {"Cy", "Bea", "Ada"},
		"?sort=email":  {"Ada", "Cy", "Bea"},
		"?sort=-email": {"Cy", "Ada", "Bea"},
		"?sort=displayName&filter=displayName:contains:A":              {"Ada", "Bea"},
		"?filter=displayName:contains:a&filter=email:contains:example": {"Ada"},
		"?filter=email:equals:CY@EXAMPLE.COM":                          {"Cy"},
		"?filter=email:is_empty:":                                      {"Bea"},
	} {
		if _, got := names(t, query); !reflect.DeepEqual(got, want) {
			t.Fatalf("list %q = %v, want %v", query, got, want)
		}
	}
	wideFilters := url.Values{}
	for range 21 {
		wideFilters.Add("filter", "displayName:contains:A")
	}
	if response := serveAuthorized(handler, http.MethodGet, base+"?"+wideFilters.Encode(), "", token, nil); response.Code != http.StatusOK {
		t.Fatalf("REST v1 rejected more than 20 repeated filters: %d %s", response.Code, response.Body.String())
	}
	longFilter := "?filter=displayName:contains:" + strings.Repeat("x", 1025)
	if response := serveAuthorized(handler, http.MethodGet, base+longFilter, "", token, nil); response.Code != http.StatusOK {
		t.Fatalf("REST v1 rejected a filter longer than the browser limit: %d %s", response.Code, response.Body.String())
	}

	_, first := names(t, "?limit=1&sort=email")
	if !reflect.DeepEqual(first, []string{"Ada"}) {
		t.Fatalf("first sorted page = %v", first)
	}
	if _, second := names(t, "?limit=1&sort=email&page=2"); !reflect.DeepEqual(second, []string{"Cy"}) {
		t.Fatalf("second sorted page = %v", second)
	}
	if response := serveAuthorized(handler, http.MethodGet, base+"?sort=email&page=0", "", token, nil); response.Code != http.StatusBadRequest {
		t.Fatalf("page 0 = %d %s", response.Code, response.Body.String())
	}

	for _, query := range []string{
		"?sort=nope", "?sort=-", "?sort=", "?filter=displayName", "?filter=displayName:before:x",
		"?filter=displayName:contains:", "?q=ada", "?limit=1&limit=2",
	} {
		assertProblem(t, serveAuthorized(handler, http.MethodGet, base+query, "", token, nil), http.StatusBadRequest, "invalid-request")
	}
}

func TestWebhookRESTCreationCannotSwitchTriggerCredential(t *testing.T) {
	handler, db, workspaceID, broadSecret := testHandler(t)
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.AuthenticateAPIToken(ctx, broadSecret, "webhooks:create", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := auth.CreateAPIToken(ctx, owner, "create only", []identity.Permission{"webhooks:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := auth.CreateAPIToken(ctx, owner, "create and read", []identity.Permission{"webhooks:create", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + workspaceID + "/webhooks"
	body := func(tokenID identity.APITokenID) string {
		return `{"name":"clients","url":"https://hooks.example.test","events":["client.created"],"tokenId":"` + tokenID.String() + `"}`
	}
	for _, tokenID := range []identity.APITokenID{identity.APITokenID(owner.TokenKey), narrow.ID} {
		response := serveAuthorized(handler, http.MethodPost, base, body(tokenID), narrow.Secret, nil)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), `"secret"`) {
			t.Fatalf("narrow token create status = %d", response.Code)
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM webhooks`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("denied webhook count = %d, %v", count, err)
	}
	response := serveAuthorized(handler, http.MethodPost, base, body(allowed.ID), allowed.Secret, nil)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"secret"`) {
		t.Fatalf("matching token create status = %d", response.Code)
	}
}

package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWorkspaceRoleRESTJourney(t *testing.T) {
	handler, _, workspace, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspace
	call := func(method, path, body string, want int) []byte {
		t.Helper()
		response := serveAuthorized(handler, method, base+path, body, token, nil)
		if response.Code != want {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.Code, want, response.Body.String())
		}
		return response.Body.Bytes()
	}
	call(http.MethodGet, "/roles/catalog", "", http.StatusOK)
	change := `{"kind":"create","draft":{"name":"REST role","parentIds":[],"grants":[]}}`
	var impact struct {
		PreviewToken string `json:"previewToken"`
	}
	if err := json.Unmarshal(call(http.MethodPost, "/role-changes/preview?page=1&limit=10", change, http.StatusOK), &impact); err != nil || impact.PreviewToken == "" {
		t.Fatalf("preview token missing: %v", err)
	}
	apply, _ := json.Marshal(map[string]any{"change": json.RawMessage(change), "previewToken": impact.PreviewToken})
	call(http.MethodPost, "/role-changes/apply", string(apply), http.StatusNoContent)
	call(http.MethodPost, "/role-changes/apply", string(apply), http.StatusConflict)
	secondChange := `{"kind":"create","draft":{"name":"Second role","parentIds":[],"grants":[]}}`
	if err := json.Unmarshal(call(http.MethodPost, "/role-changes/preview", secondChange, http.StatusOK), &impact); err != nil {
		t.Fatal(err)
	}
	secondApply, _ := json.Marshal(map[string]any{"change": json.RawMessage(secondChange), "previewToken": impact.PreviewToken})
	call(http.MethodPost, "/role-changes/apply", string(secondApply), http.StatusNoContent)
	var list struct {
		Roles []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Version int64  `json:"version"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(call(http.MethodGet, "/roles", "", http.StatusOK), &list); err != nil {
		t.Fatal(err)
	}
	var roleID, secondID string
	for _, role := range list.Roles {
		if role.Name == "REST role" && role.Version > 0 {
			roleID = role.ID
		}
		if role.Name == "Second role" && role.Version > 0 {
			secondID = role.ID
		}
	}
	if roleID == "" || secondID == "" {
		t.Fatal("created roles missing")
	}
	call(http.MethodGet, "/roles/"+roleID, "", http.StatusOK)
	var members struct {
		Members []struct {
			ID string `json:"id"`
		} `json:"members"`
	}
	if err := json.Unmarshal(call(http.MethodGet, "/members", "", http.StatusOK), &members); err != nil || len(members.Members) == 0 {
		t.Fatalf("members missing: %v", err)
	}
	memberPath := "/members/" + members.Members[0].ID + "/roles"
	assignment, _ := json.Marshal(map[string]any{"roleIds": []string{roleID, secondID}})
	call(http.MethodPut, memberPath, string(assignment), http.StatusNoContent)
	var assigned struct {
		RoleIDs []string `json:"roleIds"`
	}
	if err := json.Unmarshal(call(http.MethodGet, memberPath, "", http.StatusOK), &assigned); err != nil || len(assigned.RoleIDs) != 2 {
		t.Fatalf("assigned roles = %v, %v", assigned.RoleIDs, err)
	}
	found := map[string]bool{}
	for _, id := range assigned.RoleIDs {
		found[id] = true
	}
	if !found[roleID] || !found[secondID] {
		t.Fatalf("assigned roles = %v", assigned.RoleIDs)
	}
	call(http.MethodPut, memberPath, `{"roleIds":[]}`, http.StatusNoContent)
}

func TestWorkspaceRoleRESTRejectsInvalidRequests(t *testing.T) {
	handler, _, workspace, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspace
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/role-changes/preview?page=0", `{}`},
		{http.MethodPost, "/role-changes/preview?limit=0", `{}`},
		{http.MethodPost, "/role-changes/preview", `{"kind":"unknown"}`},
		{http.MethodPost, "/role-changes/apply", `{"change":{"kind":"delete"}}`},
		{http.MethodPut, "/members/invalid/roles", `{}`},
	} {
		response := serveAuthorized(handler, tc.method, base+tc.path, tc.body, token, nil)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s %s: got %d: %s", tc.method, tc.path, response.Code, response.Body.String())
		}
	}
	response := serve(handler, http.MethodGet, base+"/roles", "", "")
	if response.Code != http.StatusUnauthorized {
		t.Errorf("anonymous role list: got %d", response.Code)
	}
}

func TestRoleAssignmentWithoutMemberReadDoesNotDiscloseTargets(t *testing.T) {
	handler, db, workspace, ownerToken := testHandler(t)
	base := "/api/v1/workspaces/" + workspace
	var members struct {
		Members []struct {
			ID string `json:"id"`
		} `json:"members"`
	}
	response := serveAuthorized(handler, http.MethodGet, base+"/members", "", ownerToken, nil)
	if err := json.Unmarshal(response.Body.Bytes(), &members); response.Code != http.StatusOK || err != nil || len(members.Members) == 0 {
		t.Fatalf("member list: %d, %v", response.Code, err)
	}
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	var workspaceID identity.WorkspaceID
	if err := db.QueryRow("SELECT user_id, workspace_id FROM workspace_members LIMIT 1").Scan(&userID, &workspaceID); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, userID, workspaceID, identity.RolesAssign)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "assign-only", []identity.Permission{identity.RolesAssign}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, memberID := range []string{members.Members[0].ID, "not-a-member"} {
		path := base + "/members/" + memberID + "/roles"
		response := serveAuthorized(handler, http.MethodPut, path, `{"roleIds":[]}`, token.Secret, nil)
		if response.Code != http.StatusNoContent {
			t.Errorf("assignment response = %d: %s", response.Code, response.Body.String())
		}
	}
	response = serveAuthorized(handler, http.MethodGet, base+"/members/"+members.Members[0].ID+"/roles", "", token.Secret, nil)
	if response.Code != http.StatusForbidden {
		t.Errorf("assignment read without member access = %d", response.Code)
	}
}

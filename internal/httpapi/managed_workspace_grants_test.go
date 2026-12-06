package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appctl"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestManagedGrantRESTConsent(t *testing.T) {
	handler, db, root, managerToken := testHandler(t)
	ctx := context.Background()
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var rootID identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&user, &rootID); err != nil {
		t.Fatal(err)
	}
	var child identity.WorkspaceID
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, child, user, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, rootID, now); err != nil {
		t.Fatal(err)
	}
	owner, err := service.Authorize(ctx, user, child, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	ownerToken, err := service.CreateAPIToken(ctx, owner, "child", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	readOnlyToken, err := service.CreateAPIToken(ctx, owner, "read only", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	managerPath := "/api/v1/workspaces/" + root + "/managed-workspaces/" + child.String() + "/grants"
	ownerPath := "/api/v1/workspaces/" + child.String() + "/management/grants"
	call := func(method, path, body, token string, expected int) []byte {
		t.Helper()
		response := serveAuthorized(handler, method, path, body, token, nil)
		if response.Code != expected {
			t.Fatalf("%s %s: %d: %s", method, path, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}
	call(http.MethodPut, managerPath, `{"revision":0,"grants":{"limits":{"exercise":true}}}`, managerToken, http.StatusBadRequest)
	body := `{"revision":0,"grants":{"limits":{"exercise":true,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}}`
	if result := string(call(http.MethodPut, managerPath, body, managerToken, http.StatusOK)); !strings.Contains(result, `"approval_requested"`) {
		t.Fatalf("request result: %s", result)
	}
	call(http.MethodPut, managerPath, body, managerToken, http.StatusConflict)
	var view struct {
		Revision int64                     `json:"revision"`
		Direct   identity.ManagementGrants `json:"direct"`
		Pending  *struct {
			ID     string                    `json:"id"`
			Grants identity.ManagementGrants `json:"grants"`
		} `json:"pending"`
	}
	if err := json.Unmarshal(call(http.MethodGet, ownerPath, "", ownerToken.Secret, http.StatusOK), &view); err != nil {
		t.Fatal(err)
	}
	if view.Pending == nil || !view.Pending.Grants.Limits.Exercise || view.Direct.Limits.Exercise {
		t.Fatalf("pending consent: %+v", view)
	}
	call(http.MethodPost, ownerPath+"/"+view.Pending.ID, `{"approve":true}`, managerToken, http.StatusNotFound)
	call(http.MethodPost, ownerPath+"/"+view.Pending.ID, `{"approve":true}`, readOnlyToken.Secret, http.StatusForbidden)
	call(http.MethodPost, ownerPath+"/"+view.Pending.ID, `{"approve":true}`, ownerToken.Secret, http.StatusNoContent)
	call(http.MethodPost, ownerPath+"/"+view.Pending.ID, `{"approve":true}`, ownerToken.Secret, http.StatusConflict)
	if err := json.Unmarshal(call(http.MethodGet, ownerPath, "", ownerToken.Secret, http.StatusOK), &view); err != nil || !view.Direct.Limits.Exercise {
		t.Fatalf("approved grants: %+v %v", view, err)
	}
	limitsPath := "/api/v1/workspaces/" + root + "/managed-workspaces/" + child.String() + "/limits"
	call(http.MethodPut, limitsPath, `{"descendants":0}`, managerToken, http.StatusBadRequest)
	call(http.MethodPut, limitsPath, `{"descendants":0,"memberships":null,"clients":3,"retainedBytes":10}`, managerToken, http.StatusNoContent)
	call(http.MethodPut, limitsPath, `{"descendants":1,"memberships":2}`, managerToken, http.StatusNoContent)
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"clients":3`) || !strings.Contains(result, `"memberships":2`) || !strings.Contains(result, `"retainedBytes":10`) {
		t.Fatalf("legacy limit update did not preserve ceilings: %s", result)
	}
	call(http.MethodPut, limitsPath, `{"descendants":0,"memberships":null,"clients":null,"retainedBytes":10}`, managerToken, http.StatusNoContent)
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"descendants":0`) || !strings.Contains(result, `"memberships":null`) || !strings.Contains(result, `"retainedBytes":10`) {
		t.Fatalf("limits view: %s", result)
	}
	call(http.MethodGet, "/api/v1/workspaces/"+child.String()+"/management/limits", "", ownerToken.Secret, http.StatusOK)
	call(http.MethodGet, "/api/v1/workspaces/"+child.String()+"/clients", "", managerToken, http.StatusNotFound)
	server := httptest.NewServer(handler)
	defer server.Close()
	env := func(key string) string {
		switch key {
		case "APPCTL_BASE_URL":
			return server.URL
		case "APPCTL_TOKEN":
			return managerToken
		}
		return ""
	}
	var stdout, stderr bytes.Buffer
	if code := appctl.Run([]string{"management", "limits-set", "--workspace", root, "--target", child.String(), "--limits", `{"descendants":null,"memberships":2,"clients":null,"retainedBytes":10}`, "--confirm"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("CLI limits update: %d %s", code, stderr.String())
	}
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"memberships":2`) {
		t.Fatalf("CLI limits did not apply: %s", result)
	}
	stdout.Reset()
	stderr.Reset()
	zero := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}`
	args := []string{"management", "set", "--workspace", root, "--target", child.String(), "--revision", strconv.FormatInt(view.Revision, 10), "--grants", zero, "--confirm"}
	if code := appctl.Run(args, env, &stdout, &stderr); code != 0 {
		t.Fatalf("CLI revocation: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"updated"`) {
		t.Fatalf("CLI did not report the applied revocation: %s", stdout.String())
	}
	view = struct {
		Revision int64                     `json:"revision"`
		Direct   identity.ManagementGrants `json:"direct"`
		Pending  *struct {
			ID     string                    `json:"id"`
			Grants identity.ManagementGrants `json:"grants"`
		} `json:"pending"`
	}{}
	if err := json.Unmarshal(call(http.MethodGet, ownerPath, "", ownerToken.Secret, http.StatusOK), &view); err != nil || view.Direct.Limits.Exercise {
		t.Fatalf("CLI revocation did not apply: %+v %v", view, err)
	}
	call(http.MethodGet, limitsPath, "", managerToken, http.StatusForbidden)
	call(http.MethodPut, limitsPath, `{"descendants":null,"memberships":null,"clients":null,"retainedBytes":null}`, managerToken, http.StatusForbidden)
}

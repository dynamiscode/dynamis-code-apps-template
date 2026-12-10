package httpapi_test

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
	manager, err := service.Authorize(ctx, user, rootID, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	createOnlyToken, err := service.CreateAPIToken(ctx, manager, "limits writer", []identity.Permission{"invitations:create", identity.WorkspaceUpdate}, nil, identity.AuditContext{})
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
	limitRevision := func() int64 {
		t.Helper()
		var result struct {
			Revision *int64 `json:"revision"`
		}
		if err := json.Unmarshal(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK), &result); err != nil || result.Revision == nil {
			t.Fatalf("limits revision missing: %+v, %v", result, err)
		}
		return *result.Revision
	}
	if revision := limitRevision(); revision != 0 {
		t.Fatalf("initial limits revision = %d, want 0", revision)
	}
	revisionPath := limitsPath + "/revision"
	call(http.MethodGet, limitsPath, "", createOnlyToken.Secret, http.StatusForbidden)
	if result := string(call(http.MethodGet, revisionPath, "", createOnlyToken.Secret, http.StatusOK)); strings.TrimSpace(result) != `{"revision":0}` {
		t.Fatalf("write-only revision response = %s", result)
	}
	for _, revision := range []string{"", `"expectedRevision":null,`, `"expectedRevision":-1,`, `"expectedRevision":1.5,`, `"expectedRevision":"0",`, `"expectedRevision":9223372036854775808,`} {
		response := serveAuthorized(handler, http.MethodPut, limitsPath, `{`+revision+`"descendants":0,"memberships":null}`, managerToken, nil)
		assertProblem(t, response, http.StatusBadRequest, "invalid-request")
	}
	call(http.MethodPut, limitsPath, `{"expectedRevision":0,"descendants":0}`, managerToken, http.StatusBadRequest)
	call(http.MethodPut, limitsPath, `{"expectedRevision":0,"descendants":0,"memberships":null,"clients":3,"retainedBytes":10}`, createOnlyToken.Secret, http.StatusNoContent)
	firstRevision := limitRevision()
	call(http.MethodPut, limitsPath, `{"expectedRevision":`+strconv.FormatInt(firstRevision, 10)+`,"descendants":1,"memberships":2}`, managerToken, http.StatusNoContent)
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"clients":3`) || !strings.Contains(result, `"memberships":2`) || !strings.Contains(result, `"retainedBytes":10`) {
		t.Fatalf("legacy limit update did not preserve ceilings: %s", result)
	}
	secondRevision := limitRevision()
	call(http.MethodPut, limitsPath, `{"expectedRevision":`+strconv.FormatInt(secondRevision, 10)+`,"descendants":0,"memberships":null,"clients":3,"retainedBytes":10}`, managerToken, http.StatusNoContent)
	thirdRevision := limitRevision()
	if firstRevision == secondRevision || secondRevision == thirdRevision || firstRevision == thirdRevision {
		t.Fatalf("limits revisions did not advance across ABA: %d, %d, %d", firstRevision, secondRevision, thirdRevision)
	}
	stale := serveAuthorized(handler, http.MethodPut, limitsPath, `{"expectedRevision":`+strconv.FormatInt(firstRevision, 10)+`,"descendants":9,"memberships":null}`, managerToken, nil)
	assertProblem(t, stale, http.StatusConflict, "managed-limits-stale")
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"descendants":0`) || !strings.Contains(result, `"clients":3`) || !strings.Contains(result, `"retainedBytes":10`) {
		t.Fatalf("stale update changed limits: %s", result)
	}
	call(http.MethodPut, limitsPath, `{"expectedRevision":`+strconv.FormatInt(thirdRevision, 10)+`,"descendants":0,"memberships":null,"clients":null,"retainedBytes":10}`, managerToken, http.StatusNoContent)
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"descendants":0`) || !strings.Contains(result, `"memberships":null`) || !strings.Contains(result, `"retainedBytes":10`) {
		t.Fatalf("limits view: %s", result)
	}
	currentRevision := limitRevision()
	if result := strings.TrimSpace(string(call(http.MethodGet, revisionPath, "", createOnlyToken.Secret, http.StatusOK))); result != `{"revision":`+strconv.FormatInt(currentRevision, 10)+`}` {
		t.Fatalf("write-only revision response = %s", result)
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
	if code := appctl.Run([]string{"management", "limits-set", "--workspace", root, "--target", child.String(), "--expected-revision", strconv.FormatInt(currentRevision, 10), "--limits", `{"descendants":null,"memberships":2,"clients":null,"retainedBytes":10}`, "--confirm"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("CLI limits update: %d %s", code, stderr.String())
	}
	if result := string(call(http.MethodGet, limitsPath, "", managerToken, http.StatusOK)); !strings.Contains(result, `"memberships":2`) {
		t.Fatalf("CLI limits did not apply: %s", result)
	}
	var grandchild identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Grandchild", now).Scan(&grandchild); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, grandchild, child, now); err != nil {
		t.Fatal(err)
	}
	nonDirectPath := "/api/v1/workspaces/" + root + "/managed-workspaces/" + grandchild.String() + "/limits/revision"
	nonDirect := serveAuthorized(handler, http.MethodGet, nonDirectPath, "", createOnlyToken.Secret, nil)
	assertProblem(t, nonDirect, http.StatusForbidden, "forbidden")
	if strings.Contains(nonDirect.Body.String(), `"revision"`) {
		t.Fatalf("non-direct response exposed revision: %s", nonDirect.Body.String())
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
	forbidden := serveAuthorized(handler, http.MethodGet, limitsPath, "", managerToken, nil)
	assertProblem(t, forbidden, http.StatusForbidden, "forbidden")
	if strings.Contains(forbidden.Body.String(), `"revision"`) {
		t.Fatalf("forbidden limits response exposed revision: %s", forbidden.Body.String())
	}
	forbidden = serveAuthorized(handler, http.MethodGet, revisionPath, "", createOnlyToken.Secret, nil)
	assertProblem(t, forbidden, http.StatusForbidden, "forbidden")
	if strings.Contains(forbidden.Body.String(), `"revision"`) {
		t.Fatalf("forbidden revision response exposed revision: %s", forbidden.Body.String())
	}
	forbidden = serveAuthorized(handler, http.MethodPut, limitsPath, `{"expectedRevision":0,"descendants":null,"memberships":null,"clients":null,"retainedBytes":null}`, managerToken, nil)
	assertProblem(t, forbidden, http.StatusForbidden, "forbidden")
}

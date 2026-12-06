package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appctl"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedGrantExistingTokenRevocationAndPrivacy(t *testing.T) {
	handler, db, root, token := testHandler(t)
	var rootID identity.WorkspaceID
	if err := db.QueryRow(`SELECT workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var middle, leaf identity.WorkspaceID
	for _, dest := range []*identity.WorkspaceID{&middle, &leaf} {
		if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('private workspace', ?) RETURNING id`, now).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	both := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}`
	for _, edge := range []struct{ child, parent identity.WorkspaceID }{{middle, rootID}, {leaf, middle}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, now, both); err != nil {
			t.Fatal(err)
		}
	}
	middlePath := "/api/v1/workspaces/" + root + "/managed-workspaces/" + middle.String() + "/grants"
	leafPath := "/api/v1/workspaces/" + root + "/managed-workspaces/" + leaf.String() + "/grants"
	get := func(path string, want int) {
		t.Helper()
		response := serveAuthorized(handler, http.MethodGet, path, "", token, nil)
		if response.Code != want {
			t.Fatalf("GET %s: %d %s", path, response.Code, response.Body.String())
		}
	}
	get(leafPath, http.StatusOK)
	get("/api/v1/workspaces/"+leaf.String()+"/clients", http.StatusNotFound)
	server := httptest.NewServer(handler)
	defer server.Close()
	env := func(key string) string {
		if key == "APPCTL_BASE_URL" {
			return server.URL
		}
		if key == "APPCTL_TOKEN" {
			return token
		}
		return ""
	}
	show := []string{"management", "show", "--workspace", root, "--target", leaf.String()}
	var out, errout bytes.Buffer
	if code := appctl.Run(show, env, &out, &errout); code != 0 {
		t.Fatalf("CLI initial show: %d %s", code, errout.String())
	}
	narrow := `{"revision":0,"grants":{"limits":{"exercise":true,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}}`
	if response := serveAuthorized(handler, http.MethodPut, leafPath, narrow, token, nil); response.Code != http.StatusForbidden {
		t.Fatalf("indirect grants were writable: %d %s", response.Code, response.Body.String())
	}
	setLeaf := []string{"management", "set", "--workspace", root, "--target", leaf.String(), "--revision", "0", "--grants", both, "--confirm"}
	out.Reset()
	errout.Reset()
	if code := appctl.Run(setLeaf, env, &out, &errout); code == 0 {
		t.Fatal("CLI changed an indirect relationship")
	}
	changed := serveAuthorized(handler, http.MethodPut, middlePath, narrow, token, nil)
	if changed.Code != http.StatusOK || !strings.Contains(changed.Body.String(), `"updated"`) {
		t.Fatalf("revoke: %d %s", changed.Code, changed.Body.String())
	}
	get(middlePath, http.StatusOK)
	get(leafPath, http.StatusForbidden)
	if response := serveAuthorized(handler, http.MethodPut, leafPath, narrow, token, nil); response.Code != http.StatusForbidden {
		t.Fatalf("revoked token changed descendant grants: %d %s", response.Code, response.Body.String())
	}
	get("/api/v1/workspaces/"+leaf.String()+"/clients", http.StatusNotFound)
	out.Reset()
	errout.Reset()
	if code := appctl.Run(show, env, &out, &errout); code == 0 {
		t.Fatalf("old token retained CLI descendant access: %s", out.String())
	}
}

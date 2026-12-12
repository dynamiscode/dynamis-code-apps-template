package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestManagementPresetRESTReview(t *testing.T) {
	handler, db, root, managerToken := testHandler(t)
	var filesInstalled bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '14a7899d-32f3-4281-b572-b8b1f4040613')`).Scan(&filesInstalled); err != nil {
		t.Fatal(err)
	}
	fileControl := ""
	if filesInstalled {
		fileControl = `,"retainedBytes":{"action":"set","value":1024}`
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var rootID, child identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&user, &rootID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, child, user, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, rootID, now); err != nil {
		t.Fatal(err)
	}
	owner, err := service.Authorize(context.Background(), user, child, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	ownerToken, err := service.CreateAPIToken(context.Background(), owner, "owner", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, token string, expected int) []byte {
		t.Helper()
		response := serveAuthorized(handler, method, path, body, token, nil)
		if response.Code != expected {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}
	base := "/api/v1/workspaces/" + root + "/management/presets"
	created := call(http.MethodPost, base, `{"name":"Small","controls":{"memberships":{"action":"set","value":3}`+fileControl+`}}`, managerToken, http.StatusCreated)
	var preset struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(created, &preset) != nil || preset.ID == "" {
		t.Fatalf("preset: %s", created)
	}
	if result := string(call(http.MethodGet, base, "", managerToken, http.StatusOK)); !strings.Contains(result, `"name":"Small"`) {
		t.Fatalf("list: %s", result)
	}
	controls := `{"preset_id":"` + preset.ID + `","grants":{"limits":{"exercise":true,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}},"memberships":{"action":"set","value":3}` + fileControl + `}`
	path := "/api/v1/workspaces/" + root + "/managed-workspaces/" + child.String() + "/preset/"
	preview := call(http.MethodPost, path+"preview", `{"controls":`+controls+`}`, managerToken, http.StatusOK)
	var review struct {
		Token            string `json:"reviewToken"`
		RequiresApproval bool   `json:"requiresApproval"`
	}
	if json.Unmarshal(preview, &review) != nil || review.Token == "" || !review.RequiresApproval {
		t.Fatalf("preview: %s", preview)
	}
	result := call(http.MethodPost, path+"apply", `{"controls":`+controls+`,"reviewToken":"`+review.Token+`"}`, managerToken, http.StatusOK)
	if !strings.Contains(string(result), `"approval_requested"`) {
		t.Fatalf("apply: %s", result)
	}
	ownerView := call(http.MethodGet, "/api/v1/workspaces/"+child.String()+"/management/grants", "", ownerToken.Secret, http.StatusOK)
	if !strings.Contains(string(ownerView), `"memberships":{"action":"set","value":3}`) || filesInstalled && !strings.Contains(string(ownerView), `"retainedBytes":{"action":"set","value":1024}`) {
		t.Fatalf("pending controls missing: %s", ownerView)
	}
	call(http.MethodPost, path+"apply", `{"controls":`+controls+`,"reviewToken":"`+review.Token+`"}`, managerToken, http.StatusConflict)
	if _, err := db.Exec(`UPDATE management_preset_proposals SET expires_at = '2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	expired := call(http.MethodGet, "/api/v1/workspaces/"+child.String()+"/management/grants", "", ownerToken.Secret, http.StatusOK)
	if !strings.Contains(string(expired), `"expired":true`) || !strings.Contains(string(expired), `"expiresAt":`) {
		t.Fatalf("expiry missing: %s", expired)
	}
}

func TestManagementPresetRESTUnavailableControl(t *testing.T) {
	handler, db, root, managerToken := testHandler(t)
	var rootID, child identity.WorkspaceID
	if err := db.QueryRow(`SELECT workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, rootID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '90700a5c-1541-42b5-b18d-7be054e90bb7'`); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + root + "/managed-workspaces/" + child.String() + "/preset/preview"
	body := `{"controls":{"grants":{"limits":{"exercise":false,"delegate":false},"features":{"exercise":true,"delegate":false},"connections":{"exercise":false,"delegate":false}},"features":{"catalog":"set"}}}`
	response := serveAuthorized(handler, http.MethodPost, path, body, managerToken, nil)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "catalog") {
		t.Fatalf("unavailable control = %d: %s", response.Code, response.Body.String())
	}
}

func TestManagementPresetRESTRejectsIncompleteSnapshots(t *testing.T) {
	handler, _, workspace, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspace
	endpoints := []struct{ path, prefix, suffix string }{
		{base + "/management/presets", `{"name":"Incomplete","controls":`, `}`},
		{base + "/managed-workspaces/" + workspace + "/preset/preview", `{"controls":`, `}`},
		{base + "/managed-workspaces/" + workspace + "/preset/apply", `{"controls":`, `,"reviewToken":"review"}`},
	}
	invalid := []string{
		`{"grants":{"limits":{"exercise":true,"delegate":false}}}`,
		`{"grants":{"limits":{"exercise":true},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}}`,
		`{"grants":{"limits":{"exercise":null,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}}`,
	}
	for _, name := range []string{"descendants", "memberships", "clients", "retainedBytes"} {
		invalid = append(invalid, `{"`+name+`":{"action":"set"}}`, `{"`+name+`":{"action":"set","value":null}}`)
	}
	for _, endpoint := range endpoints {
		for _, controls := range invalid {
			response := serveAuthorized(handler, http.MethodPost, endpoint.path, endpoint.prefix+controls+endpoint.suffix, token, nil)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("%s %s: %d %s", endpoint.path, controls, response.Code, response.Body.String())
			}
		}
	}
	for i, controls := range []string{`{"descendants":{"action":"set","value":0}}`, `{"memberships":{"action":"reset"}}`, `{"clients":null,"grants":null}`, `{"memberships":{"action":"reset","value":null}}`, `{"grants":{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}}`} {
		response := serveAuthorized(handler, http.MethodPost, endpoints[0].path, `{"name":"`+[]string{"Zero", "Reset", "Unchanged", "Null reset", "Complete"}[i]+`","controls":`+controls+`}`, token, nil)
		if response.Code != http.StatusCreated {
			t.Fatalf("valid snapshot %s: %d %s", controls, response.Code, response.Body.String())
		}
	}
}

func TestManagementPresetCLIAgainstService(t *testing.T) {
	if _, err := os.Stat("../../cmd/appctl"); os.IsNotExist(err) {
		t.Skip("appctl is not included in this profile")
	} else if err != nil {
		t.Fatal(err)
	}
	handler, db, workspace, token := testHandler(t)
	server := httptest.NewServer(handler)
	defer server.Close()
	binary := filepath.Join(t.TempDir(), "appctl")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/appctl")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build appctl: %v: %s", err, out)
	}
	run := func(args ...string) ([]byte, error) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Env = []string{"APPCTL_BASE_URL=" + server.URL, "APPCTL_TOKEN=" + token}
		return cmd.CombinedOutput()
	}
	out, err := run("management", "presets-save", "--workspace", workspace, "--snapshot", `{"name":"CLI zero","controls":{"memberships":{"action":"set","value":0}}}`, "--confirm")
	if err != nil {
		t.Fatalf("save preset: %v: %s", err, out)
	}
	out, err = run("management", "presets-list", "--workspace", workspace)
	if err != nil || !strings.Contains(string(out), `"name":"CLI zero"`) || !strings.Contains(string(out), `"value":0`) {
		t.Fatalf("list persisted preset: %v: %s", err, out)
	}
	out, err = run("management", "presets-save", "--workspace", workspace, "--snapshot", `{"name":"Incomplete","controls":{"grants":{"limits":{"exercise":true}}}}`, "--confirm")
	if err == nil {
		t.Fatalf("incomplete grants were accepted: %s", out)
	}
	var rootID, child identity.WorkspaceID
	if err := db.QueryRow(`SELECT workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "CLI child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, rootID, now); err != nil {
		t.Fatal(err)
	}
	controls := `{"grants":{"limits":{"exercise":true,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}},"memberships":{"action":"set","value":0}}`
	out, err = run("management", "preset-preview", "--workspace", workspace, "--target", child.String(), "--controls", controls)
	var review struct {
		Token string `json:"reviewToken"`
	}
	if err != nil || json.Unmarshal(out, &review) != nil || review.Token == "" {
		t.Fatalf("preview: %v: %s", err, out)
	}
	args := []string{"management", "preset-apply", "--workspace", workspace, "--target", child.String(), "--controls", controls, "--review-token", review.Token, "--confirm"}
	out, err = run(args...)
	if err != nil || !strings.Contains(string(out), `"approval_requested"`) {
		t.Fatalf("apply: %v: %s", err, out)
	}
	out, err = run(args...)
	if err == nil {
		t.Fatalf("review token was reused: %s", out)
	}
}

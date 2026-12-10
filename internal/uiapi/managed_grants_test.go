package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedGrantsLoadPreviewApplyAndStale(t *testing.T) {
	f := newPresetApplyFixture(t)
	path := fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/%d/grants", f.owner.WorkspaceID, f.target)
	request := func(method, suffix, body, secret, csrf string) (int, map[string]any) {
		response := f.request(method, path+suffix, body, secret, csrf)
		if response.Code == http.StatusOK {
			return response.Code, decodeJSON(t, response)
		}
		return response.Code, map[string]any{"raw": response.Body.String()}
	}

	// Signed-out load is unauthorized.
	if code, _ := request(http.MethodGet, "", "", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("signed-out load status = %d", code)
	}

	// Manager load exposes direct grants, revision and the manager flag.
	code, body := request(http.MethodGet, "", "", f.secret, "")
	if code != http.StatusOK {
		t.Fatalf("load status = %d: %v", code, body)
	}
	if body["targetName"] != "Managed WS" || body["manager"] != true || body["revision"] != float64(0) {
		t.Fatalf("load context: %v", body)
	}
	direct, _ := body["direct"].(map[string]any)
	limits, _ := direct["limits"].(map[string]any)
	if limits["exercise"] != true || limits["delegate"] != false {
		t.Fatalf("direct limits: %v", direct)
	}

	// Narrowing limits exercise off: preview without CSRF is denied.
	narrowed := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":true,"delegate":false},"connections":{"exercise":true,"delegate":false}}`
	if code, _ = request(http.MethodPost, "/preview", `{"revision":0,"grants":`+narrowed+`}`, f.secret, ""); code != http.StatusForbidden {
		t.Fatalf("preview without CSRF status = %d", code)
	}
	code, preview := request(http.MethodPost, "/preview", `{"revision":0,"grants":`+narrowed+`}`, f.secret, f.csrf)
	if code != http.StatusOK {
		t.Fatalf("preview status = %d: %v", code, preview)
	}
	token, _ := preview["reviewToken"].(string)
	if token == "" {
		t.Fatalf("preview token missing: %v", preview)
	}

	// Stale revision at apply is a conflict and changes nothing.
	code, _ = request(http.MethodPost, "/apply", `{"revision":9,"grants":`+narrowed+`,"reviewToken":"`+token+`"}`, f.secret, f.csrf)
	if code != http.StatusConflict {
		t.Fatalf("stale apply status = %d", code)
	}
	// Altered draft against the token is stale too.
	altered := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":false},"connections":{"exercise":true,"delegate":false}}`
	code, _ = request(http.MethodPost, "/apply", `{"revision":0,"grants":`+altered+`,"reviewToken":"`+token+`"}`, f.secret, f.csrf)
	if code != http.StatusConflict {
		t.Fatalf("altered apply status = %d", code)
	}

	// Reviewed apply persists immediately (no expansion) and bumps revision.
	code, applied := request(http.MethodPost, "/apply", `{"revision":0,"grants":`+narrowed+`,"reviewToken":"`+token+`"}`, f.secret, f.csrf)
	if code != http.StatusOK || applied["status"] != "updated" {
		t.Fatalf("apply status = %d: %v", code, applied)
	}
	var stored string
	var revision int64
	if err := f.db.QueryRow(`SELECT grants, grants_revision FROM managed_workspace_relationships WHERE workspace_id = ?`, f.target).Scan(&stored, &revision); err != nil {
		t.Fatal(err)
	}
	if revision != 1 || !strings.Contains(stored, `"limits":{"exercise":false,"delegate":false}`) {
		t.Fatalf("stored grants = %s revision %d", stored, revision)
	}

	// Replaying the consumed review or previewing at the old revision is stale.
	code, _ = request(http.MethodPost, "/preview", `{"revision":0,"grants":`+narrowed+`}`, f.secret, f.csrf)
	if code != http.StatusConflict {
		t.Fatalf("stale revision preview status = %d", code)
	}
}

func TestManagedGrantsDeniedForNonManager(t *testing.T) {
	f := newPresetApplyFixture(t)
	ctx := context.Background()
	viewerID := insertHomeViewer(t, f.db, f.owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := f.service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/%d/grants", f.owner.WorkspaceID, f.target)
	response := f.request(http.MethodGet, path, "", viewerSession.Secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-manager load status = %d: %s", response.Code, response.Body.String())
	}
	grants := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}`
	response = f.request(http.MethodPost, path+"/preview", `{"revision":0,"grants":`+grants+`}`, viewerSession.Secret, viewerSession.CSRFSecret)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-manager preview status = %d: %s", response.Code, response.Body.String())
	}
}

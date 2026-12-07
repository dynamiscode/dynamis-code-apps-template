package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedConnectionExistingTokenLosesAuthorityAfterRoleDemotion(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, true)
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var target identity.WorkspaceID
	if err := f.app.DB.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Private target", now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.DB.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, f.b.id, now, `{"connections":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + f.b.id.String() + "/managed-workspaces/" + target.String() + "/connection"
	rest := serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: path})
	var review struct {
		ReviewToken string `json:"reviewToken"`
	}
	if rest.Code != http.StatusOK || json.Unmarshal(rest.Body.Bytes(), &review) != nil || review.ReviewToken == "" {
		t.Fatalf("initial REST review failed: %d %s", rest.Code, rest.Body.String())
	}
	request := mcpCall("managed_connection_review_v1", map[string]any{"workspaceId": f.b.id.String(), "targetId": target.String()})
	if response := serveMatrixMCP(f.app.Handler, f.bAdmin, request, http.StatusOK); response.Code != http.StatusOK {
		t.Fatalf("initial MCP review failed: %d %s", response.Code, response.Body.String())
	}
	var managerID, ownerID identity.UserID
	var memberID identity.MemberID
	if err := f.app.DB.QueryRow(`SELECT u.id, m.id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = ? AND m.workspace_id = ?`, "b-admin@example.com", f.b.id).Scan(&managerID, &memberID); err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.QueryRow(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`, f.b.id, identity.Owner).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	owner, err := f.app.Identity.Authorize(ctx, ownerID, f.b.id, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.app.Identity.ChangeMemberRole(ctx, owner, memberID, identity.Member, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for name, response := range map[string]int{
		"REST review":   serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: path}).Code,
		"REST mutation": serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodPut, path: path, body: `{"reviewToken":"` + review.ReviewToken + `"}`}).Code,
		"MCP review":    serveMatrixMCP(f.app.Handler, f.bAdmin, request, http.StatusOK).Code,
		"MCP mutation":  serveMatrixMCP(f.app.Handler, f.bAdmin, mcpCall("managed_connection_apply_v1", map[string]any{"workspaceId": f.b.id.String(), "targetId": target.String(), "reviewToken": review.ReviewToken}), http.StatusOK).Code,
	} {
		if response != http.StatusForbidden && response != http.StatusUnauthorized {
			t.Errorf("%s retained authority: %d", name, response)
		}
	}
	denied := serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: path})
	if strings.Contains(denied.Body.String(), "Private target") {
		t.Fatal("demoted manager received target details")
	}
}

package root

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestManagedWorkspaceFeatureDataBoundaryAcrossSurfaces(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, true)
	ctx := context.Background()
	var managerID identity.UserID
	if err := f.app.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, "b-admin@example.com").Scan(&managerID); err != nil {
		t.Fatal(err)
	}
	manager, err := f.app.Identity.Authorize(ctx, managerID, f.b.id, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := f.app.Identity.CreateManagedWorkspaceInvitation(ctx, manager, "managed-owner@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := f.app.Identity.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := f.app.Identity.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
	if err != nil {
		t.Fatal(err)
	}
	ownerID, registered, err := f.app.Identity.RegisterManagedWorkspaceInvitee(ctx, proof.Secret, matrixPassword)
	if err != nil {
		t.Fatal(err)
	}
	session, err := f.app.Identity.CreateSession(ctx, ownerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	workspaceID, err := f.app.Identity.AcceptManagedWorkspaceInvitation(ctx, session.Secret, registered.Token, registered.Binding, identity.WorkspaceCreateInput{Name: "Managed target"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := f.app.Identity.Authorize(ctx, ownerID, workspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	clientService := clients.NewService(f.app.DB, config.SQLite, f.app.Identity, 64)
	if _, err := clientService.Create(ctx, owner, workspaceID, clients.Input{DisplayName: "Private managed customer"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	ws := matrixWorkspace{id: workspaceID}
	row := clientAuthorizationMatrix[0]
	ownerActor := matrixSignIn(t, f.app.Identity, ownerID, workspaceID)
	ownerResponse := serveMatrixREST(f.app.Handler, ownerActor, row.rest(ws))
	if ownerResponse.Code != http.StatusOK || !strings.Contains(ownerResponse.Body.String(), "Private managed customer") {
		t.Fatalf("managed owner REST = %d %s", ownerResponse.Code, ownerResponse.Body.String())
	}
	ownerUI := serveMatrixWeb(f.app.Handler, ownerActor, row.web(ws))
	if ownerUI.Code != http.StatusOK || !strings.Contains(ownerUI.Body.String(), "Private managed customer") {
		t.Fatalf("managed owner private UI = %d %s", ownerUI.Code, ownerUI.Body.String())
	}
	for name, response := range map[string]int{
		"REST":       serveMatrixREST(f.app.Handler, f.bAdmin, row.rest(ws)).Code,
		"private UI": serveMatrixWeb(f.app.Handler, f.bAdmin, row.web(ws)).Code,
		"MCP":        serveMatrixMCP(f.app.Handler, f.bAdmin, row.mcp(ws), http.StatusOK).Code,
	} {
		if response != http.StatusForbidden && response != http.StatusNotFound {
			t.Errorf("manager %s access = %d", name, response)
		}
	}
	cli := serveMatrixAppctl(f.app.Handler, f.bAdmin, row.appctl(ws))
	if cli.Code != 3 && cli.Code != 4 {
		t.Fatalf("manager appctl access = %d: %s", cli.Code, cli.Body.String())
	}
	if strings.Contains(cli.Body.String(), "Private managed customer") {
		t.Fatal("manager CLI received target feature data")
	}
}

func TestManagedConnectionMCPBootstrap(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, true)
	var target identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := f.app.DB.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Managed connection target", now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.DB.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, f.b.id, now, `{"connections":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + f.b.id.String() + "/managed-workspaces/" + target.String() + "/connection"
	rest := serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: path})
	if rest.Code != http.StatusOK || !strings.Contains(rest.Body.String(), "Managed connection target") {
		t.Fatalf("REST managed connection review = %d %s", rest.Code, rest.Body.String())
	}
	var review struct {
		ReviewToken string `json:"reviewToken"`
	}
	if err := json.Unmarshal(rest.Body.Bytes(), &review); err != nil || review.ReviewToken == "" {
		t.Fatalf("REST review token missing: %v", err)
	}
	cli := serveMatrixAppctl(f.app.Handler, f.bAdmin, []string{"connections", "review", "--workspace", f.b.id.String(), "--target", target.String()})
	if cli.Code != 0 || !strings.Contains(cli.Body.String(), "Managed connection target") {
		t.Fatalf("CLI managed connection review = %d %s", cli.Code, cli.Body.String())
	}
	request := mcpCall("managed_connection_review_v1", map[string]any{"workspaceId": f.b.id.String(), "targetId": target.String()})
	response := serveMatrixMCP(f.app.Handler, f.bAdmin, request, http.StatusOK)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Managed connection target") {
		t.Fatalf("MCP managed connection review = %d %s", response.Code, response.Body.String())
	}
	var managerID identity.UserID
	if err := f.app.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, "b-admin@example.com").Scan(&managerID); err != nil {
		t.Fatal(err)
	}
	manager, err := f.app.Identity.Authorize(context.Background(), managerID, f.b.id, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.Identity.UpdateManagedWorkspaceGrants(context.Background(), manager, target, 0, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	rest = serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: path})
	if rest.Code != http.StatusForbidden || strings.Contains(rest.Body.String(), "Managed connection target") {
		t.Fatalf("REST retained revoked authority: %d %s", rest.Code, rest.Body.String())
	}
	response = serveMatrixMCP(f.app.Handler, f.bAdmin, request, http.StatusOK)
	if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Managed connection target") {
		t.Fatalf("MCP retained revoked authority: %d %s", response.Code, response.Body.String())
	}
	rest = serveMatrixREST(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodPut, path: path, body: `{"reviewToken":"` + review.ReviewToken + `"}`})
	if rest.Code != http.StatusForbidden {
		t.Fatalf("REST accepted revoked review: %d %s", rest.Code, rest.Body.String())
	}
	mutation := mcpCall("managed_connection_apply_v1", map[string]any{"workspaceId": f.b.id.String(), "targetId": target.String(), "reviewToken": review.ReviewToken})
	response = serveMatrixMCP(f.app.Handler, f.bAdmin, mutation, http.StatusOK)
	if response.Code != http.StatusForbidden {
		t.Fatalf("MCP accepted revoked review: %d %s", response.Code, response.Body.String())
	}
}

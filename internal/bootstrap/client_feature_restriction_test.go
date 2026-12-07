package bootstrap

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestClientRestrictionOldTokensAcrossSurfaces(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	ctx := context.Background()
	audit := identity.AuditContext{}
	var userID identity.UserID
	if err := f.app.DB.QueryRowContext(ctx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, f.a.id).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	owner, err := f.app.Identity.Authorize(ctx, userID, f.a.id, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	managerID, err := f.app.Identity.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Manager"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := f.app.Identity.Authorize(ctx, userID, managerID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.DB.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, f.a.id, managerID, time.Now().UTC().Format(time.RFC3339Nano), `{"features":{"exercise":true}}`); err != nil {
		t.Fatal(err)
	}
	limited, err := f.app.Identity.CreateAPIToken(ctx, owner, "limited deletion", []identity.Permission{"clients:delete"}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	noDelete, err := f.app.Identity.CreateAPIToken(ctx, owner, "no delete scope", []identity.Permission{identity.ResourcesWrite}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	export, err := f.app.Identity.CreateAPIToken(ctx, owner, "recovery export", []identity.Permission{"exports:create", "clients:read", "client_fields:read"}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	exportOnly, err := f.app.Identity.CreateAPIToken(ctx, owner, "export without client scope", []identity.Permission{"exports:create"}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	f.app.Identity.SetWorkspaceMode(config.WorkspaceModeSingle)
	if err := f.app.Identity.SetManagedFeatureRestriction(ctx, manager, f.a.id, "clients", true, audit); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"get client", "create client"} {
		var row clientAuthorizationRow
		for _, candidate := range clientAuthorizationMatrix {
			if candidate.action == action {
				row = candidate
				break
			}
		}
		t.Run(action, func(t *testing.T) {
			if response := serveMatrixREST(f.app.Handler, f.actor, row.rest(f.a)); response.Code != http.StatusForbidden {
				t.Errorf("REST = %d %s", response.Code, response.Body.String())
			}
			if response := serveMatrixMCP(f.app.Handler, f.actor, row.mcp(f.a), row.restOK); response.Code != http.StatusForbidden {
				t.Errorf("MCP = %d %s", response.Code, response.Body.String())
			}
			if response := serveMatrixAppctl(f.app.Handler, f.actor, row.appctl(f.a)); response.Code != 3 {
				t.Errorf("appctl = %d %s", response.Code, response.Body.String())
			}
		})
	}
	path := restBase(f.a) + "/clients/" + f.a.client.String()
	for _, target := range []string{path, restBase(f.a) + "/clients/1"} {
		if response := serveMatrixREST(f.app.Handler, matrixActor{token: noDelete.Secret}, matrixRequest{method: http.MethodDelete, path: target}); response.Code != http.StatusForbidden {
			t.Fatalf("delete without client scope = %d %s", response.Code, response.Body.String())
		}
	}
	serveMatrixREST(f.app.Handler, matrixActor{token: limited.Secret}, matrixRequest{method: http.MethodDelete, path: path})
	var count int
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.client).Scan(&count); err != nil || count != 1 {
		t.Fatalf("client after limited REST delete = %d, %v", count, err)
	}
	limitedRequest := mcpCall("clients_delete_v1", map[string]any{"workspaceId": f.a.id.String(), "clientId": f.a.client.String()})
	serveMatrixMCP(f.app.Handler, matrixActor{token: limited.Secret}, limitedRequest, http.StatusNoContent)
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.client).Scan(&count); err != nil || count != 1 {
		t.Fatalf("client after limited MCP delete = %d, %v", count, err)
	}
	if response := serveMatrixREST(f.app.Handler, matrixActor{token: export.Secret}, matrixRequest{method: http.MethodGet, path: restBase(f.a) + "/export"}); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"displayName":"Acme"`) {
		t.Fatalf("owner export = %d %s", response.Code, response.Body.String())
	}
	if response := serveMatrixREST(f.app.Handler, matrixActor{token: exportOnly.Secret}, matrixRequest{method: http.MethodGet, path: restBase(f.a) + "/export"}); response.Code != http.StatusOK || strings.Contains(response.Body.String(), `"displayName":"Acme"`) {
		t.Fatalf("export without client scope = %d %s", response.Code, response.Body.String())
	}
	if response := serveMatrixREST(f.app.Handler, f.actor, matrixRequest{method: http.MethodDelete, path: path}); response.Code != http.StatusNoContent {
		t.Fatalf("owner REST delete = %d %s", response.Code, response.Body.String())
	}
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.client).Scan(&count); err != nil || count != 0 {
		t.Fatalf("client after owner REST delete = %d, %v", count, err)
	}
	request := mcpCall("clients_delete_v1", map[string]any{"workspaceId": f.a.id.String(), "clientId": f.a.archivedClient.String()})
	if response := serveMatrixMCP(f.app.Handler, f.actor, request, http.StatusNoContent); response.Code != http.StatusNoContent {
		t.Fatalf("owner MCP delete = %d %s", response.Code, response.Body.String())
	}
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.archivedClient).Scan(&count); err != nil || count != 0 {
		t.Fatalf("client after owner MCP delete = %d, %v", count, err)
	}
}

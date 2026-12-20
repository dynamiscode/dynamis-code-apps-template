package root

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// TestLinkedFinancialRecordsBlockClientDeletion pins the 409 retention guard at
// the composed HTTP and MCP surfaces while confirming archive remains available
// and the client and its financial link stay in place.
func TestLinkedFinancialRecordsBlockClientDeletion(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	ctx := context.Background()
	audit := identity.AuditContext{}

	var ownerID identity.UserID
	if err := f.app.DB.QueryRowContext(ctx,
		`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, f.a.id,
	).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.DB.ExecContext(ctx,
		`INSERT INTO transactions_payment_methods (workspace_id, name, display_name, enabled) VALUES (?, 'cash', 'Cash', TRUE) ON CONFLICT (workspace_id, name) DO NOTHING`, f.a.id,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.DB.ExecContext(ctx,
		`INSERT INTO transactions_entries (workspace_id, direction, amount_minor, currency, payment_method, occurred_on, client_id, note, created_by, created_at, description) VALUES (?, 'in', 100, 'USD', 'cash', '2026-01-01', ?, '', ?, '2026-01-01T00:00:00Z', 'linked sale')`,
		f.a.id, f.a.client, ownerID,
	); err != nil {
		t.Fatal(err)
	}

	path := restBase(f.a) + "/clients/" + f.a.client.String()
	response := serveMatrixREST(f.app.Handler, f.actor, matrixRequest{method: http.MethodDelete, path: path})
	if response.Code != http.StatusConflict {
		t.Fatalf("REST delete linked client = %d %s, want 409", response.Code, response.Body.String())
	}
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode conflict problem: %v (%s)", err, response.Body.String())
	}
	if problem.Code != "client-has-financial-records" || !strings.Contains(problem.Detail, "Archive the client instead") || !strings.Contains(problem.Detail, "financial records are retained") {
		t.Fatalf("conflict problem = %+v", problem)
	}

	mcp := serveMatrixMCP(f.app.Handler, f.actor, mcpCall("clients_delete_v1", map[string]any{
		"workspaceId": f.a.id.String(), "clientId": f.a.client.String(),
	}), http.StatusConflict)
	if mcp.Code != http.StatusConflict {
		t.Fatalf("MCP delete linked client = %d %s, want 409", mcp.Code, mcp.Body.String())
	}

	// A credential that may delete but not read gets the concealed success, not the conflict.
	owner, err := f.app.Identity.Authorize(ctx, ownerID, f.a.id, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	limited, err := f.app.Identity.CreateAPIToken(ctx, owner, "limited deletion", []identity.Permission{"clients:delete"}, nil, audit)
	if err != nil {
		t.Fatal(err)
	}
	if response := serveMatrixREST(f.app.Handler, matrixActor{token: limited.Secret}, matrixRequest{method: http.MethodDelete, path: path}); response.Code != http.StatusNoContent {
		t.Fatalf("concealed linked client delete = %d %s, want 204", response.Code, response.Body.String())
	}

	// The delete refused; the client and transaction attribution are retained.
	if response := serveMatrixREST(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: path}); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"displayName":"Acme"`) {
		t.Fatalf("GET retained client = %d %s", response.Code, response.Body.String())
	}
	var clientsCount, linksCount, deletedAudits int
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.client).Scan(&clientsCount); err != nil || clientsCount != 1 {
		t.Fatalf("retained client rows = %d, %v; want 1", clientsCount, err)
	}
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id = ? AND client_id = ?`, f.a.id, f.a.client).Scan(&linksCount); err != nil || linksCount != 1 {
		t.Fatalf("retained transaction links = %d, %v; want 1", linksCount, err)
	}
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'client.deleted' AND target_key = ?`, f.a.id, int64(f.a.client)).Scan(&deletedAudits); err != nil || deletedAudits != 0 {
		t.Fatalf("client.deleted audit events = %d, %v; want 0", deletedAudits, err)
	}

	// Archive remains the retain path, and the archived linked client still cannot be deleted.
	if response := serveMatrixREST(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: path + "/archive"}); response.Code != http.StatusOK {
		t.Fatalf("archive linked client = %d %s", response.Code, response.Body.String())
	}
	var archived bool
	if err := f.app.DB.QueryRowContext(ctx, `SELECT archived_at IS NOT NULL FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.client).Scan(&archived); err != nil || !archived {
		t.Fatalf("archived client state = %v, %v; want archived", archived, err)
	}
	if response := serveMatrixREST(f.app.Handler, f.actor, matrixRequest{method: http.MethodDelete, path: path}); response.Code != http.StatusConflict {
		t.Fatalf("REST delete archived linked client = %d %s, want 409", response.Code, response.Body.String())
	}
	if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients WHERE workspace_id = ? AND id = ?`, f.a.id, f.a.client).Scan(&clientsCount); err != nil || clientsCount != 1 {
		t.Fatalf("archived client rows after refused delete = %d, %v; want 1", clientsCount, err)
	}
}

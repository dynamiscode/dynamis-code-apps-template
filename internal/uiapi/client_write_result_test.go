package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// The legacy client write-result page required only a workspace-member
// session (no specific client permission), so every writer type lands
// there: a read-only viewer with a member session passes too. Outcomes:
// member -> 200 {workspaceId}; non-member -> 404 concealment; signed
// out -> 401; malformed workspace id -> 400.
func TestClientWriteResultGatesOnMembership(t *testing.T) {
	f := newClientNewFixture(t)
	path := fmt.Sprintf("/workspaces/%d/clients/result", f.owner.WorkspaceID)

	for name, secret := range map[string]string{
		"owner":   f.secret,
		"viewer":  f.viewerSecret,
		"creator": f.creatorSecret,
	} {
		ok := f.request(http.MethodGet, path, "", secret, "")
		if ok.Code != http.StatusOK {
			t.Fatalf("%s result = %d: %s", name, ok.Code, ok.Body.String())
		}
		var result struct {
			WorkspaceID int64 `json:"workspaceId"`
		}
		if err := json.Unmarshal(ok.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.WorkspaceID != int64(f.owner.WorkspaceID) {
			t.Fatalf("%s result workspaceId = %d, want %d", name, result.WorkspaceID, f.owner.WorkspaceID)
		}
	}

	// A signed-in user who is not a member of the workspace is concealed.
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z')`, "outsider@example.com"); err != nil {
		t.Fatal(err)
	}
	var outsiderID identity.UserID
	if err := f.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'outsider@example.com'`).Scan(&outsiderID); err != nil {
		t.Fatal(err)
	}
	outsider, err := f.auth.CreateSession(ctx, outsiderID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	denied := f.request(http.MethodGet, path, "", outsider.Secret, "")
	if denied.Code != http.StatusNotFound {
		t.Fatalf("non-member result = %d, want 404: %s", denied.Code, denied.Body.String())
	}

	signedOut := f.request(http.MethodGet, path, "", "", "")
	if signedOut.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out result = %d, want 401: %s", signedOut.Code, signedOut.Body.String())
	}

	badWorkspace := f.request(http.MethodGet, "/workspaces/nope/clients/result", "", f.secret, "")
	if badWorkspace.Code != http.StatusBadRequest {
		t.Fatalf("malformed workspace result = %d, want 400: %s", badWorkspace.Code, badWorkspace.Body.String())
	}
}

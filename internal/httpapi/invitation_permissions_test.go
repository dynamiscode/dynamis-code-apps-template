package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestInvitationRESTNarrowTokenScopes(t *testing.T) {
	handler, db, workspace, _ := testHandler(t)
	ctx := context.Background()
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []struct{ id, grants string }{
		{"manager", `[{"Permission":"invitations:read"},{"Permission":"invitations:create"},{"Permission":"invitations:resend"},{"Permission":"invitations:delete"}]`},
		{"offered", `[]`},
	} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, workspaceID, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	var manager identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('manager@example.com',?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspaceID, manager, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'manager')`, workspaceID, member); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, manager, workspaceID, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[identity.Permission]string{}
	for _, permission := range []identity.Permission{"invitations:read", "invitations:create", "invitations:resend", "invitations:delete"} {
		token, err := auth.CreateAPIToken(ctx, actor, string(permission), []identity.Permission{permission}, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		tokens[permission] = token.Secret
	}
	path := "/api/v1/workspaces/" + workspace + "/invitations"
	created := serveAuthorized(handler, http.MethodPost, path, `{"email":"invitee@example.com","role":"member","roleIds":["offered"]}`, tokens["invitations:create"], nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create-only token status = %d", created.Code)
	}
	var response struct {
		Invitation struct {
			ID string `json:"id"`
		} `json:"invitation"`
		URL string `json:"invitationUrl"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil || response.Invitation.ID == "" {
		t.Fatal("missing invitation id")
	}
	if got := serveAuthorized(handler, http.MethodGet, path, "", tokens["invitations:create"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("create token read = %d", got.Code)
	}
	if got := serveAuthorized(handler, http.MethodGet, path, "", tokens["invitations:read"], nil); got.Code != http.StatusOK {
		t.Fatalf("read token list = %d", got.Code)
	}
	resendPath := path + "/" + response.Invitation.ID + "/resend"
	if got := serveAuthorized(handler, http.MethodPost, resendPath, "", tokens["invitations:create"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("create token resend = %d", got.Code)
	}
	resent := serveAuthorized(handler, http.MethodPost, resendPath, "", tokens["invitations:resend"], nil)
	if resent.Code != http.StatusOK || json.Unmarshal(resent.Body.Bytes(), &response) != nil {
		t.Fatalf("resend-only token status = %d", resent.Code)
	}
	if got := serveAuthorized(handler, http.MethodDelete, path+"/"+response.Invitation.ID, "", tokens["invitations:read"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("read token revoke = %d", got.Code)
	}
	other := serveAuthorized(handler, http.MethodPost, path, `{"email":"other@example.com","role":"member","roleIds":["offered"]}`, tokens["invitations:create"], nil)
	if other.Code != http.StatusCreated {
		t.Fatalf("second create status = %d", other.Code)
	}
	var otherResponse struct {
		Invitation struct {
			ID string `json:"id"`
		} `json:"invitation"`
	}
	if json.Unmarshal(other.Body.Bytes(), &otherResponse) != nil || otherResponse.Invitation.ID == "" {
		t.Fatal("second invitation id missing")
	}
	if got := serveAuthorized(handler, http.MethodDelete, path+"/"+otherResponse.Invitation.ID, "", tokens["invitations:delete"], nil); got.Code != http.StatusNoContent {
		t.Fatalf("delete-only token revoke = %d", got.Code)
	}
	parsed, err := url.Parse(response.URL)
	if err != nil {
		t.Fatal("invalid invitation URL")
	}
	secret := parsed.Path[strings.LastIndex(parsed.Path, "/")+1:]
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"invitations:resend"}]' WHERE workspace_id = ? AND id = 'manager'`, workspaceID); err != nil {
		t.Fatal(err)
	}
	var recipient identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,email_verified_at,created_at) VALUES ('invitee@example.com',?,?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.AcceptInvitation(ctx, secret, recipient, identity.AuditContext{}); err != nil {
		t.Fatalf("resend issuer acceptance: %v", err)
	}
}

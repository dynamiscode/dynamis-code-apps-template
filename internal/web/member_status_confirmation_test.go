package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestMemberStatusRequiresConfirmationAndTransferRedirects(t *testing.T) {
	raw, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := raw.Routes()
	ctx := context.Background()
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('target@example.com', ?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspaceID, user, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/members"
	form := url.Values{"csrf": {session.CSRFSecret}, "member_id": {member.String()}, "action": {"role"}, "role": {"admin"}}
	if response := request(handler, http.MethodPost, path, form, cookies, nil); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed status change: %d", response.Code)
	}
	form.Set("confirm_role", "yes")
	form.Set("role", "viewer")
	if response := request(handler, http.MethodPost, path, form, cookies, nil); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "target@example.com") || !strings.Contains(response.Body.String(), `value="`+member.String()+`"`) || strings.Contains(response.Body.String(), `value="viewer"`) {
		t.Fatalf("invalid status draft: %d %s", response.Code, response.Body.String())
	}
	form.Set("role", "admin")
	if response := request(handler, http.MethodPost, path, form, cookies, nil); response.Code != http.StatusSeeOther {
		t.Fatalf("confirmed promotion: %d", response.Code)
	}
	form.Set("action", "transfer")
	response := request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusSeeOther || !strings.HasSuffix(response.Header().Get("Location"), "/ownership?member_id="+url.QueryEscape(member.String())) {
		t.Fatalf("transfer redirect: %d", response.Code)
	}
	var ownerRole identity.Role
	if err := db.QueryRow(`SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, owner.UserID).Scan(&ownerRole); err != nil || ownerRole != identity.Owner {
		t.Fatalf("ownership changed on redirect: %v", err)
	}
}

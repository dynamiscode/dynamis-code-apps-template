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

func TestInvitationCreateOnlyBrowserFlow(t *testing.T) {
	raw, auth, workspace, _, db := testWebWithMFARawDB(t, 10, false)
	handler := raw.Routes()
	ctx := context.Background()
	for _, role := range []struct{ id, grants string }{{"creator", `[{"Permission":"invitations:create"}]`}, {"offered", `[]`}} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, workspace, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('creator@example.com', ?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'creator')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "offered") || strings.Contains(page.Body.String(), `id="invitation-list-title"`) {
		t.Fatalf("create-only page = %d", page.Code)
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"create"}, "email": {"invitee@example.com"}, "role": {"member"}, "role_ids": {"offered"}}
	created := request(handler, http.MethodPost, path, form, cookies, nil)
	if created.Code != http.StatusOK || !strings.Contains(created.Body.String(), "The request was processed.") || strings.Contains(created.Body.String(), "Copy this invitation link") || strings.Contains(created.Body.String(), "/invitations/") {
		t.Fatalf("create-only submission disclosed invitation details: %d", created.Code)
	}
	duplicate := request(handler, http.MethodPost, path, form, cookies, nil)
	if duplicate.Code != created.Code || !strings.Contains(duplicate.Body.String(), "The request was processed.") || strings.Contains(duplicate.Body.String(), "Copy this invitation link") {
		t.Fatalf("duplicate create-only submission disclosed invitation state: %d", duplicate.Code)
	}
}

func TestInvitationResendOnlyBrowserFlow(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := raw.Routes()
	ctx := context.Background()
	for _, role := range []struct{ id, grants string }{{"resender", `[{"Permission":"invitations:resend"}]`}, {"offered", `[]`}} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, workspace, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	invite, err := auth.CreateInvitation(ctx, actor, "recipient@example.com", identity.Member, time.Hour, identity.AuditContext{}, "offered")
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('sender@example.com',?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, user, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'resender')`, workspace, member); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/invitations"
	form := url.Values{"csrf": {session.CSRFSecret}, "action": {"resend"}, "invitation_id": {invite.ID.String()}}
	resent := request(handler, http.MethodPost, path, form, cookies, nil)
	if resent.Code != http.StatusOK || !strings.Contains(resent.Body.String(), "The request was processed.") || strings.Contains(resent.Body.String(), "Copy this invitation link") || strings.Contains(resent.Body.String(), `id="invitation-list-title"`) {
		t.Fatalf("resend-only submission disclosed invitation details: %d", resent.Code)
	}
	form.Set("invitation_id", "23456789abcd")
	missing := request(handler, http.MethodPost, path, form, cookies, nil)
	if missing.Code != resent.Code || !strings.Contains(missing.Body.String(), "The request was processed.") || strings.Contains(missing.Body.String(), "Copy this invitation link") {
		t.Fatalf("missing resend disclosed invitation state: %d", missing.Code)
	}
}

package web

import (
	"context"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMemberDeleteWithoutReadUsesGenericResult(t *testing.T) {
	raw, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := raw.Routes()
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'deleter', 1, 'Deleter', '[]', '[{"Permission":"members:delete"}]')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('blind-deleter@example.com',?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var memberID, ownerMemberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspaceID, userID, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'deleter')`, workspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, owner.UserID).Scan(&ownerMemberID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/members"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="member_id"`) || strings.Contains(page.Body.String(), "owner@example.com") {
		t.Fatalf("blind member page = %d", page.Code)
	}
	for _, id := range []string{ownerMemberID.String(), "23456789abcd", memberID.String()} {
		result := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"remove"}, "member_id": {id}, "confirm_remove": {"yes"}}, cookies, nil)
		if result.Code != http.StatusSeeOther || result.Header().Get("Location") != "/?member_action=processed" {
			t.Fatalf("blind removal disclosed target state: %d to %q", result.Code, result.Header().Get("Location"))
		}
	}
	result := request(handler, http.MethodGet, "/?member_action=processed", nil, cookies, nil)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), "The request was processed.") {
		t.Fatalf("member result after leaving = %d", result.Code)
	}
}

func TestMemberRoleSelectShowsCurrentRole(t *testing.T) {
	handler, auth, workspaceID, owner := testWeb(t, 10)
	ctx := context.Background()
	invitations, err := auth.Authorize(ctx, owner.UserID, workspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, invitations, "member@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	userID, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, "member-long-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	members, err := auth.ListMembers(ctx, invitations)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range members {
		if member.UserID == userID {
			if err := auth.ChangeMemberRole(ctx, invitations, member.ID, identity.Member, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String() + "/settings/members"
	page := request(handler, http.MethodGet, path+"?all=1", nil, cookies, nil)
	body := page.Body.String()
	if page.Code != http.StatusOK ||
		!strings.Contains(body, "2 members") ||
		!strings.Contains(body, "Filter") ||
		!strings.Contains(body, "Owners and admins have full workspace access. Other members receive access from assigned roles.") ||
		!strings.Contains(body, "Ownership changes only when the selected member accepts. You then become an admin.") {
		t.Fatalf("member guidance and role selection = %d: %s", page.Code, body)
	}
	spanishCookies := append(cookies, &http.Cookie{Name: "locale", Value: "es"})
	spanish := request(handler, http.MethodGet, path+"?all=1", nil, spanishCookies, nil)
	if !strings.Contains(spanish.Body.String(), "2 miembros") ||
		!strings.Contains(spanish.Body.String(), "Filtrar") ||
		!strings.Contains(spanish.Body.String(), "Los propietarios y administradores tienen acceso completo") ||
		!strings.Contains(spanish.Body.String(), "La propiedad cambia solo cuando el miembro seleccionado acepta.") {
		t.Fatal("member guidance is not translated to Spanish")
	}
}

func TestMemberRoleFormUpdatesIntendedMember(t *testing.T) {
	env := newMembersListTestEnv(t)
	ctx := context.Background()
	principal, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := env.auth.ListMembers(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	var target identity.MemberSummary
	for _, member := range members {
		if member.Role == identity.Member {
			target = member
		}
	}
	if target.ID == 0 {
		t.Fatal("member missing")
	}
	path := "/workspaces/" + env.workspaceID.String() + "/settings/members"
	form := url.Values{"csrf": {env.csrf}, "member_id": {target.ID.String()}, "role": {string(identity.Admin)}, "action": {"role"}}
	unconfirmed := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if unconfirmed.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed admin promotion = %d", unconfirmed.Code)
	}
	form.Set("confirm_role", "yes")
	response := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("confirmed admin promotion = %d: %s", response.Code, response.Body.String())
	}
	members, err = env.auth.ListMembers(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range members {
		if member.ID == target.ID {
			if member.Role != identity.Admin {
				t.Fatalf("updated status = %q, want admin", member.Role)
			}
			return
		}
	}
	t.Fatal("updated member is missing")
}

func TestMemberRemovalAndTransferRequireServerConfirmation(t *testing.T) {
	env := newMembersListTestEnv(t)
	path := "/workspaces/" + env.workspaceID.String() + "/settings/members"
	principal, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := env.auth.ListMembers(context.Background(), principal)
	if err != nil {
		t.Fatal(err)
	}
	var target identity.MemberSummary
	for _, member := range members {
		if member.Role == identity.Member {
			target = member
		}
	}
	if target.ID == 0 {
		t.Fatal("member missing")
	}
	response := request(env.routes, http.MethodPost, path, url.Values{
		"csrf": {env.csrf}, "member_id": {target.ID.String()}, "action": {"remove"},
	}, env.cookies, nil)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed removal = %d", response.Code)
	}
	response = request(env.routes, http.MethodPost, path, url.Values{
		"csrf": {env.csrf}, "member_id": {target.ID.String()}, "action": {"transfer"},
	}, env.cookies, nil)
	if response.Code != http.StatusSeeOther || !strings.Contains(response.Header().Get("Location"), "/ownership?member_id=") {
		t.Fatalf("transfer did not open confirmation: %d %s", response.Code, response.Header().Get("Location"))
	}
	members, err = env.auth.ListMembers(context.Background(), principal)
	if err != nil || len(members) != 2 {
		t.Fatalf("membership changed before confirmation: %v, %v", members, err)
	}
	for _, member := range members {
		if member.ID == target.ID && member.Role != identity.Member {
			t.Fatalf("unconfirmed actions changed target status to %q", member.Role)
		}
		if member.UserID == env.ownerID && member.Role != identity.Owner {
			t.Fatalf("unconfirmed actions changed owner status to %q", member.Role)
		}
	}
}

func TestMemberRemovalRequiresCSRFAndConfirmedOrdinaryForm(t *testing.T) {
	env := newMembersListTestEnv(t)
	ctx := context.Background()
	path := "/workspaces/" + env.workspaceID.String() + "/settings/members"
	principal, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := env.auth.ListMembers(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	var target identity.MemberSummary
	for _, member := range members {
		if member.Role == identity.Member {
			target = member
			break
		}
	}
	if target.ID == 0 {
		t.Fatal("member missing")
	}
	form := url.Values{"member_id": {target.ID.String()}, "action": {"remove"}, "confirm_remove": {"yes"}}
	withoutCSRF := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if withoutCSRF.Code != http.StatusForbidden {
		t.Fatalf("removal without CSRF = %d, want 403: %s", withoutCSRF.Code, withoutCSRF.Body.String())
	}
	form.Set("csrf", env.csrf)
	confirmed := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if confirmed.Code != http.StatusSeeOther {
		t.Fatalf("confirmed removal = %d, want redirect: %s", confirmed.Code, confirmed.Body.String())
	}
	members, err = env.auth.ListMembers(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range members {
		if member.ID == target.ID {
			t.Fatal("confirmed removal left member in workspace")
		}
	}
}

func TestMemberOwnershipTransferRequiresOwnerPermissionAndConfirmation(t *testing.T) {
	env := newMembersListTestEnv(t)
	ctx := context.Background()
	principal, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersRead)
	if err != nil {
		t.Fatal(err)
	}
	members, err := env.auth.ListMembers(ctx, principal)
	if err != nil {
		t.Fatal(err)
	}
	var target identity.MemberSummary
	for _, member := range members {
		if member.Role == identity.Member {
			target = member
		}
	}
	if target.ID == 0 {
		t.Fatal("member missing")
	}
	if err := env.auth.ChangeMemberRole(ctx, principal, target.ID, identity.Admin, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	adminSession, err := env.auth.CreateSession(ctx, target.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	adminCookies := []*http.Cookie{{Name: "session", Value: adminSession.Secret}, {Name: "csrf", Value: adminSession.CSRFSecret}}
	path := "/workspaces/" + env.workspaceID.String() + "/ownership"
	adminForm := url.Values{"csrf": {adminSession.CSRFSecret}, "member_id": {target.ID.String()}, "action": {"propose"}, "confirm": {"yes"}, "password": {"member-long-password"}}
	response := request(env.routes, http.MethodPost, path, adminForm, adminCookies, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("admin proposal = %d, want denied", response.Code)
	}
	ownerForm := url.Values{"csrf": {env.csrf}, "member_id": {target.ID.String()}, "action": {"propose"}, "password": {"long-enough-password"}}
	response = request(env.routes, http.MethodPost, path, ownerForm, env.cookies, nil)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed proposal = %d", response.Code)
	}
	ownerForm.Set("confirm", "yes")
	response = request(env.routes, http.MethodPost, path, ownerForm, env.cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("owner proposal = %d: %s", response.Code, response.Body.String())
	}
	principal, err = env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.OwnershipTransfer)
	if err != nil || principal.Role != identity.Owner {
		t.Fatalf("owner changed before acceptance: %q, %v", principal.Role, err)
	}
	principal, err = env.auth.Authorize(ctx, target.UserID, env.workspaceID, identity.MembersRead)
	if err != nil || principal.Role != identity.Admin {
		t.Fatalf("target status changed before acceptance: %q, %v", principal.Role, err)
	}
}

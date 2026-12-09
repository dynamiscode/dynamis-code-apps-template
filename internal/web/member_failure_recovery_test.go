package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestMemberMutationsRecoverFromStorageFailure(t *testing.T) {
	for _, tc := range []struct {
		name, action, trigger string
	}{
		{"status", "role", `CREATE TRIGGER fail_member_change BEFORE UPDATE OF role ON workspace_members BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`},
		{"remove", "remove", `CREATE TRIGGER fail_member_change BEFORE DELETE ON workspace_members BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`},
		{"roles", "workspace_roles", `CREATE TRIGGER fail_member_change BEFORE INSERT ON workspace_role_assignments BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
			var userID identity.UserID
			var memberID identity.MemberID
			now := time.Now().UTC().Format(time.RFC3339Nano)
			if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('target@example.com',?) RETURNING id`, now).Scan(&userID); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, userID, now).Scan(&memberID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'draft-role', 1, 'Draft role', '[]', '[]')`, workspace); err != nil {
				t.Fatal(err)
			}
			session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
			path := "/workspaces/" + workspace.String() + "/settings/members"
			if _, err := db.Exec(tc.trigger); err != nil {
				t.Fatal(err)
			}
			form := url.Values{"csrf": {session.CSRFSecret}, "member_id": {memberID.String()}, "action": {tc.action}, "role": {"admin"}, "confirm_role": {"yes"}, "confirm_remove": {"yes"}, "workspace_role": {"draft-role"}}
			response := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
			body := response.Body.String()
			if response.Code != http.StatusUnprocessableEntity || strings.Contains(body, "private storage failure") || !strings.Contains(body, "target@example.com") {
				t.Fatalf("failure response = %d: %s", response.Code, body)
			}
			switch tc.action {
			case "role":
				if !strings.Contains(body, `<option selected value="admin"`) || !strings.Contains(body, `name="confirm_role"`) {
					t.Fatalf("status draft lost: %s", body)
				}
			case "remove":
				if !strings.Contains(body, `name="confirm_remove"`) || !strings.Contains(body, memberID.String()) {
					t.Fatalf("removal recovery missing: %s", body)
				}
			case "workspace_roles":
				if !strings.Contains(body, "Draft role") || !regexp.MustCompile(`<input[^>]*value="draft-role"[^>]*checked="checked"`).MatchString(body) {
					t.Fatalf("role draft lost: %s", body)
				}
			}
			var role string
			if err := db.QueryRow(`SELECT role FROM workspace_members WHERE id = ? AND workspace_id = ?`, memberID, workspace).Scan(&role); err != nil || role != "member" {
				t.Fatalf("member after failed mutation = %q, %v", role, err)
			}
			var count int
			if err := db.QueryRow(`SELECT count(*) FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ?`, workspace, memberID).Scan(&count); err != nil || count != 0 {
				t.Fatalf("assignments after failed mutation = %d, %v", count, err)
			}
		})
	}
}

func TestMemberMutationPermissionLossPreservesAssignmentDraft(t *testing.T) {
	h, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	var memberID, targetID identity.MemberID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('assigner@example.com',?) RETURNING id`, now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, userID, now).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, owner.UserID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'assigner', 1, 'Assigner', '[]', '[{"Permission":"roles:assign"},{"Permission":"roles:read"},{"Permission":"members:read"}]'), (?, 'draft-role', 1, 'Draft role', '[]', '[]')`, workspace, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'assigner')`, workspace, memberID); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/members"
	page := request(h.Routes(), http.MethodGet, path+"?workspace_roles="+targetID.String(), nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Draft role") {
		t.Fatalf("assignment form = %d: %s", page.Code, page.Body.String())
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = '[]' WHERE workspace_id = ? AND id = 'assigner'`, workspace); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {session.CSRFSecret}, "member_id": {targetID.String()}, "action": {"workspace_roles"}, "workspace_role": {"draft-role"}}
	response := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusForbidden || !strings.Contains(body, "draft-role") || strings.Contains(body, "owner@example.com") {
		t.Fatalf("revoked assignment = %d: %s", response.Code, body)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ? AND role_id = 'draft-role'`, workspace, targetID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unauthorized assignment = %d, %v", count, err)
	}
}

func TestBlindMemberRemovalStorageFailureDoesNotExposeMember(t *testing.T) {
	h, auth, workspace, _, db := testWebWithMFARawDB(t, 10, false)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var actor, target identity.UserID
	var actorMember, targetMember identity.MemberID
	for _, row := range []struct {
		email  string
		user   *identity.UserID
		member *identity.MemberID
	}{{"blind@example.com", &actor, &actorMember}, {"private-target@example.com", &target, &targetMember}} {
		if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES (?,?) RETURNING id`, row.email, now).Scan(row.user); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspace, *row.user, now).Scan(row.member); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'blind-delete', 1, 'Blind delete', '[]', '[{"Permission":"members:delete"}]')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'blind-delete')`, workspace, actorMember); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), actor, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	if _, err := db.Exec(`CREATE TRIGGER fail_blind_remove BEFORE DELETE ON workspace_members BEGIN SELECT RAISE(ABORT, 'private storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + workspace.String() + "/settings/members"
	form := url.Values{"csrf": {session.CSRFSecret}, "member_id": {targetMember.String()}, "action": {"remove"}, "confirm_remove": {"yes"}}
	response := request(h.Routes(), http.MethodPost, path, form, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, targetMember.String()) || !strings.Contains(body, `name="confirm_remove"`) || strings.Contains(body, "private-target@example.com") || strings.Contains(body, "private storage failure") {
		t.Fatalf("blind failure = %d: %s", response.Code, body)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM workspace_members WHERE workspace_id = ? AND id = ?`, workspace, targetMember).Scan(&count); err != nil || count != 1 {
		t.Fatalf("member after failure = %d, %v", count, err)
	}
}

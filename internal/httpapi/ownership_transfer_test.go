package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestOwnershipAPIProposesWithSessionAndReauthentication(t *testing.T) {
	for _, failNotification := range []bool{false, true} {
		t.Run(fmt.Sprint(failNotification), func(t *testing.T) {
			handler, db, workspace, token := testHandler(t)
			ctx := context.Background()
			auth, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			var owner identity.UserID
			if err := db.QueryRow(`SELECT id FROM users WHERE email = 'owner@example.com'`).Scan(&owner); err != nil {
				t.Fatal(err)
			}
			session, err := auth.CreateSession(ctx, owner, "local", "", time.Hour, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			var target identity.UserID
			if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('target@example.com', ?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&target); err != nil {
				t.Fatal(err)
			}
			var member identity.MemberID
			if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?) RETURNING id`, identity.ParseWorkspaceIDOrZero(workspace), target, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
				t.Fatal(err)
			}
			path := "/api/v1/workspaces/" + workspace + "/ownership"
			body := fmt.Sprintf(`{"memberId":%q,"credential":"long-enough-password"}`, member.String())
			withoutSession := serveAuthorized(handler, http.MethodPost, path, body, token, nil)
			if withoutSession.Code != http.StatusUnauthorized {
				t.Fatalf("missing session status = %d", withoutSession.Code)
			}
			headers := map[string]string{"Cookie": "session=" + session.Secret}
			wrong := fmt.Sprintf(`{"memberId":%q,"credential":"wrong-password"}`, member.String())
			if response := serveAuthorized(handler, http.MethodPost, path, wrong, token, headers); response.Code == http.StatusAccepted {
				t.Fatal("accepted wrong reauthentication")
			}
			if failNotification {
				if _, err := db.Exec(`CREATE TRIGGER fail_ownership_notification BEFORE INSERT ON notifications BEGIN SELECT RAISE(FAIL, 'notification unavailable'); END`); err != nil {
					t.Fatal(err)
				}
			}
			proposed := serveAuthorized(handler, http.MethodPost, path, body, token, headers)
			if proposed.Code != http.StatusAccepted || !strings.Contains(proposed.Body.String(), `"status":"pending"`) || strings.Contains(proposed.Body.String(), "long-enough-password") {
				t.Fatalf("proposal status = %d", proposed.Code)
			}
			if strings.Contains(proposed.Body.String(), "notificationWarning") != failNotification {
				t.Fatal("incorrect notification warning")
			}
			var actualOwner identity.UserID
			if err := db.QueryRow(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, identity.ParseWorkspaceIDOrZero(workspace)).Scan(&actualOwner); err != nil || actualOwner != owner {
				t.Fatalf("ownership changed before acceptance: %v", err)
			}
		})
	}
}

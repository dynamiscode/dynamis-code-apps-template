package identity

import (
	"context"
	"testing"
	"time"
)

func TestSCIMMembershipLossRevokesPendingActionsAndCredentials(t *testing.T) {
	for _, method := range []string{"user", "group"} {
		t.Run(method, func(t *testing.T) {
			service, db := newTestService(t)
			ctx := context.Background()
			bootstrap := bootstrapOwner(t, service)
			owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, SCIMManage)
			configureSCIMTestRole(t, service, owner, "scim-member")
			provisioned, err := service.CreateSCIMUser(ctx, owner, SCIMUserInput{UserName: method + "-removed@example.com"}, AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			target := provisioned.UserID
			session, err := service.CreateSession(ctx, target, "local", "", time.Hour, AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			ownerSession := ownershipTestSession(t, service, bootstrap.UserID)
			member := memberIDFor(t, service, owner, target)
			if err := service.ProposeOwnershipTransfer(ctx, ownerSession, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "owner-long-password"}, AuditContext{}); err != nil {
				t.Fatal(err)
			}
			now := timestamp(service.now())
			expires := timestamp(service.now().Add(time.Hour))
			if _, err := db.Exec(`INSERT INTO api_tokens (user_id, workspace_id, name, secret_hash, scopes, created_at) VALUES (?, ?, 'test', 'scim-loss-token', '[]', ?)`, target, bootstrap.WorkspaceID, now); err != nil {
				t.Fatal(err)
			}
			var clientID, grantID int64
			if err := db.QueryRow(`INSERT INTO oauth_clients (client_id, name, redirect_uris, created_at) VALUES ('scim-loss', 'test', '[]', ?) RETURNING id`, now).Scan(&clientID); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`INSERT INTO oauth_grants (user_id, workspace_id, client_id, session_id, scopes, auth_level, created_at) VALUES (?, ?, ?, ?, '[]', 1, ?) RETURNING id`, target, bootstrap.WorkspaceID, clientID, session.ID, now).Scan(&grantID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO oauth_tokens (id, grant_id, kind, secret_hash, client_id, created_at, expires_at) VALUES ('scim-loss-oauth', ?, 'access', 'scim-loss-oauth-hash', ?, ?, ?)`, grantID, clientID, now, expires); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO ownership_reauthentication_proofs (secret_hash, user_id, session_id, workspace_id, operation, target_member_id, transfer_id, expires_at) VALUES ('scim-loss-proof', ?, ?, ?, 'accept', ?, 'transfer', ?)`, target, session.ID, bootstrap.WorkspaceID, member, expires); err != nil {
				t.Fatal(err)
			}
			user, err := service.GetSCIMUser(ctx, owner, target.String())
			if err != nil {
				t.Fatal(err)
			}
			if method == "group" {
				group, err := service.GetSCIMGroup(ctx, owner, "scim-member")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := service.PatchSCIMGroup(ctx, owner, group.ID, []SCIMGroupOperation{{Operation: "remove", Members: []string{user.ID}}}, group.Version, AuditContext{}); err != nil {
					t.Fatal(err)
				}
				for _, query := range []string{
					`SELECT COUNT(*) FROM workspace_ownership_transfers WHERE target_user_id = ?`,
					`SELECT COUNT(*) FROM ownership_reauthentication_proofs WHERE user_id = ?`,
					`SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL`,
					`SELECT COUNT(*) FROM oauth_grants WHERE user_id = ? AND revoked_at IS NULL`,
				} {
					var count int
					if err := db.QueryRow(query, target).Scan(&count); err != nil || count != 1 {
						t.Fatalf("role removal preservation check %s = %d, %v", query, count, err)
					}
				}
				user, err = service.GetSCIMUser(ctx, owner, user.ID)
				if err != nil || !user.Active {
					t.Fatalf("roleless user = %+v, %v", user, err)
				}
			}
			if _, err := service.PatchSCIMUser(ctx, owner, user.ID, SCIMUserPatch{Active: boolPtr(false)}, user.Version, AuditContext{}); err != nil {
				t.Fatal(err)
			}
			for _, query := range []string{
				`SELECT COUNT(*) FROM workspace_ownership_transfers WHERE target_user_id = ?`,
				`SELECT COUNT(*) FROM ownership_reauthentication_proofs WHERE user_id = ?`,
				`SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL`,
				`SELECT COUNT(*) FROM oauth_grants WHERE user_id = ? AND revoked_at IS NULL`,
			} {
				var count int
				if err := db.QueryRow(query, target).Scan(&count); err != nil || count != 0 {
					t.Fatalf("revocation check %s = %d, %v", query, count, err)
				}
			}
			if _, err := db.Exec(`UPDATE oauth_grants SET revoked_at = NULL WHERE id = ?`, grantID); err != nil {
				t.Fatal(err)
			}
			var revoked *string
			if err := db.QueryRow(`SELECT revoked_at FROM oauth_tokens WHERE id = 'scim-loss-oauth'`).Scan(&revoked); err != nil || revoked == nil {
				t.Fatalf("OAuth token reactivated: %v, %v", revoked, err)
			}
			var owners int
			if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, bootstrap.WorkspaceID).Scan(&owners); err != nil || owners != 1 {
				t.Fatalf("owners = %d, %v", owners, err)
			}
		})
	}
}

func TestAccountDeletionCancelsOwnershipTransfer(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	target := insertUser(t, service, db, "delete-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, target, Member)
	member := memberIDFor(t, service, owner, target)
	session := ownershipTestSession(t, service, bootstrap.UserID)
	if err := service.ProposeOwnershipTransfer(ctx, session, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: "owner-long-password"}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteAccount(ctx, bootstrap.UserID, "owner-long-password", AuditContext{}); err != ErrOwnedWorkspace {
		t.Fatalf("owner deletion = %v", err)
	}
	if err := service.DeleteAccount(ctx, target, "user-long-password", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_ownership_transfers WHERE workspace_id = ?`, bootstrap.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("pending transfer count = %d, %v", count, err)
	}
}

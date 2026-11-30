package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresIdentityLifecycle(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	service, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	service.passwordParams = passwordParams{
		memory: 64, iterations: 1, parallelism: 1, saltLength: 16, keyLength: 32,
	}
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	bootstrap, err := service.BootstrapFirstOwner(ctx, BootstrapInput{
		Email: "owner@example.com", Password: "postgres-owner-password",
		WorkspaceName: "PostgreSQL",
	}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, InvitationsManage)
	configureSCIMTestRole(t, service, owner, "scim-member")
	scimToken, err := service.CreateSCIMToken(ctx, owner, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scim, err := service.AuthenticateSCIMToken(ctx, scimToken.Secret, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	scimUser, err := service.CreateSCIMUser(ctx, scim, SCIMUserInput{
		ExternalID: "postgres-scim-user", UserName: "postgres-scim@example.com",
	}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PatchSCIMUser(ctx, scim, scimUser.ID, SCIMUserPatch{Active: boolPtr(false)}, scimUser.Version, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roleUsers := map[Role]UserID{Owner: bootstrap.UserID}
	for _, role := range []Role{Admin, Member, Viewer} {
		userID := postgresInsertUser(t, service, string(role)+"-matrix@example.com")
		if _, err := service.exec(ctx, db, `
			INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
			VALUES (?, ?, ?, ?)
		`, bootstrap.WorkspaceID, userID, role, timestamp(now)); err != nil {
			t.Fatal(err)
		}
		roleUsers[role] = userID
	}
	for roleIndex, role := range []Role{Owner, Admin, Member, Viewer} {
		for permission, grants := range authorizationMatrix {
			_, err := service.Authorize(ctx, roleUsers[role], bootstrap.WorkspaceID, permission)
			if want := roleIndex < 2 && grants[roleIndex]; (want && err != nil) || (!want && !errors.Is(err, ErrForbidden)) {
				t.Errorf("PostgreSQL role %s permission %s error = %v, want allowed = %v", role, permission, err, want)
			}
		}
	}
	for roleIndex, role := range []Role{Member, Viewer} {
		var roleGrants []RoleGrant
		for permission, grants := range authorizationMatrix {
			if grants[roleIndex+2] {
				roleGrants = append(roleGrants, RoleGrant{Permission: permission})
			}
		}
		encoded, err := json.Marshal(roleGrants)
		if err != nil {
			t.Fatal(err)
		}
		roleID := string(role) + "-matrix"
		if _, err := service.exec(ctx, db, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, '[]', ?)`, bootstrap.WorkspaceID, roleID, roleID, string(encoded)); err != nil {
			t.Fatal(err)
		}
		if _, err := service.exec(ctx, db, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, ? FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, roleID, bootstrap.WorkspaceID, roleUsers[role]); err != nil {
			t.Fatal(err)
		}
		for permission, grants := range authorizationMatrix {
			_, err := service.Authorize(ctx, roleUsers[role], bootstrap.WorkspaceID, permission)
			if want := grants[roleIndex+2]; (want && err != nil) || (!want && !errors.Is(err, ErrForbidden)) {
				t.Errorf("PostgreSQL assigned role %s permission %s error = %v, want allowed = %v", role, permission, err, want)
			}
		}
	}

	session, err := service.CreateSession(
		ctx, bootstrap.UserID, "local", "", time.Hour, AuditContext{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateSession(ctx, session.Secret); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RevokeSession(ctx, bootstrap.UserID, session.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateSession(ctx, session.Secret); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revoked session error = %v", err)
	}

	if _, err := service.exec(ctx, db, `INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?, 'invitation-test', 1, 'Invitation test', '[]', '[{"Permission":"resources:read"},{"Permission":"resources:write"}]')`, bootstrap.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateInvitation(
		ctx, owner, "member@example.com", Member, time.Hour, AuditContext{}, "invitation-test",
	)
	if err != nil {
		t.Fatal(err)
	}
	memberID := postgresInsertUser(t, service, "member@example.com")
	if _, err := service.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(now), memberID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitation(
		ctx, invitation.Secret, memberID, AuditContext{},
	); err != nil {
		t.Fatal(err)
	}
	handoffInvitation, err := service.CreateInvitation(
		ctx, owner, "handoff@example.com", Member, time.Hour, AuditContext{}, "invitation-test",
	)
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := service.BeginInvitationReturn(ctx, handoffInvitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	handoffUser := postgresInsertUser(t, service, "handoff@example.com")
	if _, err := service.exec(ctx, db, `UPDATE users SET email_verified_at = ? WHERE id = ?`, timestamp(now), handoffUser); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AcceptInvitationReturn(ctx, handoff.Token, handoff.Binding, handoffUser, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	member := mustAuthorize(t, service, memberID, bootstrap.WorkspaceID, ResourcesWrite)
	token, err := service.CreateAPIToken(
		ctx, member, "postgres", []Permission{ResourcesRead, ResourcesWrite},
		nil, AuditContext{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(
		ctx, token.Secret, ResourcesWrite, AuditContext{},
	); err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeAPIToken(ctx, member, token.ID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateAPIToken(
		ctx, token.Secret, ResourcesRead, AuditContext{},
	); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked token error = %v", err)
	}

	transaction, err := service.beginOIDCTransaction(
		ctx, "company", "browser", "https://app.example.com/callback",
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.consumeOIDCTransaction(
		ctx, transaction.ProviderID, transaction.BrowserSession,
		transaction.State, transaction.PKCEVerifier, transaction.Nonce,
		transaction.RedirectURI,
	); err != nil {
		t.Fatal(err)
	}

	for _, secret := range []string{
		"postgres-owner-password", session.Secret, session.CSRFSecret,
		invitation.Secret, handoffInvitation.Secret, handoff.Token, handoff.Binding, token.Secret, transaction.State,
		transaction.PKCEVerifier, transaction.Nonce, transaction.BrowserSession,
	} {
		var count int
		if err := db.QueryRow(`
			SELECT COUNT(*) FROM (
				SELECT COALESCE(password_hash, '') AS value FROM users
				UNION ALL SELECT secret_hash || csrf_hash FROM sessions
				UNION ALL SELECT secret_hash FROM invitations
				UNION ALL SELECT token_hash || binding_hash FROM invitation_return_handoffs
				UNION ALL SELECT secret_hash FROM api_tokens
				UNION ALL SELECT secret_hash FROM scim_tokens
				UNION ALL SELECT state_hash || browser_session_hash || pkce_verifier_hash || nonce_hash FROM oidc_transactions
				UNION ALL SELECT metadata FROM audit_events
			) values_to_check WHERE value LIKE '%' || $1 || '%'
		`, secret).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("PostgreSQL contains plaintext secret")
		}
	}
}

func TestPostgresMFA(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: databaseURL, MaxOpenConns: 2, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithMFA(db, config.Postgres, MFAConfig{
		Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"),
		RelyingPartyID: "localhost", Origins: []string{"http://localhost:8080"}, DisplayName: "Dynamis Code",
	})
	if err != nil {
		t.Fatal(err)
	}
	service.passwordParams = passwordParams{memory: 64, iterations: 1, parallelism: 1, saltLength: 16, keyLength: 32}
	marker, err := id.New()
	if err != nil {
		t.Fatal(err)
	}
	userID := postgresInsertUser(t, service, fmt.Sprintf("mfa-%s@example.com", marker))
	t.Cleanup(func() { _, _ = db.ExecContext(ctx, "DELETE FROM users WHERE id = $1", userID) })
	session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := service.BeginTOTPEnrollment(ctx, userID, session.ID, "postgres-user-password", AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, totpTestCode(enrollment.Secret, service.now()), AuditContext{}); err != nil {
		t.Fatal(err)
	}
}

func postgresInsertUser(t *testing.T, service *Service, email string) UserID {
	t.Helper()
	passwordHash, err := hashPassword("postgres-user-password", service.passwordParams)
	if err != nil {
		t.Fatal(err)
	}
	var userID UserID
	if err := service.queryRow(context.Background(), service.db, `
		INSERT INTO users (email, password_hash, created_at)
		VALUES (?, ?, ?)
		RETURNING id
	`, email, passwordHash, timestamp(service.now())).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	return userID
}

package web

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type invitationRaceConnector struct {
	driver             driver.Driver
	dsn                string
	revoke             func()
	acceptanceStarted  bool
	revokedHandoffRead bool
}

func (c *invitationRaceConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.driver.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return &invitationRaceConn{Conn: conn, connector: c}, nil
}

func (c *invitationRaceConnector) Driver() driver.Driver { return c.driver }

type invitationRaceConn struct {
	driver.Conn
	connector *invitationRaceConnector
}

func (c *invitationRaceConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	// CSRF verification follows handoff validation and precedes acceptance.
	if c.connector.revoke != nil && strings.Contains(query, "SELECT csrf_hash, expires_at, revoked_at") {
		revoke := c.connector.revoke
		c.connector.revoke = nil
		revoke()
	}
	if queryer, ok := c.Conn.(driver.QueryerContext); ok {
		rows, err := queryer.QueryContext(ctx, query, args)
		if err == nil && c.connector.acceptanceStarted && strings.Contains(query, "FROM invitation_return_handoffs WHERE token_hash = ?") {
			c.connector.revokedHandoffRead = true
		}
		return rows, err
	}
	return nil, driver.ErrSkip
}

func (c *invitationRaceConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	c.connector.acceptanceStarted = true
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
}

func TestInvitationRevokedAfterHandoffValidationCannotBeAccepted(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "invitation-race.db")
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, actor, "recipient@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var recipient identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, email_verified_at, created_at) VALUES (?, ?, ?) RETURNING id`, "recipient@example.com", now, now).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, recipient, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	var revokeErr error
	revoked := false
	connector := &invitationRaceConnector{driver: db.Driver(), dsn: cfg.Database.SQLitePath}
	connector.revoke = func() {
		revokeErr = auth.RevokeInvitation(ctx, actor, invitation.ID, identity.AuditContext{})
		revoked = true
	}
	handlerDB := sql.OpenDB(connector)
	handlerDB.SetMaxOpenConns(1)
	t.Cleanup(func() { handlerDB.Close() })
	handlerAuth, err := identity.NewService(handlerDB, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	web, err := NewHandler(handlerAuth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{
		{Name: "invitation_handoff", Value: handoff.Token},
		{Name: "invitation_handoff_binding", Value: handoff.Binding},
		{Name: "session", Value: session.Secret},
		{Name: "csrf", Value: session.CSRFSecret},
	}
	response := request(web.Routes(), http.MethodPost, invitationContinuePath, url.Values{"csrf": {session.CSRFSecret}}, cookies, nil)
	if !revoked || revokeErr != nil {
		t.Fatalf("revocation between validation and acceptance: reached=%v, error=%v", revoked, revokeErr)
	}
	if !connector.acceptanceStarted || !connector.revokedHandoffRead {
		t.Fatal("acceptance did not re-check the revoked handoff in its transaction")
	}
	body := response.Body.String()
	if response.Code != http.StatusNotFound || !strings.Contains(body, "This invitation link is unavailable.") || !strings.Contains(body, "Ask the inviter to review the access and send a new invitation.") {
		t.Fatalf("revoked invitation response = %d, body = %s", response.Code, body)
	}
	if strings.Contains(body, invitation.Secret) {
		t.Fatal("revoked invitation response disclosed the invitation secret")
	}
	var memberships int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, recipient).Scan(&memberships); err != nil {
		t.Fatal(err)
	}
	if memberships != 0 {
		t.Fatalf("revoked invitation granted %d memberships", memberships)
	}
}

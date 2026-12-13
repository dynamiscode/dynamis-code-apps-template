package uiapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func newPostgresTableFixture(t *testing.T) clientsListFixture {
	t.Helper()
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("POSTGRES_TEST_URL must be a PostgreSQL URL")
	}
	ctx := context.Background()
	admin, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: databaseURL, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "ui_table_" + hex.EncodeToString(random[:])
	if _, err := admin.ExecContext(ctx, fmt.Sprintf(`CREATE SCHEMA "%s"`, schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(ctx, fmt.Sprintf(`DROP SCHEMA "%s" CASCADE`, schema)); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: parsed.String(), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var viewerID identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, password_hash, created_at) VALUES ($1, $2, $3) RETURNING id`, "viewer@example.com", "unused-hash", now).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, $3, $4)`, owner.WorkspaceID, viewerID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	sessionFor := func(userID identity.UserID) string {
		t.Helper()
		session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return session.Secret
	}
	clientSvc := clients.NewService(db, config.Postgres, service, 10)
	return clientsListFixture{
		handler: New(service, "service-secret", "https://app.example", WithClientsList(clientSvc)),
		db:      db, service: service, clients: clientSvc, owner: owner,
		secret: sessionFor(owner.UserID), viewer: sessionFor(viewerID),
	}
}

func TestPostgresTableScopedAuthorization(t *testing.T) {
	t.Run("clients", func(t *testing.T) {
		testClientsListScopedReader(t, newPostgresTableFixture(t), config.Postgres)
	})
	t.Run("transactions", func(t *testing.T) {
		testTransactionsListScopedFacets(t, newPostgresTableFixture(t), config.Postgres)
	})
	t.Run("engagements", func(t *testing.T) {
		testEngagementsListScopedFacets(t, newPostgresTableFixture(t), config.Postgres)
	})
}

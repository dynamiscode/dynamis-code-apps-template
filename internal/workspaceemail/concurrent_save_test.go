package workspaceemail

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func exerciseConcurrentRotation(t *testing.T, a, b *Service, actor identity.Principal) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a.login = func(context.Context, config.Mail, string) error { return nil }
	b.login = func(context.Context, config.Mail, string) error { return nil }
	if err := a.Save(ctx, actor, actor.WorkspaceID, validInput("old-secret"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	a.login = func(ctx context.Context, _ config.Mail, _ string) error {
		close(entered)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	result := make(chan error, 1)
	go func() { result <- a.Save(ctx, actor, actor.WorkspaceID, validInput(""), identity.AuditContext{}) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("first save did not reach provider validation")
	}
	if err := b.Save(ctx, actor, actor.WorkspaceID, validInput("new-secret"), identity.AuditContext{}); err != nil {
		close(release)
		t.Fatal(err)
	}
	close(release)
	if err := <-result; !errors.Is(err, ErrSettingsStale) {
		t.Fatal("stale blank-secret save overwrote rotated credentials")
	}
	var actual string
	b.login = func(_ context.Context, cfg config.Mail, _ string) error { actual = cfg.Password; return nil }
	if err := b.Save(ctx, actor, actor.WorkspaceID, validInput(""), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if actual != "new-secret" {
		t.Fatalf("rotated credential was not retained")
	}
}

func TestConcurrentBlankSaveDoesNotUndoRotationSQLite(t *testing.T) {
	a, _, actor, _ := testService(t, nil)
	b := NewService(a.db, a.driver, a.auth, a.secrets, nil, a.logger)
	exerciseConcurrentRotation(t, a, b, actor)
}

func TestConcurrentBlankSaveDoesNotUndoRotationPostgres(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion)
	a := NewService(db, config.Postgres, auth, keys, nil, slog.Default())
	b := NewService(db, config.Postgres, auth, keys, nil, slog.Default())
	exerciseConcurrentRotation(t, a, b, actor)
}

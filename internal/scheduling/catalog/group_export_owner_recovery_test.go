package catalog

import (
	"context"
	"slices"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scheduling"
)

func TestGroupExportOwnerRecoveryForRestrictedFeatures(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{
		Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "group-recovery@example.com", Password: "long-enough-password", WorkspaceName: "Group recovery",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, "scheduling_resources:create")
	if err != nil {
		t.Fatal(err)
	}
	resources := scheduling.NewService(db, auth)
	resource, err := resources.Create(ctx, owner, boot.WorkspaceID, "Room", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resources.SetWorkingHours(ctx, owner, boot.WorkspaceID, resource.ID, []scheduling.WorkingHours{{Weekday: 1, Start: "09:00", End: "17:00"}}); err != nil {
		t.Fatal(err)
	}
	duration := 60
	entry, err := catalog.NewService(db, auth, nil).Create(ctx, owner, boot.WorkspaceID, "Visit", &duration, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, auth)
	session, err := svc.CreateGroupSession(ctx, owner, boot.WorkspaceID, resource.ID, entry.ID, time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC), 1)
	if err != nil {
		t.Fatal(err)
	}
	var clientID int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, boot.WorkspaceID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO scheduling_group_reservations (workspace_id, booking_id, client_id, status) VALUES (?, ?, ?, 'confirmed')`, boot.WorkspaceID, session.ID, clientID); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var manager identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Manager", now).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, manager, boot.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, boot.WorkspaceID, manager, now, `{"features":{"exercise":true}}`); err != nil {
		t.Fatal(err)
	}
	managerActor, err := auth.Authorize(ctx, boot.UserID, manager, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	exportActor, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.WorkspaceExport)
	if err != nil {
		t.Fatal(err)
	}
	var memberUser identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "group-member@example.com", now).Scan(&memberUser); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, boot.WorkspaceID, memberUser, now); err != nil {
		t.Fatal(err)
	}
	memberActor := identity.Principal{UserID: memberUser, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}

	for _, test := range []struct {
		name       string
		restricted []string
	}{
		{"unrestricted", nil},
		{"catalog", []string{"catalog"}},
		{"clients", []string{"clients"}},
		{"catalog-and-clients", []string{"catalog", "clients"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, feature := range []string{"catalog", "clients"} {
				restricted := slices.Contains(test.restricted, feature)
				if err := auth.SetManagedFeatureRestriction(ctx, managerActor, boot.WorkspaceID, feature, restricted, identity.AuditContext{}); err != nil {
					t.Fatal(err)
				}
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			section, count, err := (GroupExportSource{Service: svc}).ExportSection(ctx, tx, exportActor, boot.WorkspaceID, 100)
			tx.Rollback()
			if err != nil || count != 2 {
				t.Fatalf("owner export = count %d, err %v, want 2", count, err)
			}
			if sessions, _ := section["schedulingGroupSessions"].([]exportGroupSession); len(sessions) != 1 {
				t.Fatalf("owner export sessions = %+v, want 1", section["schedulingGroupSessions"])
			}
			if reservations, _ := section["schedulingGroupReservations"].([]exportGroupReservation); len(reservations) != 1 {
				t.Fatalf("owner export reservations = %+v, want 1", section["schedulingGroupReservations"])
			}

			tx, err = db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			denied, deniedCount, err := (GroupExportSource{Service: svc}).ExportSection(ctx, tx, memberActor, boot.WorkspaceID, 100)
			tx.Rollback()
			if err != nil || denied != nil || deniedCount != 0 {
				t.Fatalf("non-owner export = %+v, %d, %v; want omitted", denied, deniedCount, err)
			}
		})
	}
}
